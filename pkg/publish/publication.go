package publish

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"go_wp/pkg/logger"
)

var activatingSeq atomic.Uint64

const (
	PublicationPage = "page"

	PublicationRedirect = "redirect"

	PublicationNone = "none"
)

type PublicationState struct {
	Kind string

	Locator *Locator

	Redirect *RedirectDirective

	Guard *GuardMeta
}

type PublicationStore interface {
	Activate(path string, loc Locator) error

	Deactivate(path string) error

	Inspect(path string) (*PublicationState, error)
}

type LocalPublicationStore struct {
	ActiveRoot string
	SpaceID    string
}

func (s *LocalPublicationStore) Activate(path string, loc Locator) error {
	if err := WithRootWrite(s.ActiveRoot, func() error { return s.activate(path, loc) }); err != nil {
		return err
	}
	s.notifyChanged(path)
	return nil
}

func (s *LocalPublicationStore) activate(path string, loc Locator) error {
	p, err := NormalizeURL(path)
	if err != nil {
		return err
	}
	if loc.Provider == "" || loc.Key == "" {
		return fmt.Errorf("定位器缺少 provider 或 key")
	}

	rel := relActivePath(p)

	if err = s.ensureAncestorsAreDirs(rel); err != nil {
		return fmt.Errorf("激活 %s 失败: %w", p, err)
	}
	link := filepath.Join(s.ActiveRoot, rel)
	parent := filepath.Dir(link)
	if err = os.MkdirAll(parent, 0o755); err != nil {
		return err
	}

	target := activeTargetPrefixForRoot(s.ActiveRoot, rel) + loc.Key

	tmp := fmt.Sprintf("%s.activating-%d-%d-%s", link, os.Getpid(), activatingSeq.Add(1), locatorHash(loc))

	if err = os.Symlink(target, tmp); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}

		if fi, serr := os.Lstat(tmp); serr == nil {
			if fi.IsDir() {
				return fmt.Errorf("激活 %s 失败: 临时名 %s 已被目录占用", p, tmp)
			}
			if rerr := os.Remove(tmp); rerr != nil && !os.IsNotExist(rerr) {
				return fmt.Errorf("激活 %s 失败: 清理残留临时链接 %s: %w", p, tmp, rerr)
			}
		}
		if err = os.Symlink(target, tmp); err != nil {
			return err
		}
	}

	if err = os.Rename(tmp, link); err != nil {
		if rmErr := os.Remove(tmp); rmErr != nil && !os.IsNotExist(rmErr) {
			logger.Scene("publish").With("path", tmp).Warn("清理激活临时符号链接失败: " + rmErr.Error())
		}

		return fmt.Errorf("激活 %s 失败: %w", p, err)
	}
	return nil
}

func (s *LocalPublicationStore) ensureAncestorsAreDirs(rel string) error {
	segs := strings.Split(rel, "/")
	cur := s.ActiveRoot
	for i := range len(segs) - 1 {
		cur = filepath.Join(cur, segs[i])
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("父路径 %s 已被符号链接占位（父子路径互斥，禁止写入不可变产物目录）", cur)
		}
		if !fi.IsDir() {
			return fmt.Errorf("父路径 %s 已被非目录占位", cur)
		}
	}
	return nil
}

func (s *LocalPublicationStore) Deactivate(path string) error {
	if err := WithRootWrite(s.ActiveRoot, func() error { return s.deactivate(path) }); err != nil {
		return err
	}
	s.notifyChanged(path)
	return nil
}

func (s *LocalPublicationStore) deactivate(path string) error {
	p, err := NormalizeURL(path)
	if err != nil {
		return err
	}
	link := filepath.Join(s.ActiveRoot, relActivePath(p))
	if _, err = os.Lstat(link); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.Remove(link)
}

func (s *LocalPublicationStore) Inspect(path string) (*PublicationState, error) {
	p, err := NormalizeURL(path)
	if err != nil {
		return nil, err
	}
	rel := relActivePath(p)
	link := filepath.Join(s.ActiveRoot, rel)
	fi, err := os.Lstat(link)
	if err != nil {
		if os.IsNotExist(err) {
			return &PublicationState{Kind: PublicationNone}, nil
		}
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return nil, fmt.Errorf("路径 %s 已被非符号链接占位（状态异常）", p)
	}
	target, err := os.Readlink(link)
	if err != nil {
		return nil, err
	}

	// 只认 Activate 生成的相对目标，不能把根外的同名链接当成产物定位器。
	key, ok := strings.CutPrefix(target, activeTargetPrefixForRoot(s.ActiveRoot, rel))
	if !ok || !strings.HasPrefix(key, "artifacts/") || !filepath.IsLocal(key) || filepath.Clean(key) != key {
		return nil, fmt.Errorf("路径 %s 不是本地发布激活目标", p)
	}
	if err := s.ensureAncestorsAreDirs(rel); err != nil {
		return nil, err
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(link), target))
	if _, err = os.Stat(resolved); err != nil {
		return nil, fmt.Errorf("路径 %s 的激活目标不可达: %w", p, err)
	}
	loc := &Locator{Provider: "local", Key: key}

	if _, err = os.Stat(filepath.Join(resolved, "redirect.json")); err == nil {
		r, rerr := s.readRedirect(resolved)
		if rerr != nil {
			return nil, rerr
		}
		return &PublicationState{Kind: PublicationRedirect, Locator: loc, Redirect: &r.Directive}, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	g, gerr := ReadGuardMeta(resolved)
	if gerr != nil {
		return nil, gerr
	}
	return &PublicationState{Kind: PublicationPage, Locator: loc, Guard: g}, nil
}

// isMatchingActiveRoot 判断激活根是否等于 store.Root/public/active 或其合法直接子空间 spaces/<spaceID>。
func isMatchingActiveRoot(activeRoot, storeRoot string) bool {
	base := filepath.Clean(filepath.Join(storeRoot, "public", "active"))
	clean := filepath.Clean(activeRoot)
	if clean == base {
		return true
	}
	if filepath.Base(filepath.Dir(clean)) != "spaces" {
		return false
	}
	spaceID := filepath.Base(clean)
	expected, err := SpaceRoot(base, spaceID)
	if err != nil {
		return false
	}
	absClean, err := filepath.Abs(clean)
	if err != nil {
		return false
	}
	return absClean == filepath.Clean(expected)
}

// ActiveArtifact 只读取此访问根当前激活的本地页面，校验内容哈希；草稿、暂存、重定向均不是页面。
func (s *LocalPublicationStore) ActiveArtifact(store *LocalStore, path string) (*Artifact, *GuardMeta, error) {
	if !isMatchingActiveRoot(s.ActiveRoot, store.Root) {
		return nil, nil, fmt.Errorf("激活根与产物根不匹配")
	}
	st, err := s.Inspect(path)
	if err != nil || st.Kind != PublicationPage || st.Locator == nil {
		return nil, nil, err
	}
	hash := locatorHash(*st.Locator)
	if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" || *st.Locator != ArtifactLocator(hash) {
		return nil, nil, fmt.Errorf("激活页面缺少合法的内容定位器")
	}
	art, err := store.GetArtifact(*st.Locator)
	if err != nil {
		return nil, nil, err
	}
	if access := art.Manifest.Access; access != nil && (st.Guard == nil || st.Guard.Type != access.Type) {
		return nil, nil, fmt.Errorf("激活页面守卫与声明不一致")
	}
	return art, st.Guard, nil
}

func activeTargetPrefix(rel string) string {
	return strings.Repeat("../", strings.Count(rel, "/")+2)
}

// activeTargetPrefixForRoot 计算从发布入口到 artifacts/ 的相对上级层数。
// SpaceRoot 为 <base>/spaces/<spaceID>，比工程默认根目录多两层。
func activeTargetPrefixForRoot(activeRoot, rel string) string {
	extra := 0
	clean := filepath.Clean(strings.TrimSpace(activeRoot))
	if filepath.Base(filepath.Dir(clean)) == "spaces" {
		extra = 2
	}
	return strings.Repeat("../", strings.Count(rel, "/")+2+extra)
}

func (s *LocalPublicationStore) readRedirect(dir string) (*RedirectArtifact, error) {
	data, err := os.ReadFile(filepath.Join(dir, "redirect.json"))
	if err != nil {
		return nil, fmt.Errorf("读取重定向指令失败: %w", err)
	}
	d, err := ParseRedirectEntry(data)
	if err != nil {
		return nil, err
	}
	return &RedirectArtifact{Hash: SHA256(data), Directive: *d, Entry: data}, nil
}

type ActiveLinkIssue struct {
	URLPath string `json:"urlPath"`

	Link string `json:"link"`

	Reason string `json:"reason"`
}

func (s *LocalPublicationStore) AuditActiveLinks() (issues []ActiveLinkIssue, checked int, err error) {
	if s.ActiveRoot == "" {
		return nil, 0, fmt.Errorf("激活目录未配置")
	}
	if _, serr := os.Stat(s.ActiveRoot); serr != nil {
		if os.IsNotExist(serr) {
			return nil, 0, nil
		}
		return nil, 0, serr
	}
	walkErr := filepath.WalkDir(s.ActiveRoot, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			issues = append(issues, ActiveLinkIssue{Link: path, Reason: "遍历失败: " + werr.Error()})
			return nil
		}
		if d.IsDir() {
			return nil
		}

		if rel, rerr := filepath.Rel(s.ActiveRoot, path); rerr == nil && isAuditExemptActiveFile(rel) {
			return nil
		}

		if d.Type()&os.ModeSymlink == 0 {
			issues = append(issues, ActiveLinkIssue{
				URLPath: activeRelToURL(s.ActiveRoot, path),
				Link:    path,
				Reason:  "非符号链接（激活目录只应存放指向产物的链接）",
			})
			return nil
		}
		checked++
		if _, serr := os.Stat(path); serr != nil {
			issues = append(issues, ActiveLinkIssue{
				URLPath: activeRelToURL(s.ActiveRoot, path),
				Link:    path,
				Reason:  "链接目标不可达: " + serr.Error(),
			})
		}
		return nil
	})
	if walkErr != nil {
		return issues, checked, walkErr
	}
	return issues, checked, nil
}

func isAuditExemptActiveFile(rel string) bool {
	slashed := filepath.ToSlash(rel)
	if IsSiteRootFile(slashed) {
		return true
	}
	// 多站点空间目录：spaces/<siteID>/<siteRootFile> 或 .exchange 原子交换元数据。
	if strings.HasPrefix(slashed, "spaces/") {
		rest := strings.TrimPrefix(slashed, "spaces/")
		if _, after, ok := strings.Cut(rest, "/"); ok {
			if IsSiteRootFile(after) || after == ".exchange" || strings.HasPrefix(after, ".exchange/") {
				return true
			}
		}
	}
	return false
}

func activeRelToURL(root, path string) string {
	rel, rerr := filepath.Rel(root, path)
	if rerr != nil {
		return ""
	}
	rel = filepath.ToSlash(rel)
	if rel == "index" || rel == "index.html" {
		return "/"
	}
	return "/" + rel
}

func relActivePath(p string) string {
	rel := strings.TrimPrefix(p, "/")
	if rel == "" {
		return "index"
	}
	return rel
}
