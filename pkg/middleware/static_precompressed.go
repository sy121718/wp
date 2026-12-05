package middleware

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"go_wp/pkg/web"
)

// PrecompressedStaticMiddleware 优先返回构建期生成的 .gz 版本，未命中则放行给后续运行时 gzip。
//
// 为什么要它：/static 目前每次请求都现压（StaticGzipMiddleware），CPU 随 QPS 增长。
// cmd/assetbuild 在构建期为可压缩资产生成确定性 .gz，这里只做「找得到就发、找不到就放行」，
// 不改变任何字节语义：未命中（客户端不接受 gzip、有 Range、没有 .gz）时链继续，
// 运行时 gzip 仍按原逻辑兜底。
func PrecompressedStaticMiddleware(assets fs.FS) web.Middleware {
	return func(c *web.Ctx) {
		if assets == nil || (c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead) {
			c.Next()
			return
		}
		if !acceptsGzip(c.Request().Header.Get("Accept-Encoding")) {
			c.Next()
			return
		}
		// Range 请求要求字节级定位，预压缩文件无法直接服务。
		if c.Request().Header.Get("Range") != "" {
			c.Next()
			return
		}
		rel, ok := staticRelOf(c.Request().URL.Path)
		if !ok {
			c.Next()
			return
		}
		gz, err := fs.ReadFile(assets, rel+".gz")
		if err != nil || len(gz) == 0 {
			c.Next()
			return
		}
		h := c.Writer().Header()
		h.Set("Content-Encoding", "gzip")
		h.Set("Content-Type", contentTypeOf(rel))
		h.Set("Content-Length", strconv.Itoa(len(gz)))
		addVaryAcceptEncoding(h)
		if c.Request().Method == http.MethodHead {
			c.WriteHeader(http.StatusOK)
			c.Abort()
			return
		}
		c.WriteHeader(http.StatusOK)
		_, _ = c.Writer().Write(gz)
		c.Abort()
	}
}

// staticRelOf 把 /static 下的 URL 转成复合资产逻辑键；越界路径不进入预压缩。
func staticRelOf(urlPath string) (string, bool) {
	const prefix = "/static/"
	if !strings.HasPrefix(urlPath, prefix) {
		return "", false
	}
	rel := strings.TrimPrefix(urlPath, prefix)
	if rel == "" {
		return "", false
	}
	// 含 .. 段的路径一律不进预压缩：Clean 会把越界路径折叠成合法键，
	// 交给后续静态服务按它自己的规则处理。
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", false
		}
	}
	clean := path.Clean("/" + rel)
	if clean == "/" {
		return "", false
	}
	return strings.TrimPrefix(clean, "/"), true
}

// contentTypeOf 按原始文件（不是 .gz）推断类型；与运行时 gzip 的出口保持一致。
func contentTypeOf(rel string) string {
	ext := strings.ToLower(path.Ext(rel))
	switch ext {
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json", ".map":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".xml":
		return "application/xml; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}
