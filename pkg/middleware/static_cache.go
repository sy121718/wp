package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strings"

	"go_wp/pkg/web"
)

// StaticCacheMiddleware 统一 /static 的缓存策略与条件请求：
//
//   - 带构建版本查询串 ?v=<sha> 的 URL 内容寻址稳定，下发一年 immutable；
//     不带版本的 URL 保持 no-cache 让浏览器每次校验。
//   - 传入嵌入资产 FS 时计算基于字节摘要的 ETag（按 gzip 变体区分），
//     If-None-Match 命中直接 304 短路；必须挂在预压缩中间件之前，否则
//     预压缩命中后会 Abort，缓存头与 304 永远执行不到。
func StaticCacheMiddleware(assets ...fs.FS) web.Middleware {
	var fsys fs.FS
	if len(assets) > 0 {
		fsys = assets[0]
	}
	return func(c *web.Ctx) {
		c.SetHeader("Cache-Control", staticCacheControlFor(c))
		if fsys == nil || (c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead) {
			c.Next()
			return
		}
		rel, ok := staticRelOf(c.Request().URL.Path)
		if !ok {
			c.Next()
			return
		}
		etag := staticAssetETag(fsys, rel, acceptsGzip(c.Request().Header.Get("Accept-Encoding")))
		if etag == "" {
			c.Next()
			return
		}
		h := c.Writer().Header()
		h.Set("ETag", etag)
		addVaryAcceptEncoding(h)
		if inm := c.Request().Header.Get("If-None-Match"); inm != "" && etagListContains(inm, etag) {
			c.AbortWithStatus(http.StatusNotModified)
			return
		}
		c.Next()
	}
}

func staticCacheControlFor(c *web.Ctx) string {
	if c != nil && c.Request() != nil && c.Request().URL != nil && strings.TrimSpace(c.Request().URL.Query().Get("v")) != "" {
		return "public, max-age=31536000, immutable"
	}
	return "no-cache, must-revalidate"
}

func staticAssetETag(assets fs.FS, rel string, gzipAccepted bool) string {
	data, err := fs.ReadFile(assets, rel)
	if err != nil {
		return ""
	}
	suffix := ""
	if gzipAccepted {
		if _, gerr := fs.Stat(assets, rel+".gz"); gerr == nil {
			suffix = "-gz"
		}
	}
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + suffix + `"`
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
