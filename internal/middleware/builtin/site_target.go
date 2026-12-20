package builtin

import (
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

// siteTarget 只保存本次请求命中的不可变目录。未命中也要缓存，不能在响应末尾重新穿过 active。
type siteTarget struct {
	entry, dir, file string
	index            bool
	// blocked 表示请求落在产物目录内、但不属于对外公开白名单（如 manifest.json / redirect.json / guard.*）。
	blocked bool
	// asset 表示命中 /_assets/ 共享内容寻址资产池（与 active 换代无关，长缓存不可变）。
	asset bool
}

const (
	siteTargetKey = "site.publication.target"
	// SiteSpaceRootKey 由 HostContextMiddleware 在匹配到站点后写入不可变站点发布空间目录。
	SiteSpaceRootKey = "site.publication.space_root"
	// SiteProjectIDKey / SiteIDKey / SiteDomainKey / SiteSalesModeKey 由 HostContextMiddleware 写入可信站点归属。
	SiteProjectIDKey = "site.scope.project_id"
	SiteIDKey        = "site.scope.site_id"
	SiteDomainKey    = "site.scope.domain"
	SiteSalesModeKey = "site.scope.sales_mode"
)

// SiteScopeFromCtx 读取 HostContextMiddleware 解析出的可信站点归属（不读取访客请求体）。
func SiteScopeFromCtx(c *web.Ctx) (projectID, siteID, domain, salesMode string, ok bool) {
	if c == nil {
		return "", "", "", "", false
	}
	vSite, hasSite := c.Get(SiteIDKey)
	if !hasSite {
		return "", "", "", "", false
	}
	siteID, _ = vSite.(string)
	if siteID == "" {
		return "", "", "", "", false
	}
	if v, found := c.Get(SiteProjectIDKey); found {
		projectID, _ = v.(string)
	}
	if v, found := c.Get(SiteDomainKey); found {
		domain, _ = v.(string)
	}
	if v, found := c.Get(SiteSalesModeKey); found {
		salesMode, _ = v.(string)
	}
	return projectID, siteID, domain, salesMode, true
}

func activeRootForRequest(c *web.Ctx) string {
	if c != nil {
		if v, ok := c.Get(SiteSpaceRootKey); ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return publish.ActiveRoot()
}

func requestTarget(c *web.Ctx, prefix string) siteTarget {
	if v, ok := c.Get(siteTargetKey); ok {
		return v.(siteTarget)
	}
	root := activeRootForRequest(c)
	var target siteTarget
	if rel, ok := SiteFaceRel(prefix, c.Request().URL.Path); ok {
		if clean, ok := publish.CleanSiteRel(rel); ok {
			target = resolveTargetAt(root, clean)
			// 大小写别名和显式压缩后缀只参与访问判定，不改写已固定的响应文件。
			if target.dir == "" && target.file == "" {
				if entry, found := resolveEntryFolded(root, stripContentEncodingSuffix(clean)); found {
					target.entry = entry
					target.dir, _ = activeEntryDirAt(root, entry)
				}
			}
		}
	}
	c.Set(siteTargetKey, target)
	return target
}

func resolveTarget(clean string) siteTarget {
	return resolveTargetAt(publish.ActiveRoot(), clean)
}

func resolveTargetAt(root, clean string) siteTarget {
	if clean == "" {
		clean = "index"
	}
	// 只解析一次入口软链。后续正文、压缩文件和元数据都从同一内容寻址目录读取。
	for entry := clean; entry != "."; entry = filepath.Dir(entry) {
		dir, ok := activeEntryDirAt(root, entry)
		if !ok {
			continue
		}
		if !strings.HasPrefix(dir, filepath.Join(publish.DefaultArtifactRoot(), "artifacts")+string(filepath.Separator)) {
			return siteTarget{}
		}
		rest := strings.TrimPrefix(strings.TrimPrefix(clean, entry), "/")
		index := rest == ""
		// 白名单：产物目录下只对外公开 index.html（预压缩伴生文件由协商层内部读取）。
		if !index && rest != "index.html" {
			return siteTarget{entry: entry, dir: dir, blocked: true}
		}
		if index {
			rest = "index.html"
		}
		file := filepath.Join(dir, rest)
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			// 仍保留目录供重定向和页面访问判定；不能仅凭残留的 .gz 推断正文存在。
			file = ""
		}
		return siteTarget{entry: entry, dir: dir, file: file, index: index}
	}
	// /_assets/** 是内容寻址共享资产池（运行时脚本等），独立于 active 换代与产物目录白名单；
	// 预压缩伴生文件 .gz/.br 不直接对外暴露。
	if strings.HasPrefix(clean, "_assets/") {
		if strings.HasSuffix(clean, publish.PrecompressedSuffix) || strings.HasSuffix(clean, ".br") {
			return siteTarget{}
		}
		file := filepath.Join(publish.SharedAssetRoot(), filepath.FromSlash(clean))
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			return siteTarget{file: file, asset: true}
		}
		return siteTarget{}
	}
	// 只有根文件能直接提供；嵌套路径不能在换代后绕过入口的访问判定。
	if strings.Contains(clean, "/") {
		return siteTarget{}
	}
	file := filepath.Join(root, clean)
	if info, err := os.Lstat(file); err == nil && info.Mode().IsRegular() {
		return siteTarget{file: file}
	}
	return siteTarget{}
}

// SiteResponseFile 返回固定的响应文件及其是否为目录首页。
func SiteResponseFile(c *web.Ctx, prefix string) (string, bool) {
	t := requestTarget(c, prefix)
	return t.file, t.index
}
