package builtin

import (
	publish "go_wp/pkg/publish"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

var acceptsGzip = mw.AcceptsGzip

var addVaryAcceptEncoding = mw.AddVaryAcceptEncoding

func PrecompressedAssetMiddleware(prefix string) web.Middleware {
	return func(c *web.Ctx) {
		if c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead {
			return
		}

		if servePrecompressed(c, prefix) {
			return
		}
	}
}

func servePrecompressed(c *web.Ctx, prefix string) bool {

	if !acceptsGzip(c.Request().Header.Get("Accept-Encoding")) {
		return false
	}

	if c.Request().Header.Get("Range") != "" {
		return false
	}
	file, _ := SiteResponseFile(c, prefix)
	if file == "" {
		return false
	}
	f, err := os.Open(file + publish.PrecompressedSuffix)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}

	h := c.Writer().Header()
	h.Set("Content-Encoding", "gzip")

	h.Set("Content-Type", publish.AssetContentType(file))

	addVaryAcceptEncoding(h)

	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))

	http.ServeContent(newSendfileWriter(c.Writer()), c.Request(), filepath.Base(file), st.ModTime(), f)
	c.Abort()
	return true
}
