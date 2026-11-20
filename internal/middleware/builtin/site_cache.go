package builtin

import (
	"path/filepath"

	"github.com/gin-gonic/gin"

	publish "go_wp/pkg/publish"
)

// 站点页面的缓存策略。
//
// 产物是内容寻址的：同一 URL 的内容在一次发布后就不再变化，直到下一次发布
// 把链接切到新产物。因此「短期内可缓存 + 可条件请求」是安全的：
//   · 访客在 max-age 内回看同一页 → 直接用浏览器缓存，零字节；
//   · 过了 max-age 回来 → 带 If-None-Match，命中 ETag 则只回 304 头；
//   · 发布新内容后，链接换到新产物，ETag 随之变化，缓存自然失效。
//
// 受保护页面（会员 / 密码）由 AccessGuard 自己写 `private, no-store`，
// 本中间件看到它已经写过 Cache-Control 就不再覆盖。
const (
	siteCacheControl    = "public, max-age=60, stale-while-revalidate=300"
	siteCacheCtxWritten = "site.cache.written"
)

// SiteCacheMiddleware 给未受保护的站点页面加短缓存与 ETag。
//
// ETag 直接由产物目录名（内容哈希）派生：同一份产物永远得到同一个 ETag，
// 无需再读一次文件；访问面与发布面因此天然一致。
func SiteCacheMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != "GET" && c.Request.Method != "HEAD" {
			c.Next()
			return
		}
		if c.Writer.Header().Get("Cache-Control") != "" {
			c.Next()
			return
		}

		rel, inFace := SiteFaceRel("", c.Request.URL.Path)
		if !inFace {
			c.Next()
			return
		}
		clean, ok := publish.CleanSiteRel(rel)
		if !ok {
			c.Next()
			return
		}

		if etag := siteETagOf(clean); etag != "" {
			c.Header("ETag", etag)
		}
		c.Header("Cache-Control", siteCacheControl)
		c.Next()
	}
}

// siteETagOf 由「这次请求命中的产物目录名」生成强 ETag。
//
// 目录名就是内容哈希：产物一旦生成不再改写，因此 ETag 可以长期稳定。
// 没有命中任何产物（404 / 非页面资源）时返回空串，调用方不加 ETag。
func siteETagOf(clean string) string {
	root := publish.ActiveRoot()
	entry, ok := publish.ResolveActiveEntry(root, clean)
	if !ok {
		return ""
	}
	dir, ok := activeEntryDir(entry)
	if !ok {
		return ""
	}
	// 产物目录名就是内容哈希：不必再读文件，也不会随 mtime 漂移。
	hash := filepath.Base(dir)
	if hash == "" || hash == "." || hash == string(filepath.Separator) {
		return ""
	}
	return `"` + hash + `"`
}
