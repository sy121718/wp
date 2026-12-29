package builtin

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

var acceptsGzip = mw.AcceptsGzip

var addVaryAcceptEncoding = mw.AddVaryAcceptEncoding

const siteEncodingKey = "site.publication.encoding"

type siteEncoding struct {
	file                 *os.File
	info                 os.FileInfo
	encoding, etagSuffix string
}

func (v *siteEncoding) close() {
	if v != nil {
		if err := v.file.Close(); err != nil {
			logger.Scene("middleware").With("err", err).Warn("关闭站点预压缩文件失败")
		}
	}
}

// 缓存判定与直出使用同一份打开的文件，避免协商后文件变化导致 ETag 与正文分叉。
func openSiteEncoding(c *web.Ctx, target siteTarget) *siteEncoding {
	if target.file == "" || c.GetHeader("Range") != "" {
		return nil
	}
	gzipQ, brQ := mw.CompressionQualities(strings.Join(c.Request().Header.Values("Accept-Encoding"), ","))
	if !target.asset {
		brQ = 0
	}
	type candidate struct {
		quality          float64
		encoding, suffix string
	}
	order := [2]candidate{{brQ, "br", ".br"}, {gzipQ, "gzip", publish.PrecompressedSuffix}}
	if gzipQ > brQ {
		order[0], order[1] = order[1], order[0]
	}
	for _, option := range order {
		if option.quality <= 0 {
			continue
		}
		path := target.file + option.suffix
		info, err := os.Lstat(path)
		if err != nil {
			if !os.IsNotExist(err) {
				logger.Scene("middleware").With("err", err).Warn("检查站点预压缩文件失败")
			}
			continue
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			if !os.IsNotExist(err) {
				logger.Scene("middleware").With("err", err).Warn("打开站点预压缩文件失败")
			}
			continue
		}
		return &siteEncoding{file: f, info: info, encoding: option.encoding, etagSuffix: "-" + option.suffix[1:]}
	}
	return nil
}

func PrecompressedAssetMiddleware(prefix string) web.Middleware {
	return func(c *web.Ctx) {
		if c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead {
			return
		}
		target := requestTarget(c, prefix)
		pinned, ok := c.Get(siteEncodingKey)
		v, _ := pinned.(*siteEncoding)
		if !ok {
			v = openSiteEncoding(c, target)
			defer v.close()
		}
		if v == nil {
			return
		}
		h := c.Header()
		h.Set("Content-Encoding", v.encoding)
		h.Set("Content-Type", publish.AssetContentType(target.file))
		addVaryAcceptEncoding(h)
		h.Set("Content-Length", strconv.FormatInt(v.info.Size(), 10))
		http.ServeContent(newSendfileWriter(c.Writer()), c.Request(), filepath.Base(target.file), v.info.ModTime(), v.file)
		c.Abort()
	}
}
