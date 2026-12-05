package web

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
)

// statusWriter 记录状态码与已写字节数，并让原生能力继续穿透。
//
// 为什么需要它：底座要在「已写出」之后拒绝重写响应（错误不能换掉已经发给
// 客户端的正文），而 http.ResponseWriter 本身不告诉你写没写过。
//
// Unwrap 让 http.ResponseController 找到底层连接：SSE 的 Flush、
// 下载的 SetWriteDeadline、WebSocket 的 Hijack 都依赖这条链，
// 少一层 Unwrap 就会在运行期报「不支持 Flush」。
type statusWriter struct {
	http.ResponseWriter
	status    int
	written   int64
	committed bool
}

func newStatusWriter(w http.ResponseWriter) *statusWriter {
	return &statusWriter{ResponseWriter: w}
}

// replace 换掉底层写出器，保留已记录的状态与字节数。
//
// 压缩、计数这类包装中间件要在链中替换写出器：替换的是「往里写的那一层」，
// 状态记录必须留在最外层，否则已写出的判断会在包装后失效。
func (w *statusWriter) replace(next http.ResponseWriter) *statusWriter {
	if next == nil {
		return w
	}
	return &statusWriter{
		ResponseWriter: next,
		status:         w.status,
		written:        w.written,
		committed:      w.committed,
	}
}

// WriteHeader 只记第一次：重复调用是协议错误，这里静默忽略而不 panic。
func (w *statusWriter) WriteHeader(status int) {
	if w.committed {
		return
	}
	w.status = status
	w.committed = true
	w.ResponseWriter.WriteHeader(status)
}

// Write 在首次写入时补 200 状态码，并累计写出的字节数。
func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	w.written += int64(n)
	return n, err
}

// ReadFrom 让零拷贝（sendfile）穿过底座：静态文件服务用 io.Copy 写正文，
// 只有写出器链上还能问到 io.ReaderFrom 时 net/http 才会走 sendfile；
// 少了这一层，静态资产一律退化成 32KB 缓冲拷贝。
func (w *statusWriter) ReadFrom(r io.Reader) (int64, error) {
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}
	if rf := readerFromBelow(w.ResponseWriter); rf != nil {
		n, err := rf.ReadFrom(r)
		w.written += n
		return n, err
	}
	// 兜底：mask 掉自身的 ReadFrom，避免 io.Copy 回头再调本方法。
	n, err := io.Copy(plainWriter{w.ResponseWriter}, r)
	w.written += n
	return n, err
}

// readerFromBelow 沿 Unwrap 链找到真正吃 io.ReaderFrom 的那一层（传输层）。
func readerFromBelow(w http.ResponseWriter) io.ReaderFrom {
	for depth := 0; w != nil && depth < 8; depth++ {
		if rf, ok := w.(io.ReaderFrom); ok {
			return rf
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil
		}
		w = u.Unwrap()
	}
	return nil
}

// plainWriter 只保留 Write：给 io.Copy 用，剥掉 ReaderFrom 防自递归。
type plainWriter struct{ http.ResponseWriter }

// Status 返回已写出的状态码；未写出时为 0。
func (w *statusWriter) Status() int { return w.status }

// Written 报告是否已经写出响应头或正文。
func (w *statusWriter) Written() bool { return w.committed || w.written > 0 }

// Unwrap 暴露底层 ResponseWriter，供 http.ResponseController 与 Hijack 使用。
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush 实现 http.Flusher：SSE 与流式下载依赖它。
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack 实现 http.Hijacker：WebSocket 升级依赖它。
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("web: 底层 ResponseWriter 不支持 Hijack")
	}
	return h.Hijack()
}
