package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/builder/editor"
	localcache "go_wp/pkg/cache"
	"go_wp/pkg/web"
)

const (
	// staticMetaCacheCapacity 是 ETag 元数据缓存的有界容量（键为相对路径）。
	staticMetaCacheCapacity = 256
	// staticGzipCacheCapacity 是预压缩字节缓存的有界容量（键为相对路径）。
	staticGzipCacheCapacity = 64
)

// staticStatSig 是文件新鲜度判据：无内容寻址版本时，mtime 或 size 变化即视为陈旧。
type staticStatSig struct {
	size    int64
	modTime time.Time
}

func (s staticStatSig) equal(other staticStatSig) bool {
	return s.size == other.size && s.modTime.Equal(other.modTime)
}

func staticStatOf(fsys fs.FS, name string) (staticStatSig, bool) {
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return staticStatSig{}, false
	}
	return staticStatSig{size: info.Size(), modTime: info.ModTime()}, true
}

type staticAssetMeta struct {
	file   staticStatSig
	digest string
	gz     staticStatSig
	hasGz  bool
}

// StaticCacheMiddleware 统一 /static 的缓存策略与条件请求：
//
//   - 只有查询串 ?v=<当前资产版本> 与当前复合资产版本一致时才下发一年 immutable；
//     版本缺失、未知或伪造时退回 no-cache，让浏览器每次校验。
//   - 所有分支都带 Vary: Accept-Encoding。
//   - 传入嵌入资产 FS 时计算基于字节摘要的 ETag（按 gzip 变体区分），并按相对路径
//     缓存于有界 LocalCache；文件 mtime/size 变化时重新读取计算。If-None-Match 命中
//     直接 304 短路；必须挂在预压缩中间件之前，否则预压缩命中后会 Abort，缓存头与
//     304 永远执行不到。
func StaticCacheMiddleware(assets ...fs.FS) web.Middleware {
	var fsys fs.FS
	if len(assets) > 0 {
		fsys = assets[0]
	}
	metaCache := localcache.NewLocalCache[string, staticAssetMeta](localcache.LocalOptions[string, staticAssetMeta]{
		Capacity: staticMetaCacheCapacity,
	})
	var (
		versionOnce sync.Once
		version     string
	)
	currentVersion := func() string {
		if fsys == nil {
			return ""
		}
		versionOnce.Do(func() {
			if v, err := editor.Version(fsys); err == nil {
				version = v
			}
		})
		return version
	}
	return func(c *web.Ctx) {
		h := c.Writer().Header()
		h.Set("Cache-Control", staticCacheControlFor(c, currentVersion))
		addVaryAcceptEncoding(h)
		if fsys == nil || (c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead) {
			c.Next()
			return
		}
		rel, ok := staticRelOf(c.Request().URL.Path)
		if !ok {
			c.Next()
			return
		}
		etag := staticAssetETag(fsys, metaCache, rel, acceptsGzip(c.Request().Header.Get("Accept-Encoding")))
		if etag == "" {
			c.Next()
			return
		}
		h.Set("ETag", etag)
		if inm := c.Request().Header.Get("If-None-Match"); inm != "" && ETagListContains(inm, etag) {
			c.AbortWithStatus(http.StatusNotModified)
			return
		}
		c.Next()
	}
}

func staticCacheControlFor(c *web.Ctx, assetVersion func() string) string {
	if c != nil && c.Request() != nil && c.Request().URL != nil {
		if v := strings.TrimSpace(c.Request().URL.Query().Get("v")); v != "" && assetVersion != nil && v == assetVersion() {
			return "public, max-age=31536000, immutable"
		}
	}
	return "no-cache, must-revalidate"
}

func staticAssetETag(assets fs.FS, cache *localcache.LocalCache[string, staticAssetMeta], rel string, gzipAccepted bool) string {
	info, err := fs.Stat(assets, rel)
	if err != nil {
		return ""
	}
	fileSig := staticStatSig{size: info.Size(), modTime: info.ModTime()}
	gzSig, hasGz := staticStatOf(assets, rel+".gz")

	meta, ok := cache.Get(rel)
	if !ok || !meta.file.equal(fileSig) || !meta.gz.equal(gzSig) || meta.hasGz != hasGz {
		data, err := fs.ReadFile(assets, rel)
		if err != nil {
			return ""
		}
		sum := sha256.Sum256(data)
		meta = staticAssetMeta{
			file:   fileSig,
			digest: hex.EncodeToString(sum[:16]),
			gz:     gzSig,
			hasGz:  hasGz,
		}
		cache.Set(rel, meta)
	}
	suffix := ""
	if gzipAccepted && meta.hasGz {
		suffix = "-gz"
	}
	return `"` + meta.digest + suffix + `"`
}

// ETagListContains 判断 If-None-Match 头是否命中给定 ETag。
func ETagListContains(header, etag string) bool {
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
