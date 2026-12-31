package pageaudit

import (
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"

	"go_wp/pkg/web/safepath"
)

const (
	maxResources = 512
	maxFile      = 32 << 20
	maxTotal     = 128 << 20
)

var (
	runtimePath = regexp.MustCompile(`^/_assets/js/runtime-[0-9a-f]{16}\.js$`)
	fileLabel   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,95}$`)
)

func validPath(p string) bool {
	return safepath.IsSameOriginPath(p) && !strings.ContainsAny(p, "%?#") &&
		(p == "/" || path.Clean(p) == strings.TrimSuffix(p, "/"))
}

func (a *inspection) prepare() error {
	p := a.in.Path
	if p == "" {
		p = "/"
	}
	page, err := url.ParseRequestURI(p)
	if err != nil || len(p) > 2048 || !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "?#") ||
		strings.Contains(strings.ToLower(p), "%2f") || !validPath(page.Path) {
		return ErrInput
	}
	a.page = page
	if raw := strings.TrimRight(a.in.MediaBase, "/"); raw != "" {
		media, err := url.Parse(raw)
		if err != nil || media.Scheme != "https" && media.Scheme != "http" ||
			media.Hostname() == "" || media.User != nil || strings.ContainsAny(raw, "?#") ||
			strings.Contains(strings.ToLower(media.RawPath), "%2f") || !validPath(media.Path+"/") {
			return ErrInput
		}
		a.media = media
	}
	return nil
}

// 先检查原始路径，再按页面位置解析相对 URL，避免 ResolveReference 清除越界证据。
// 外链仅标记为未核验。服务端配置的媒体基址可映射回本地存储。
func (a *inspection) resolve(raw string) (name string, external bool) {
	if len(raw) > 8192 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	if u.Host != "" {
		if u.Hostname() == "" {
			return "", false
		}
		m := a.media
		if m == nil || u.Scheme != m.Scheme || !strings.EqualFold(u.Host, m.Host) || !strings.HasPrefix(u.Path, m.Path+"/") {
			return u.Scheme + "://" + u.Host + u.Path, true
		}
		u.Path = "/storage" + strings.TrimPrefix(u.Path, m.Path)
	} else if u.Scheme != "" || strings.HasPrefix(raw, "//") {
		return "", false
	}
	if u.Path == "" || strings.Contains(strings.ToLower(u.RawPath), "%2f") || !validPath("/"+strings.TrimPrefix(u.Path, "/")) {
		return "", false
	}
	if strings.HasPrefix(u.Path, "/") {
		return u.Path, false
	}
	return a.page.ResolveReference(u).Path, false
}

func (a *inspection) resource(raw, id string) {
	if a.ctx.Err() != nil || len(a.seen) > maxResources || a.seen[raw] || strings.HasPrefix(raw, "#") ||
		len(raw) >= 5 && strings.EqualFold(raw[:5], "data:") {
		return
	}
	name, external := a.resolve(raw)
	if a.seen[name] {
		return
	}
	a.seen[name] = true
	a.report.Checks++
	failure := Issue{Category: "best-practices", Kind: "network", Blocking: true, NodeID: id}
	if len(a.seen) > maxResources {
		a.issue(failure)
		return
	}
	if external {
		a.issue(Issue{Category: "best-practices", Kind: "external", NodeID: id})
		return
	}
	if strings.HasPrefix(name, "/storage/") || strings.HasPrefix(name, "/static/") || runtimePath.MatchString(name) {
		if base := path.Base(name); fileLabel.MatchString(base) {
			failure.Resource = base
		}
	}
	info, err := a.stat(name)
	if err != nil || info == nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxFile ||
		info.Size() > maxTotal-int64(a.report.HTMLBytes)-a.report.ResourceBytes {
		a.issue(failure)
		return
	}
	a.report.Resources++
	a.report.ResourceBytes += info.Size()
	if isImage(name) {
		a.check(info.Size() <= 512<<10, Issue{Category: "performance", Kind: "image", NodeID: id, Resource: failure.Resource, Value: float64(info.Size())})
	}
}

func isImage(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".svg", ".ico", ".bmp":
		return true
	}
	return false
}

func (a *inspection) stat(name string) (fs.FileInfo, error) {
	switch {
	case runtimePath.MatchString(name):
		return statFile(a.in.AssetRoot, name[1:])
	case strings.HasPrefix(name, "/storage/"):
		if !isImage(name) {
			switch strings.ToLower(path.Ext(name)) {
			case ".woff2", ".woff", ".ttf", ".mp4", ".webm", ".ogv", ".mov", ".m4v", ".vtt",
				".mp3", ".ogg", ".wav", ".flac", ".aac":
			default:
				return nil, fs.ErrInvalid
			}
		}
		return statFile(a.in.StorageRoot, strings.TrimPrefix(name, "/storage/"))
	case strings.HasPrefix(name, "/static/") && a.in.Static != nil:
		file := strings.TrimPrefix(name, "/static")
		if dir, ok := a.in.Static.(http.Dir); ok {
			return statFile(string(dir), file[1:])
		}
		f, err := a.in.Static.Open(file)
		if err != nil {
			return nil, err
		}
		info, err := f.Stat()
		return info, errors.Join(err, f.Close())
	}
	return nil, fs.ErrInvalid
}

// Root 约束访问范围，逐段拒绝软链并在打开前排除特殊文件。以只读方式打开验证可读性，不加载文件正文。
func statFile(root, name string) (info fs.FileInfo, err error) {
	if root == "" || !fs.ValidPath(name) || strings.Count(name, "/") > 32 {
		return nil, fs.ErrInvalid
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	for i := range len(name) {
		if name[i] == '/' {
			part, err := dir.Lstat(name[:i])
			if err != nil {
				return nil, err
			}
			if !part.IsDir() {
				return nil, fs.ErrInvalid
			}
		}
	}
	before, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	info, err = f.Stat()
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if !os.SameFile(before, info) {
		return nil, fs.ErrInvalid
	}
	return info, nil
}
