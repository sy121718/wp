package builtin

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

type sharedAssetETagEntry struct {
	size    int64
	modNano int64
	hashHex string
}

var (
	sharedAssetETagMu    sync.RWMutex
	sharedAssetETagCache = make(map[string]sharedAssetETagEntry)
)

const sharedAssetETagCacheMax = 2048

func cachedSharedAssetHash(filePath string) (sharedAssetETagEntry, bool) {
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return sharedAssetETagEntry{}, false
	}
	size := info.Size()
	modNano := info.ModTime().UnixNano()

	sharedAssetETagMu.RLock()
	if entry, ok := sharedAssetETagCache[filePath]; ok && entry.size == size && entry.modNano == modNano {
		sharedAssetETagMu.RUnlock()
		return entry, true
	}
	sharedAssetETagMu.RUnlock()

	data, err := os.ReadFile(filePath)
	if err != nil {
		return sharedAssetETagEntry{}, false
	}
	sum := sha256.Sum256(data)
	entry := sharedAssetETagEntry{size: size, modNano: modNano, hashHex: hex.EncodeToString(sum[:16])}

	sharedAssetETagMu.Lock()
	if len(sharedAssetETagCache) >= sharedAssetETagCacheMax {
		sharedAssetETagCache = make(map[string]sharedAssetETagEntry)
	}
	sharedAssetETagCache[filePath] = entry
	sharedAssetETagMu.Unlock()
	return entry, true
}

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
	siteCacheControl = "public, max-age=60, stale-while-revalidate=300"
)

// SiteCacheControlHeader 生成公开静态页面的 Cache-Control 响应头。
// edgeMaxAgeSec > 0 时追加 s-maxage=<秒>，让 Cloudflare/CDN 边缘节点按更长 TTL 缓存，
// 同时浏览器仍保持 60 秒短缓存 + ETag 条件校验；受保护页面由 AccessGuard 先写 private, no-store。
func SiteCacheControlHeader(edgeMaxAgeSec int) string {
	if edgeMaxAgeSec <= 0 {
		return siteCacheControl
	}
	return fmt.Sprintf("public, max-age=60, s-maxage=%d, stale-while-revalidate=300", edgeMaxAgeSec)
}

// SiteCacheMiddleware 给未受保护的站点页面加短缓存与弱 ETag（使用默认头，不下发 s-maxage）。
func SiteCacheMiddleware() web.Middleware {
	return SiteCacheMiddlewareWith(0)
}

// SiteCacheMiddlewareWith 给未受保护的站点页面加短缓存、可选边缘 s-maxage 与弱 ETag。
func SiteCacheMiddlewareWith(edgeMaxAgeSec int) web.Middleware {
	return SiteCacheMiddlewareWithProvider(func() int { return edgeMaxAgeSec })
}

// SiteCacheMiddlewareWithProvider 按运行期动态读取的 edgeMaxAgeSec 下发公开静态页缓存头，
// 供后台系统设置保存后无需重启即时生效；受保护页面由 AccessGuard 先写 private, no-store，绝不覆盖。
func SiteCacheMiddlewareWithProvider(edgeMaxAge func() int) web.Middleware {
	return func(c *web.Ctx) {
		if c.Request().Method != "GET" && c.Request().Method != "HEAD" {
			c.Next()
			return
		}
		if c.Header().Get("Cache-Control") != "" {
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
		if target.file == "" || target.blocked || (!target.asset && target.dir == "") {
			c.Next()
			return
		}
		variant := openSiteEncoding(c, target)
		defer variant.close()
		if pinned {
			c.Set(siteEncodingKey, variant)
		}
		suffix := ""
		if variant != nil {
			suffix = variant.etagSuffix
		}
		if target.asset {
			serveSharedAssetCache(c, target, suffix)
			return
		}

		etag := filepath.Base(target.dir) + suffix
		edgeSec := 0
		if edgeMaxAge != nil {
			edgeSec = edgeMaxAge()
		}
		c.SetHeader("ETag", `W/"`+etag+`"`)
		c.SetHeader("Cache-Control", SiteCacheControlHeader(edgeSec))
		addVaryAcceptEncoding(c.Header())
		c.Next()
	}
}

// serveSharedAssetCache 给 /_assets/** 内容寻址资产下发一年 immutable 缓存与字节摘要 ETag，
// 并在 If-None-Match 命中时短路 304（放在预压缩中间件之前，304 同样省掉压缩响应）。
func serveSharedAssetCache(c *web.Ctx, target siteTarget, suffix string) {
	entry, ok := cachedSharedAssetHash(target.file)
	if !ok {
		c.Next()
		return
	}
	etag := `"` + entry.hashHex + suffix + `"`
	// 伴生文件缺失时，后续实时 gzip 字节可能与发布时不同，使用独立弱标签。
	if suffix == "" && c.Request().Method == http.MethodGet && c.GetHeader("Range") == "" &&
		entry.size >= middleware.GzipMinSize && acceptsGzip(strings.Join(c.Request().Header.Values("Accept-Encoding"), ",")) &&
		middleware.IsGzipType(publish.AssetContentType(target.file)) {
		etag = `W/"` + entry.hashHex + `-live-gz"`
	}
	h := c.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	addVaryAcceptEncoding(h)
	if inm := c.Request().Header.Get("If-None-Match"); inm != "" && middleware.ETagListContains(inm, strings.TrimPrefix(etag, "W/")) {
		c.AbortWithStatus(http.StatusNotModified)
		return
	}
	c.Next()
}
