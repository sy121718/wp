package publish

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/andybalholm/brotli"
)

type Locator struct {
	Provider string `json:"provider"`

	Key string `json:"key"`
}

func ArtifactLocator(hash string) Locator {
	return Locator{Provider: "local", Key: "artifacts/" + hash}
}

type Store interface {
	PutArtifact(a *Artifact) (Locator, error)

	GetArtifact(loc Locator) (*Artifact, error)

	VerifyArtifact(loc Locator, expectedHash string) error

	DeleteArtifact(loc Locator, expectedHash string) error

	DeleteArtifactObject(loc Locator, relPath string) error

	PutRedirect(r *RedirectArtifact) (Locator, error)

	GetRedirect(loc Locator) (*RedirectArtifact, error)

	DeleteRedirect(loc Locator, expectedHash string) error
}

type LocalStore struct {
	Root string
}

func (s *LocalStore) artifactDir(hash string) string {
	return filepath.Join(s.Root, "artifacts", hash)
}

func (s *LocalStore) redirectDir(hash string) string {
	return filepath.Join(s.Root, "artifacts", "redirects", hash)
}

func (s *LocalStore) PutArtifact(a *Artifact) (Locator, error) {
	if a == nil || !isSafeHashSegment(a.Hash) {
		return Locator{}, fmt.Errorf("产物为空或内容哈希不合法")
	}
	dir := s.artifactDir(a.Hash)
	loc := ArtifactLocator(a.Hash)

	if _, err := os.Stat(dir); err == nil {

		if verr := s.VerifyArtifact(loc, a.Hash); verr != nil {
			return Locator{}, fmt.Errorf("产物目录已存在但内容不一致（禁止覆盖）: %w", verr)
		}
		return loc, nil
	} else if !os.IsNotExist(err) {
		return Locator{}, err
	}

	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return Locator{}, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+".tmp-*")
	if err != nil {
		return Locator{}, err
	}
	defer os.RemoveAll(tmp)

	for path, data := range a.Entries {
		if !filepath.IsLocal(path) {
			return Locator{}, fmt.Errorf("产物包含非法相对路径: %q", path)
		}
		if err := writeFileSync(filepath.Join(tmp, path), data); err != nil {
			return Locator{}, err
		}
	}

	for _, required := range []string{"manifest.json", "index.html"} {
		if _, ok := a.Entries[required]; !ok {
			return Locator{}, fmt.Errorf("产物缺少必需文件: %q", required)
		}
	}

	if err := syncDirectory(tmp); err != nil {
		return Locator{}, err
	}
	if err = os.Rename(tmp, dir); err != nil {

		if _, serr := os.Stat(dir); serr == nil {
			if verr := s.VerifyArtifact(loc, a.Hash); verr != nil {
				return Locator{}, fmt.Errorf("产物目录已存在但内容不一致（禁止覆盖）: %w", verr)
			}
			return loc, nil
		}
		return Locator{}, err
	}
	return loc, nil
}

func (s *LocalStore) GetArtifact(loc Locator) (*Artifact, error) {
	hash := locatorHash(loc)
	if !isSafeHashSegment(hash) {
		return nil, fmt.Errorf("定位器内容哈希不合法: %q", loc.Key)
	}
	dir := s.artifactDir(hash)

	mJSON, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("读取 manifest 失败: %w", err)
	}
	html, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		return nil, fmt.Errorf("读取 index.html 失败: %w", err)
	}
	var m Manifest
	if err = json.Unmarshal(mJSON, &m); err != nil {
		return nil, fmt.Errorf("manifest 解析失败: %w", err)
	}
	if got := artifactPayloadHash(mJSON, html); got != hash {
		return nil, fmt.Errorf("产物内容哈希校验失败（期望 %s 实际 %s）", hash, got)
	}
	entries := map[string][]byte{
		"index.html":    html,
		"manifest.json": mJSON,
	}
	if wantHTML, ok := m.Files["index.html"]; ok {
		if gotHTML := SHA256(html); gotHTML != wantHTML {
			return nil, fmt.Errorf("产物文件 %q 哈希校验失败（期望 %s 实际 %s）", "index.html", wantHTML, gotHTML)
		}
	}
	for name, wantHash := range m.Files {
		if name == "" || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\\x00") || strings.Contains(name, "..") {
			return nil, fmt.Errorf("manifest 包含非法文件路径: %q", name)
		}
		if name == "index.html" {
			continue
		}
		if name == "manifest.json" {
			return nil, fmt.Errorf("manifest 不应自引用 manifest.json")
		}
		fullPath := filepath.Join(dir, filepath.FromSlash(name))
		info, serr := os.Lstat(fullPath)
		if serr != nil {
			return nil, fmt.Errorf("读取产物附属文件 %q 失败: %w", name, serr)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("产物附属文件 %q 不是常规文件", name)
		}
		data, rerr := os.ReadFile(fullPath)
		if rerr != nil {
			return nil, fmt.Errorf("读取产物附属文件 %q 失败: %w", name, rerr)
		}
		if gotFile := SHA256(data); gotFile != wantHash {
			return nil, fmt.Errorf("产物附属文件 %q 哈希校验失败（期望 %s 实际 %s）", name, wantHash, gotFile)
		}
		entries[name] = data
	}
	// 只检查原始条目的派生文件，避免遍历过程中将压缩字节再次当作输入。
	compressed := make(map[string][]byte)
	for name, data := range entries {
		gzName := name + PrecompressedSuffix
		encoded, err := readDerivative(dir, gzName, data, IsPrecompressible(name, len(data)))
		if err != nil {
			return nil, err
		}
		if encoded != nil {
			compressed[gzName] = encoded
		}
	}
	br, err := readDerivative(dir, htmlBrotliName, html, m.HTMLBrotli)
	if err != nil {
		return nil, err
	}
	if br != nil {
		compressed[htmlBrotliName] = br
	}
	for k, v := range compressed {
		entries[k] = v
	}
	return &Artifact{
		Hash:          hash,
		CanonicalPath: m.CanonicalPath,
		Manifest:      m,
		Entries:       entries,
	}, nil
}

func readDerivative(dir, name string, plain []byte, required bool) ([]byte, error) {
	file := filepath.Join(dir, filepath.FromSlash(name))
	info, err := os.Lstat(file)
	if os.IsNotExist(err) && !required {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("检查预压缩伴生文件 %q 失败: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("预压缩伴生文件 %q 不是常规文件", name)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("读取预压缩伴生文件 %q 失败: %w", name, err)
	}
	var src io.Reader
	var gz *gzip.Reader
	if name == htmlBrotliName {
		src = brotli.NewReader(bytes.NewReader(data))
	} else {
		gz, err = gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("预压缩伴生文件 %q 头非法: %w", name, err)
		}
		src = gz
	}
	// 最多解压至原文长度加一个字节，既比对全部内容，也检查压缩流尾部。
	decoded, err := io.ReadAll(io.LimitReader(src, int64(len(plain))+1))
	if gz != nil {
		err = errors.Join(err, gz.Close())
	}
	if err != nil {
		return nil, fmt.Errorf("预压缩伴生文件 %q 解压失败: %w", name, err)
	}
	if !bytes.Equal(decoded, plain) {
		return nil, fmt.Errorf("预压缩伴生文件 %q 解压内容与明文不一致", name)
	}
	return data, nil
}

func (s *LocalStore) VerifyArtifact(loc Locator, expectedHash string) error {
	hash := locatorHash(loc)
	if !isSafeHashSegment(hash) {
		return fmt.Errorf("定位器内容哈希不合法: %q", loc.Key)
	}
	if _, err := os.Stat(s.artifactDir(hash)); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("产物不存在: %q", loc.Key)
		}
		return err
	}
	a, err := s.GetArtifact(loc)
	if err != nil {
		return err
	}
	if a.Hash != expectedHash {
		return fmt.Errorf("产物哈希不一致（期望 %s 实际 %s）", expectedHash, a.Hash)
	}
	return nil
}

func (s *LocalStore) DeleteArtifact(loc Locator, expectedHash string) error {
	hash := locatorHash(loc)
	if !isSafeHashSegment(hash) {
		return fmt.Errorf("定位器内容哈希不合法: %q", loc.Key)
	}
	dir := s.artifactDir(hash)
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := s.VerifyArtifact(loc, expectedHash); err != nil {
		return fmt.Errorf("删除前校验失败: %w", err)
	}
	return os.RemoveAll(dir)
}

func (s *LocalStore) DeleteArtifactObject(loc Locator, relPath string) error {
	hash := locatorHash(loc)
	if !isSafeHashSegment(hash) {
		return fmt.Errorf("定位器内容哈希不合法: %q", loc.Key)
	}
	if relPath == "" || !filepath.IsLocal(relPath) || strings.ContainsAny(relPath, "\\\x00") || strings.Contains(relPath, "..") {
		return fmt.Errorf("非法文件路径: %q", relPath)
	}
	p := filepath.Join(s.artifactDir(hash), relPath)
	if _, err := os.Stat(p); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.Remove(p)
}

func (s *LocalStore) PutRedirect(r *RedirectArtifact) (Locator, error) {
	if r == nil || !isSafeHashSegment(r.Hash) {
		return Locator{}, fmt.Errorf("重定向产物为空或内容哈希不合法")
	}
	dir := s.redirectDir(r.Hash)
	loc := Locator{Provider: "local", Key: "artifacts/redirects/" + r.Hash}

	if _, err := os.Stat(dir); err == nil {

		got, gerr := s.GetRedirect(loc)
		if gerr != nil || got.Hash != r.Hash {
			return Locator{}, fmt.Errorf("重定向产物目录已存在但内容不一致（禁止覆盖）")
		}
		return loc, nil
	} else if !os.IsNotExist(err) {
		return Locator{}, err
	}

	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return Locator{}, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+".tmp-*")
	if err != nil {
		return Locator{}, err
	}
	defer os.RemoveAll(tmp)
	if err = os.WriteFile(filepath.Join(tmp, "redirect.json"), r.Entry, 0o644); err != nil {
		return Locator{}, err
	}
	if err = os.Rename(tmp, dir); err != nil {
		if _, serr := os.Stat(dir); serr == nil {
			got, gerr := s.GetRedirect(loc)
			if gerr != nil || got.Hash != r.Hash {
				return Locator{}, fmt.Errorf("重定向产物目录已存在但内容不一致（禁止覆盖）")
			}
			return loc, nil
		}
		return Locator{}, err
	}
	return loc, nil
}

func (s *LocalStore) GetRedirect(loc Locator) (*RedirectArtifact, error) {
	hash := locatorHash(loc)
	if !isSafeHashSegment(hash) {
		return nil, fmt.Errorf("重定向定位器哈希不合法: %q", loc.Key)
	}
	entry, err := os.ReadFile(filepath.Join(s.redirectDir(hash), "redirect.json"))
	if err != nil {
		return nil, fmt.Errorf("读取 redirect.json 失败: %w", err)
	}
	if got := SHA256(entry); got != hash {
		return nil, fmt.Errorf("重定向内容哈希校验失败（期望 %s 实际 %s）", hash, got)
	}
	d, err := ParseRedirectEntry(entry)
	if err != nil {
		return nil, err
	}
	return &RedirectArtifact{Hash: hash, Directive: *d, Entry: entry}, nil
}

func (s *LocalStore) DeleteRedirect(loc Locator, expectedHash string) error {
	hash := locatorHash(loc)
	if !isSafeHashSegment(hash) {
		return fmt.Errorf("重定向定位器哈希不合法: %q", loc.Key)
	}
	dir := s.redirectDir(hash)
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	got, err := s.GetRedirect(loc)
	if err != nil {
		return fmt.Errorf("删除前校验失败: %w", err)
	}
	if got.Hash != expectedHash {
		return fmt.Errorf("重定向哈希不一致（期望 %s 实际 %s）", expectedHash, got.Hash)
	}
	return os.RemoveAll(dir)
}

func isSafeHashSegment(hash string) bool {
	if hash == "" || hash == "." || hash == ".." {
		return false
	}
	if strings.ContainsAny(hash, "/\\\x00") || strings.Contains(hash, "..") {
		return false
	}
	return filepath.IsLocal(hash) && filepath.Base(hash) == hash
}

func locatorHash(loc Locator) string {
	key := strings.TrimSuffix(loc.Key, "/")
	if idx := strings.LastIndex(key, "/"); idx >= 0 {
		return key[idx+1:]
	}
	return key
}

func writeFileSync(path string, data []byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// LocatorHash 取产物的定位键（供应用侧与测试使用）。
func LocatorHash(loc Locator) string { return locatorHash(loc) }
