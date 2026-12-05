package builtin

import (
	"io"
	"net/http"
	"path"
	"regexp"

	"go_wp/pkg/web"
)

const (
	storageCacheImmutable  = "public, max-age=31536000, immutable"
	storageCacheRevalidate = "public, max-age=0, must-revalidate"
)

var storageImmutableVariant = regexp.MustCompile(`_(?:thumb|small|medium|full)-\d+-[0-9a-f]{8}\.jpg$`)

func StorageCacheMiddleware() web.Middleware {
	return func(c *web.Ctx) {

		if storageImmutableVariant.MatchString(path.Base(c.Request().URL.Path)) {

			c.SetHeader("Cache-Control", storageCacheRevalidate)
			c.SetWriter(&storageCacheWriter{ResponseWriter: c.Writer()})
		} else {

			c.SetHeader("Cache-Control", storageCacheRevalidate)
		}
		c.Next()
	}
}

type storageCacheWriter struct {
	http.ResponseWriter
}

func (w *storageCacheWriter) WriteHeader(code int) {
	if isCacheableOK(code) {
		w.ResponseWriter.Header().Set("Cache-Control", storageCacheImmutable)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *storageCacheWriter) Write(b []byte) (int, error) {
	if isCacheableOK(statusOf(w.ResponseWriter)) {
		w.ResponseWriter.Header().Set("Cache-Control", storageCacheImmutable)
	}
	return w.ResponseWriter.Write(b)
}

// statusOf 读底层写出器已记录的状态码；拿不到时按 200 处理（尚未写出）。
func statusOf(w http.ResponseWriter) int {
	if sc, ok := w.(interface{ Status() int }); ok {
		return sc.Status()
	}
	return http.StatusOK
}

func isCacheableOK(code int) bool {
	return code >= http.StatusOK && code < http.StatusMultipleChoices
}

func (w *storageCacheWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *storageCacheWriter) ReadFrom(r io.Reader) (int64, error) {
	if isCacheableOK(statusOf(w.ResponseWriter)) {
		w.ResponseWriter.Header().Set("Cache-Control", storageCacheImmutable)
	}
	sfCommitHeader(w.ResponseWriter)
	return sfForward(w.ResponseWriter, r)
}
