package publish

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/logger"

	"github.com/google/uuid"
)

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
	if loc.Provider != "local" || !localArtifactKey(loc.Key) {
		return fmt.Errorf("不是有效的本地产物")
	}
	rel, _, err := s.localEntry(relActivePath(p), true)
	if err != nil {
		return fmt.Errorf("激活 %s 失败: %w", p, err)
	}
	link := filepath.Join(s.ActiveRoot, rel)
	parent := filepath.Dir(link)
	if err = os.MkdirAll(parent, 0o755); err != nil {
		return err
	}

	target := activeTargetPrefixForRoot(s.ActiveRoot, rel) + loc.Key

	tmp := filepath.Join(parent, "#activating-"+uuid.NewString())
	if err = os.Symlink(target, tmp); err != nil {
		return err
	}
	if err = os.Rename(tmp, link); err != nil {
		if rmErr := os.Remove(tmp); rmErr != nil && !os.IsNotExist(rmErr) {
			logger.Scene("publish").With("path", tmp).Warn("清理激活临时符号链接失败: " + rmErr.Error())
		}

		return fmt.Errorf("激活 %s 失败: %w", p, err)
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
	rel, key, err := s.localEntry(relActivePath(p), false)
	if err != nil || key == "" {
		return err
	}
	return os.Remove(filepath.Join(s.ActiveRoot, rel))
}

func (s *LocalPublicationStore) Inspect(path string) (*PublicationState, error) {
	p, err := NormalizeURL(path)
	if err != nil {
		return nil, err
	}
	rel, key, err := s.localEntry(relActivePath(p), false)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return &PublicationState{Kind: PublicationNone}, nil
	}
	link := filepath.Join(s.ActiveRoot, rel)
	resolved := filepath.Join(filepath.Dir(link), activeTargetPrefixForRoot(s.ActiveRoot, rel)+key)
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
	rel = strings.TrimSuffix(filepath.ToSlash(rel), "/"+directoryEntry)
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
