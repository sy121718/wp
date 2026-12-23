package uploadprovider

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	localName       string = "local"
	defaultLocalDir string = "public/storage"
)

type localProvider struct {
	mu      sync.RWMutex
	rootDir string
	baseURL string

	maxSize int64
	inited  bool
}

func NewLocalProvider() Provider {
	return &localProvider{}
}

func (p *localProvider) Name() string {
	return localName
}

func (p *localProvider) Init(cfg Config) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.inited {
		return nil
	}
	baseURL, err := MediaBaseURL(cfg)
	if err != nil {
		return err
	}

	p.rootDir = filepath.Clean(defaultLocalDir)
	p.baseURL = baseURL
	if dir := strings.TrimSpace(cfg.LocalDir); dir != "" {
		p.rootDir = filepath.Clean(dir)
	}
	if raw := strings.TrimSpace(cfg.MaxSize); raw != "" {
		if size, parseErr := ParseByteSize(raw); parseErr == nil {
			p.maxSize = size
		}
	}
	p.inited = true
	return nil
}

func (p *localProvider) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.inited = false
	return nil
}

func (p *localProvider) Upload(_ context.Context, _ RuntimeConfig, file File, req Request) (Result, error) {
	if file.Reader == nil {
		return Result{}, fmt.Errorf("上传文件为空")
	}
	if strings.TrimSpace(file.Filename) == "" && strings.TrimSpace(req.ObjectKey) == "" {
		return Result{}, fmt.Errorf("上传文件名缺失")
	}

	p.mu.RLock()
	if !p.inited {
		p.mu.RUnlock()
		return Result{}, fmt.Errorf("上传组件未初始化")
	}
	rootDir := p.rootDir
	baseURL := p.baseURL
	maxSize := p.maxSize
	p.mu.RUnlock()

	objectKey, err := buildObjectKey(file.Filename, req)
	if err != nil {
		return Result{}, err
	}

	targetPath := filepath.Join(rootDir, filepath.FromSlash(objectKey))
	targetPath = filepath.Clean(targetPath)
	if err := ensureInsideRoot(rootDir, targetPath); err != nil {
		return Result{}, err
	}

	parentDir := filepath.Dir(targetPath)
	// 先校验已存在祖先目录是否发生符号链接逃逸，再执行 MkdirAll，避免在根目录外提前建目录。
	if err := ensureExistingAncestorsInsideRoot(rootDir, parentDir); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("创建上传目录失败: %w", err)
	}
	if err := ensureParentSymlinkInsideRoot(rootDir, parentDir); err != nil {
		return Result{}, err
	}

	fd, err := openExclusive(targetPath)
	if err != nil && errors.Is(err, os.ErrExist) && strings.TrimSpace(req.ObjectKey) != "" {

		objectKey, targetPath, err = collisionKey(rootDir, objectKey)
		if err != nil {
			return Result{}, err
		}
		fd, err = openExclusive(targetPath)
	}
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return Result{}, fmt.Errorf("目标文件已存在")
		}
		return Result{}, fmt.Errorf("创建上传文件失败: %w", err)
	}
	defer fd.Close()

	reader := io.Reader(file.Reader)
	if maxSize > 0 {
		reader = io.LimitReader(file.Reader, maxSize+1)
	}
	written, err := io.Copy(fd, reader)
	if err != nil {
		_ = os.Remove(targetPath)
		return Result{}, fmt.Errorf("写入上传文件失败: %w", err)
	}
	if maxSize > 0 && written > maxSize {
		_ = os.Remove(targetPath)
		return Result{}, fmt.Errorf("上传文件大小超限: max=%d current=%d", maxSize, written)
	}

	return Result{
		Provider: localName,
		Key:      strings.ReplaceAll(objectKey, "\\", "/"),
		URL:      buildURL(baseURL, objectKey),
		Size:     written,
	}, nil
}

func (p *localProvider) Delete(_ context.Context, _ RuntimeConfig, objectKey string) error {
	clean := sanitizeObjectKey(strings.TrimSpace(objectKey))
	if clean == "" {
		return fmt.Errorf("上传对象键非法")
	}
	p.mu.RLock()
	if !p.inited {
		p.mu.RUnlock()
		return fmt.Errorf("上传组件未初始化")
	}
	rootDir := p.rootDir
	p.mu.RUnlock()
	targetPath := filepath.Clean(filepath.Join(rootDir, filepath.FromSlash(clean)))
	if err := ensureInsideRoot(rootDir, targetPath); err != nil {
		return err
	}
	if err := ensureExistingAncestorsInsideRoot(rootDir, filepath.Dir(targetPath)); err != nil {
		return err
	}
	if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除上传文件失败: %w", err)
	}
	return nil
}

func openExclusive(target string) (*os.File, error) {
	return os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o644)
}

func collisionKey(rootDir, objectKey string) (string, string, error) {
	dir := path.Dir(objectKey)
	ext := path.Ext(objectKey)
	base := strings.TrimSuffix(path.Base(objectKey), ext)
	for i := 0; i < 8; i++ {
		randPart, err := randomHex(3)
		if err != nil {
			return "", "", fmt.Errorf("生成随机文件名失败: %w", err)
		}
		key := base + "-" + randPart + ext
		if dir != "." && dir != "/" {
			key = dir + "/" + key
		}
		target := filepath.Clean(filepath.Join(rootDir, filepath.FromSlash(key)))
		if rel, err := filepath.Rel(rootDir, target); err != nil || strings.HasPrefix(rel, "..") {
			return "", "", fmt.Errorf("上传路径越界")
		}
		if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
			return key, target, nil
		}
	}
	return "", "", fmt.Errorf("目标文件已存在")
}

func buildObjectKey(filename string, req Request) (string, error) {
	if key := strings.TrimSpace(req.ObjectKey); key != "" {
		clean := sanitizeObjectKey(key)
		if clean == "" {
			return "", fmt.Errorf("上传对象键非法")
		}
		return clean, nil
	}

	ext := strings.ToLower(filepath.Ext(filename))
	if strings.ContainsAny(ext, "/\\\x00") || strings.Contains(ext, "..") {
		return "", fmt.Errorf("上传扩展名非法")
	}
	route := sanitizeDir(req.Route)
	dir := sanitizeDir(req.Directory)
	if route != "" {
		if dir == "" {
			dir = route
		} else {
			dir = route + "/" + dir
		}
	}

	name := ""
	if req.PreserveName {
		name = sanitizeFilename(strings.TrimSuffix(filepath.Base(filename), ext))
	}
	if name == "" {
		randPart, err := randomHex(6)
		if err != nil {
			return "", fmt.Errorf("生成随机文件名失败: %w", err)
		}
		name = fmt.Sprintf("%d_%s", time.Now().UnixNano(), randPart)
	}

	if ext == "" {
		if dir == "" {
			return name, nil
		}
		return dir + "/" + name, nil
	}

	if dir == "" {
		return name + ext, nil
	}
	return dir + "/" + name + ext, nil
}

func buildURL(baseURL string, objectKey string) string {
	key := strings.ReplaceAll(strings.TrimLeft(objectKey, "/"), "\\", "/")
	if baseURL == "" {
		return "/" + key
	}
	return strings.TrimRight(baseURL, "/") + "/" + key
}

func sanitizeDir(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	raw = strings.ReplaceAll(raw, "|", "/")
	raw = strings.ReplaceAll(raw, ",", "/")
	if raw == "" {
		return ""
	}
	raw = strings.Trim(raw, "/")
	parts := make([]string, 0)
	for _, part := range strings.Split(raw, "/") {
		part = sanitizeFilename(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

func sanitizeObjectKey(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	raw = strings.TrimLeft(raw, "/")
	if raw == "" {
		return ""
	}
	parts := make([]string, 0)
	for _, part := range strings.Split(raw, "/") {
		part = sanitizeFilename(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

func ensureInsideRoot(rootDir, targetPath string) error {
	cleanRoot := filepath.Clean(rootDir)
	cleanTarget := filepath.Clean(targetPath)
	rel, err := filepath.Rel(cleanRoot, cleanTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("上传路径越界")
	}
	return nil
}

func ensureExistingAncestorsInsideRoot(rootDir, parentDir string) error {
	cleanRoot := filepath.Clean(rootDir)
	cleanParent := filepath.Clean(parentDir)
	rel, err := filepath.Rel(cleanRoot, cleanParent)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("上传路径越界")
	}

	if _, err := os.Lstat(cleanRoot); errors.Is(err, os.ErrNotExist) {
		if mkErr := os.MkdirAll(cleanRoot, 0o755); mkErr != nil {
			return fmt.Errorf("创建上传根目录失败: %w", mkErr)
		}
	}
	rootReal, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		return fmt.Errorf("上传根目录校验失败: %w", err)
	}
	if rel == "." {
		return nil
	}

	cur := cleanRoot
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		if _, err := os.Lstat(cur); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				// 后续层级尚未存在，MkdirAll 只会在已校验的普通目录内创建新目录。
				return nil
			}
			return fmt.Errorf("上传路径校验失败: %w", err)
		}
		curReal, err := filepath.EvalSymlinks(cur)
		if err != nil {
			return fmt.Errorf("上传路径越界")
		}
		r, err := filepath.Rel(rootReal, curReal)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("上传路径越界（符号链接逃逸）")
		}
	}
	return nil
}

func ensureParentSymlinkInsideRoot(rootDir, parentDir string) error {
	rootReal, err := filepath.EvalSymlinks(filepath.Clean(rootDir))
	if err != nil {
		return fmt.Errorf("上传根目录校验失败: %w", err)
	}
	parentReal, err := filepath.EvalSymlinks(filepath.Clean(parentDir))
	if err != nil {
		return fmt.Errorf("上传路径越界")
	}
	rel, err := filepath.Rel(rootReal, parentReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("上传路径越界（符号链接逃逸）")
	}
	return nil
}

func sanitizeFilename(raw string) string {
	// 先剥离 NUL 与 ASCII 控制字符，避免空字节或控制符截断/污染路径。
	cleaned := strings.Map(func(r rune) rune {
		if r == 0 || r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, raw)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	name := replacer.Replace(cleaned)

	name = strings.TrimRight(name, ". ")
	if name == "" || name == "." || name == ".." {
		return ""
	}

	if isWindowsReservedName(name) {
		name = "_" + name
	}
	return name
}

func isWindowsReservedName(name string) bool {
	base := name
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	upper := strings.ToUpper(strings.TrimSpace(base))
	switch upper {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(upper) != 4 {
		return false
	}
	if (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) &&
		upper[3] >= '1' && upper[3] <= '9' {
		return true
	}
	return false
}

func randomHex(byteLen int) (string, error) {
	if byteLen <= 0 {
		byteLen = 6
	}
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
