package web

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Redirect 发起一次跳转。
//
// 只在真实语义是跳转时用（登录后回首页、旧路径迁移）。普通成功导航由发起模板
// 显式决定，后端不发 302 —— 那会让 HTMX 局部交换把整页塞进目标区域。
func Redirect(status int, location string) Result {
	return redirectResult{status: status, location: location}
}

type redirectResult struct {
	status   int
	location string
}

func (r redirectResult) Render(c *Ctx) error {
	if r.status <= 0 {
		r.status = http.StatusFound
	}
	http.Redirect(c.Writer(), c.Request(), r.location, r.status)
	return nil
}

// Bytes 直接写出字节（编译预览、导出文件、生成图表）。
func Bytes(contentType string, body []byte) Result {
	return dataResult{contentType: contentType, body: body}
}

type dataResult struct {
	contentType string
	body        []byte
}

func (r dataResult) Render(c *Ctx) error {
	if r.contentType != "" {
		c.Header().Set("Content-Type", r.contentType)
	}
	c.Header().Set("Content-Length", strconv.Itoa(len(r.body)))
	c.Writer().WriteHeader(http.StatusOK)
	_, err := c.Writer().Write(r.body)
	return err
}

// File 把磁盘文件作为响应体（下载、原始图片）。
//
// 不允许调用方传任意路径：路径由调用方在本层之外从受控来源解析，
// 这里只做「存在即发、否则 404」。
func File(path string) Result { return fileResult{path: path, download: ""} }

// Download 同 File，但强制浏览器按给定文件名下载。
func Download(path, filename string) Result {
	return fileResult{path: path, download: filename}
}

type fileResult struct {
	path     string
	download string
}

func (r fileResult) Render(c *Ctx) error {
	f, err := os.Open(filepath.Clean(r.path))
	if err != nil {
		return Err(http.StatusNotFound, "文件不存在").Render(c)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return Err(http.StatusNotFound, "文件不存在").Render(c)
	}
	if r.download != "" {
		c.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(r.download))
	}
	if ctype := contentTypeOf(r.path); ctype != "" {
		c.Header().Set("Content-Type", ctype)
	}
	c.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	c.Writer().WriteHeader(http.StatusOK)
	_, copyErr := io.Copy(c.Writer(), f)
	return copyErr
}

func contentTypeOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".pdf":
		return "application/pdf"
	case ".zip":
		return "application/zip"
	case ".txt", ".log":
		return "text/plain; charset=utf-8"
	}
	return ""
}

// SSE 把一条事件流交给调用方驱动。
//
// 写出顺序固定：头 → 200 → 首条注释帧 → 逐帧 Flush。调用方只需按帧写
// `event:`/`data:` 或注释行；连接断开由 req.Context() 感知，本层不猜超时。
func SSE(fn func(w SSEWriter) error) Result { return sseResult{fn: fn} }

// SSEWriter 是 SSE 的帧写出器。
type SSEWriter struct {
	w http.ResponseWriter
}

// Event 写一条具名事件帧。
func (s SSEWriter) Event(event string, data []byte) error {
	if event != "" {
		if _, err := io.WriteString(s.w, "event: "+event+"\n"); err != nil {
			return err
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if _, err := io.WriteString(s.w, "data: "+line+"\n"); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(s.w, "\n"); err != nil {
		return err
	}
	return flushWriter(s.w)
}

// Comment 写一条注释帧（心跳与连接确认）。
func (s SSEWriter) Comment(text string) error {
	if _, err := io.WriteString(s.w, ": "+text+"\n\n"); err != nil {
		return err
	}
	return flushWriter(s.w)
}

type sseResult struct{ fn func(w SSEWriter) error }

func (r sseResult) Render(c *Ctx) error {
	h := c.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	c.Writer().WriteHeader(http.StatusOK)
	if err := flushWriter(c.Writer()); err != nil {
		return err
	}
	return r.fn(SSEWriter{w: c.Writer()})
}

// Flush 立刻把已写出的内容发给客户端（SSE 与流式下载用）。
//
// 优先走 http.ResponseController：它会沿 Unwrap 链找到真正支持 Flush 的那一层。
func Flush(w http.ResponseWriter) error { return flushWriter(w) }

// flushWriter 优先走 ResponseController（穿透包装写出器），退化时用 Flusher。
func flushWriter(w http.ResponseWriter) error {
	if err := http.NewResponseController(w).Flush(); err == nil {
		return nil
	}
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	return nil
}
