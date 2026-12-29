package middleware

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"go_wp/pkg/web"
)

const gzipMinSize = 1024

var gzipPool = sync.Pool{
	New: func() any {
		return gzip.NewWriter(io.Discard)
	},
}

func StaticGzipMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		if c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead {
			c.Next()
			return
		}
		w := &gzipResponseWriter{
			ResponseWriter: c.Writer(),
			accepts:        c.Request().Method == http.MethodGet && c.GetHeader("Range") == "" && acceptsGzip(strings.Join(c.Request().Header.Values("Accept-Encoding"), ",")),
		}
		c.SetWriter(w)
		defer w.close()
		c.Next()
	}
}

type gzipResponseWriter struct {
	http.ResponseWriter
	zw         *gzip.Writer
	status     int
	started    bool
	compressed bool
	accepts    bool
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if !w.started {
		w.status = code
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) start() {
	if w.started {
		return
	}
	w.started = true
	if w.status == 0 {
		w.status = http.StatusOK
	}

	addVaryAcceptEncoding(w.Header())
	if w.accepts && w.status == http.StatusOK && shouldCompressGzip(w.Header()) {
		w.compressed = true
		zw := gzipPool.Get().(*gzip.Writer)
		zw.Reset(w.ResponseWriter)
		w.zw = zw
		h := w.Header()
		h.Set("Content-Encoding", "gzip")

		h.Del("Content-Length")
	}
	w.ResponseWriter.WriteHeader(w.status)
}

func (w *gzipResponseWriter) Write(b []byte) (int, error) {
	w.start()
	if w.compressed {
		return w.zw.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	w.start()
	if w.compressed {
		return w.zw.Write([]byte(s))
	}
	return io.WriteString(w.ResponseWriter, s)
}

func (w *gzipResponseWriter) WriteHeaderNow() {
	w.start()
}

func (w *gzipResponseWriter) Flush() {
	w.start()
	if w.compressed {
		_ = w.zw.Flush()
	}
	_ = web.Flush(w.ResponseWriter)
}

func (w *gzipResponseWriter) close() {
	if !w.started && w.status == 0 {
		return
	}
	w.start()
	if w.compressed && w.zw != nil {
		_ = w.zw.Close()
		gzipPool.Put(w.zw)
		w.zw = nil
	}
}

func (w *gzipResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// ReadFrom 保留零拷贝：未压缩时把 ReaderFrom 交给内层 writer。
func (w *gzipResponseWriter) ReadFrom(r io.Reader) (int64, error) {
	w.start()
	if w.compressed {
		return io.Copy(writerOnly{w}, r)
	}
	// 与 gin 的 sendfile 判据一致：先 Flush 提交头，再让内层处理 ReaderFrom；
	// 内层没有 ReaderFrom 时用隐藏式 writer 包装，走普通 Copy。
	_ = web.Flush(w.ResponseWriter)
	if rf := zeroCopyTarget(w.ResponseWriter); rf != nil {
		return rf.ReadFrom(r)
	}
	return io.Copy(writerOnly{w.ResponseWriter}, r)
}

// writerOnly 隐藏底层可能实现的 ReaderFrom，避免 io.Copy 绕过 gzip。
type writerOnly struct{ io.Writer }

// CompressionQualities 返回可选的 gzip 和 br 权重。显式声明优先于通配符，
// 无效权重按拒绝处理；客户端明确更偏好明文时不选更低权重的编码。
func CompressionQualities(header string) (gzipQ, brQ float64) {
	gzipQ, brQ = -1, -1
	var wildcard, identity float64
	for part := range strings.SplitSeq(header, ",") {
		name, _, params := strings.Cut(part, ";")
		name = strings.TrimSpace(name)
		var dest *float64
		switch {
		case strings.EqualFold(name, "gzip"):
			dest = &gzipQ
		case strings.EqualFold(name, "br"):
			dest = &brQ
		case strings.EqualFold(name, "identity"):
			dest = &identity
		case name == "*":
			dest = &wildcard
		default:
			continue
		}
		*dest = 1
		if params {
			_, values, err := mime.ParseMediaType(strings.TrimSpace(part))
			if err != nil {
				*dest = 0
			} else if raw, ok := values["q"]; ok {
				q, err := strconv.ParseFloat(raw, 64)
				if err == nil && q > 0 && q <= 1 {
					*dest = q
				} else {
					*dest = 0
				}
			}
		}
	}
	if gzipQ < 0 {
		gzipQ = wildcard
	}
	if brQ < 0 {
		brQ = wildcard
	}
	if gzipQ < identity {
		gzipQ = 0
	}
	if brQ < identity {
		brQ = 0
	}
	return gzipQ, brQ
}

func acceptsGzip(header string) bool {
	gzipQ, _ := CompressionQualities(header)
	return gzipQ > 0
}

func addVaryAcceptEncoding(h http.Header) {
	web.AddVary(h, "Accept-Encoding")
}

func shouldCompressGzip(h http.Header) bool {
	if h.Get("Content-Encoding") != "" {
		return false
	}
	ct := h.Get("Content-Type")
	if ct == "" || !isGzipType(ct) {
		return false
	}
	if len := h.Get("Content-Length"); len != "" {
		n, err := strconv.Atoi(len)
		if err != nil || n < gzipMinSize {
			return false
		}
	}
	return true
}

func isGzipType(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	mt = strings.ToLower(mt)
	switch {
	case strings.HasPrefix(mt, "text/"):
		return true
	case strings.HasPrefix(mt, "application/javascript"),
		strings.HasPrefix(mt, "application/x-javascript"):
		return true
	case mt == "application/json",
		mt == "application/xml",
		mt == "application/wasm",
		mt == "image/svg+xml",
		mt == "font/ttf",
		mt == "font/otf",
		mt == "application/vnd.ms-fontobject":
		return true
	}
	return false
}

// AcceptsGzip 判定请求是否接受 gzip 编码。
func AcceptsGzip(header string) bool { return acceptsGzip(header) }

// AddVaryAcceptEncoding 给响应补 Vary: Accept-Encoding。
func AddVaryAcceptEncoding(h http.Header) { addVaryAcceptEncoding(h) }

// GzipMinSize 是实时压缩的最小响应体（字节）。
const GzipMinSize = gzipMinSize

// IsGzipType 判定 Content-Type 是否适合 gzip。
func IsGzipType(contentType string) bool { return isGzipType(contentType) }

// zeroCopyTarget 剥开包装后找到实现了 ReaderFrom 的 writer。
func zeroCopyTarget(w http.ResponseWriter) io.ReaderFrom {
	if rf, ok := w.(io.ReaderFrom); ok {
		return rf
	}
	if u, ok := w.(interface{ Unwrap() http.ResponseWriter }); ok {
		if inner := u.Unwrap(); inner != nil && inner != w {
			return zeroCopyTarget(inner)
		}
	}
	return nil
}
