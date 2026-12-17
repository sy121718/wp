package middleware

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	localcache "go_wp/pkg/cache"
	"go_wp/pkg/web"
)

// staticGzipBlob 是预压缩文件按相对路径缓存的有界字节副本及其新鲜度签名。
type staticGzipBlob struct {
	sig  staticStatSig
	data []byte
}

// PrecompressedStaticMiddleware 优先返回构建期生成的 .gz 版本，未命中则放行给后续运行时 gzip。
//
// 为什么要它：/static 目前每次请求都现压（StaticGzipMiddleware），CPU 随 QPS 增长。
// cmd/assetbuild 在构建期为可压缩资产生成确定性 .gz，这里只做「找得到就发、找不到就放行」，
// 不改变任何字节语义：未命中（客户端不接受 gzip、有 Range、没有 .gz）时链继续，
// 运行时 gzip 仍按原逻辑兜底。已命中的 .gz 字节按相对路径缓存在有界 LocalCache 中，
// 相邻请求不再整份 ReadFile；文件 mtime/size 变化时重新读取。
func PrecompressedStaticMiddleware(assets fs.FS) web.Middleware {
	gzCache := localcache.NewLocalCache[string, staticGzipBlob](localcache.LocalOptions[string, staticGzipBlob]{
		Capacity: staticGzipCacheCapacity,
	})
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
		gz, ok := staticGzipFor(assets, gzCache, rel)
		if !ok {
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

// staticGzipFor 读取（或复用缓存的）rel+".gz" 字节；文件不存在或为空时返回未命中。
func staticGzipFor(assets fs.FS, cache *localcache.LocalCache[string, staticGzipBlob], rel string) ([]byte, bool) {
	name := rel + ".gz"
	info, err := fs.Stat(assets, name)
	if err != nil || info.Size() == 0 {
		return nil, false
	}
	sig := staticStatSig{size: info.Size(), modTime: info.ModTime()}
	if blob, ok := cache.Get(rel); ok && blob.sig.equal(sig) && len(blob.data) > 0 {
		return blob.data, true
	}
	data, err := fs.ReadFile(assets, name)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	// 读取后再取一次元数据，让缓存签名对应刚读到的字节。
	if latest, serr := staticStatOf(assets, name); serr {
		sig = latest
	}
	cache.Set(rel, staticGzipBlob{sig: sig, data: data})
	return data, true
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
