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

// StorageCacheMiddleware 给存储面的响应定缓存策略：形状命中（带 generation+hash
// 的派生变体）且成功才 immutable，其余一律 must-revalidate。
//
// 中间件必须无条件包一层写出器：http.serveFile / ServeContent 的错误路径
// （Go 1.23+ 的 serveError）会先删掉 Cache-Control 再写 404，前置设的头活不到响应上，
// 而形状合法的 404 恰恰最不能被当成长期缓存（换图后旧变体会短暂缺失）。
func StorageCacheMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		immutable := storageImmutableVariant.MatchString(path.Base(c.Request().URL.Path))
		c.SetHeader("Cache-Control", storageCacheRevalidate)
		c.SetWriter(&storageCacheWriter{ResponseWriter: c.Writer(), immutable: immutable})
		c.Next()
	}
}

type storageCacheWriter struct {
	http.ResponseWriter
	// immutable 记录「路径形状允许长期缓存」，是否真的发 immutable 还看最终状态码。
	immutable bool
}

func (w *storageCacheWriter) WriteHeader(code int) {
	w.setCacheControl(code)
	w.ResponseWriter.WriteHeader(code)
}

func (w *storageCacheWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader() {
		w.setCacheControl(statusOf(w.ResponseWriter))
	}
	return w.ResponseWriter.Write(b)
}

// setCacheControl 在错误路径被清头之后重新落一次策略。
func (w *storageCacheWriter) setCacheControl(code int) {
	if w.immutable && isCacheableOK(code) {
		w.ResponseWriter.Header().Set("Cache-Control", storageCacheImmutable)
		return
	}
	w.ResponseWriter.Header().Set("Cache-Control", storageCacheRevalidate)
}

func (w *storageCacheWriter) wroteHeader() bool {
	return statusOf(w.ResponseWriter) != 0
}

// statusOf 读底层写出器已记录的状态码；未写出时为 0。
func statusOf(w http.ResponseWriter) int {
	if sc, ok := w.(interface{ Status() int }); ok {
		return sc.Status()
	}
	return 0
}

func isCacheableOK(code int) bool {
	return code >= http.StatusOK && code < http.StatusMultipleChoices
}

func (w *storageCacheWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *storageCacheWriter) ReadFrom(r io.Reader) (int64, error) {
	// 零拷贝路径不经过 WriteHeader：正文即将成功写出，按 200 落策略。
	w.setCacheControl(http.StatusOK)
	sfCommitHeader(w.ResponseWriter)
	return sfForward(w.ResponseWriter, r)
}
