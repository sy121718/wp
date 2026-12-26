package realtime

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"go_wp/pkg/web"
)

// DefaultHeartbeat 是 SSE 心跳间隔。
const DefaultHeartbeat = 15 * time.Second

// StreamConfig 配置 SSE 端点。挂载时配合 middleware.NoWriteTimeout 使用。
type StreamConfig struct {
	// Hub 是频道广播中心。
	Hub *Hub
	// ScopeOf 从可信请求上下文取身份（会话/鉴权中间件注入）；不得从 query 读工程号。
	ScopeOf func(*http.Request) (Scope, error)
	// ChannelOf 只解析频道名；工程命名空间由 Scope.ProjectID 补。
	ChannelOf func(*http.Request) (string, error)
	// Heartbeat 是注释心跳间隔，<=0 用 DefaultHeartbeat。
	Heartbeat time.Duration
}

// NewSSEHandler 构造 text/event-stream 端点。
//
// 每个连接一个订阅；客户端断开、订阅被服务端切断或写失败时自动退订。
func NewSSEHandler(cfg StreamConfig) http.Handler {
	return &sseHandler{cfg: cfg}
}

type sseHandler struct {
	cfg StreamConfig
}

func (h *sseHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	web.SetNoStore(w.Header())
	if h.cfg.Hub == nil || h.cfg.ScopeOf == nil || h.cfg.ChannelOf == nil {
		http.Error(w, "实时通道未配置", http.StatusServiceUnavailable)
		return
	}
	scope, err := h.cfg.ScopeOf(r)
	if err != nil {
		http.Error(w, "无有效的实时通道身份", http.StatusUnauthorized)
		return
	}
	channel, err := h.cfg.ChannelOf(r)
	if err != nil {
		http.Error(w, "频道参数非法", http.StatusBadRequest)
		return
	}
	sub, err := h.cfg.Hub.Subscribe(r.Context(), scope, channel)
	if err != nil {
		status := http.StatusForbidden
		if errors.Is(err, ErrChannelInvalid) {
			status = http.StatusBadRequest
		}
		http.Error(w, "无权订阅该频道", status)
		return
	}
	defer sub.Close()

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "当前服务器不支持流式响应", http.StatusInternalServerError)
		return
	}

	header := w.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	web.SetNoCache(header)
	header.Set("Connection", "keep-alive")
	// 反代（Nginx）对 SSE 的缓冲必须显式关闭，否则消息会被攒着不发。
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()

	heartbeat := h.cfg.Heartbeat
	if heartbeat <= 0 {
		heartbeat = DefaultHeartbeat
	}
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Done():
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case frame, ok := <-sub.C():
			if !ok {
				return
			}
			if err := writeSSEFrame(w, frame); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// writeSSEFrame 按 SSE 规范写出事件帧：data 按行拆分，空行结束一帧。
func writeSSEFrame(w io.Writer, frame Frame) error {
	var buf strings.Builder
	if frame.Event != "" {
		buf.WriteString("event: ")
		buf.WriteString(sanitizeSSEField(frame.Event))
		buf.WriteByte('\n')
	}
	for _, line := range strings.Split(string(frame.Data), "\n") {
		buf.WriteString("data: ")
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	buf.WriteByte('\n')
	_, err := io.WriteString(w, buf.String())
	return err
}

// sanitizeSSEField 去掉事件名里的换行，避免注入额外字段。
func sanitizeSSEField(v string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(v)
}
