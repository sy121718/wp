package builtin

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

// 站点页面的缓存策略。
//
// 产物是内容寻址的：同一 URL 的内容在一次发布后就不再变化，直到下一次发布
// 把链接切到新产物。因此「短期内可缓存 + 可条件请求」是安全的：
//
//	· 访客在 max-age 内回看同一页 → 直接用浏览器缓存，零字节；
//	· 过了 max-age 回来 → 带 If-None-Match，命中 ETag 则只回 304 头；
//	· 发布新内容后，链接换到新产物，ETag 随之变化，缓存自然失效。
//
// 受保护页面（会员 / 密码）由 AccessGuard 自己写 `private, no-store`，
// 本中间件看到它已经写过 Cache-Control 就不再覆盖。
const (
	siteCacheControl    = "public, max-age=60, stale-while-revalidate=300"
	siteCacheCtxWritten = "site.cache.written"
)

// SiteCacheMiddleware 给未受保护的站点页面加短缓存与弱 ETag。
//
// 只有命中合法公开产物（index.html 存在）时才下发 public 缓存与 ETag；
// 未命中路径（404）与产物目录内被白名单拦截的请求一律不写 public 缓存。
// ETag 直接由产物目录名（内容哈希）派生，带 gzip 预压缩伴生文件时追加 "-gz" 后缀。
func SiteCacheMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		if c.Request().Method != "GET" && c.Request().Method != "HEAD" {
			c.Next()
			return
		}
		if c.Writer().Header().Get("Cache-Control") != "" {
			c.Next()
			return
		}

		// 单独挂载缓存中间件时不知道站点前缀，不能替后续静态处理器固定错误的入口。
		v, pinned := c.Get(siteTargetKey)
		target, _ := v.(siteTarget)
		if !pinned {
			if clean, ok := publish.CleanSiteRel(c.Request().URL.Path); ok {
				target = resolveTarget(clean)
			}
		}
		if target.asset {
			serveSharedAssetCache(c, target)
			return
		}
		if target.dir == "" || target.file == "" || target.blocked {
			c.Next()
			return
		}

		etag := filepath.Base(target.dir)
		if c.Request().Method == "GET" &&
			c.Request().Header.Get("Range") == "" &&
			acceptsGzip(c.Request().Header.Get("Accept-Encoding")) {
			if info, err := os.Stat(target.file + publish.PrecompressedSuffix); err == nil && !info.IsDir() {
				etag += "-gz"
			}
		}
		c.SetHeader("ETag", `W/"`+etag+`"`)
		c.SetHeader("Cache-Control", siteCacheControl)
		c.Next()
	}
}

// serveSharedAssetCache 给 /_assets/** 内容寻址资产下发一年 immutable 缓存与字节摘要 ETag，
// 并在 If-None-Match 命中时短路 304（放在预压缩中间件之前，304 同样省掉压缩响应）。
func serveSharedAssetCache(c *web.Ctx, target siteTarget) {
	data, err := os.ReadFile(target.file)
	if err != nil {
		c.Next()
		return
	}
	suffix := ""
	if c.Request().Method == http.MethodGet && acceptsGzip(c.Request().Header.Get("Accept-Encoding")) {
		if info, serr := os.Stat(target.file + publish.PrecompressedSuffix); serr == nil && !info.IsDir() {
			suffix = "-gz"
		}
	}
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:16]) + suffix + `"`
	h := c.Writer().Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	addVaryAcceptEncoding(h)
	if inm := c.Request().Header.Get("If-None-Match"); inm != "" && etagListContains(inm, etag) {
		c.AbortWithStatus(http.StatusNotModified)
		return
	}
	c.Next()
}

func etagListContains(header, etag string) bool {
	for _, part := range strings.Split(header, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "*" {
			return true
		}
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == etag {
			return true
		}
	}
	return false
}
