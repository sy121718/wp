package realtime

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	json "go_wp/pkg/jsonx"
)

// DefaultWSPingInterval 是 WebSocket 协议级心跳间隔。
const DefaultWSPingInterval = 20 * time.Second

// DefaultWSMaxMessageBytes 是单帧读取上限（64 KiB）。
const DefaultWSMaxMessageBytes = 64 << 10

// DefaultWSMaxChannels 是单连接可同时订阅的频道数上限。
const DefaultWSMaxChannels = 32

// WSConfig 配置 WebSocket 端点。
type WSConfig struct {
	// Hub 是频道广播中心。
	Hub *Hub
	// ScopeOf 从可信请求上下文取身份。
	ScopeOf func(*http.Request) (Scope, error)
	// OriginPatterns 是允许的 Origin 模式；为空时只允许同源（严格 CSWSH 防护）。
	OriginPatterns []string
	// MaxMessageBytes 是单帧字节上限，<=0 用 DefaultWSMaxMessageBytes。
	MaxMessageBytes int64
	// PingInterval 是心跳间隔，<=0 用 DefaultWSPingInterval。
	PingInterval time.Duration
	// MaxChannels 是单连接订阅上限，<=0 用 DefaultWSMaxChannels。
	MaxChannels int
}

// NewWSHandler 构造 WebSocket 端点。
func NewWSHandler(cfg WSConfig) http.Handler {
	return &wsHandler{cfg: cfg}
}

type wsHandler struct {
	cfg WSConfig
}

func (h *wsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.cfg.Hub == nil || h.cfg.ScopeOf == nil {
		http.Error(w, "实时通道未配置", http.StatusServiceUnavailable)
		return
	}
	scope, err := h.cfg.ScopeOf(r)
	if err != nil {
		http.Error(w, "无有效的实时通道身份", http.StatusUnauthorized)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// 空切片 + 不跳过校验 = 只接受同源握手；要跨源必须显式列举允许的 Origin。
		OriginPatterns: h.cfg.OriginPatterns,
	})
	if err != nil {
		// Accept 已经写过响应（含 403），这里只结束。
		return
	}

	maxBytes := h.cfg.MaxMessageBytes
	if maxBytes <= 0 {
		maxBytes = DefaultWSMaxMessageBytes
	}
	conn.SetReadLimit(maxBytes)

	maxChannels := h.cfg.MaxChannels
	if maxChannels <= 0 {
		maxChannels = DefaultWSMaxChannels
	}
	pingInterval := h.cfg.PingInterval
	if pingInterval <= 0 {
		pingInterval = DefaultWSPingInterval
	}

	session := &wsSession{
		hub:         h.cfg.Hub,
		scope:       scope,
		conn:        conn,
		maxChannels: maxChannels,
		pingEvery:   pingInterval,
		out:         make(chan Frame, DefaultBuffer),
		ctrl:        make(chan []byte, 8),
		done:        make(chan struct{}),
		subs:        make(map[string]*Subscription),
	}
	session.run(r.Context())
}

// clientCommand 是客户端命令帧。频道名由客户端给，工程号永远来自 Scope。
type clientCommand struct {
	Type    string `json:"type"`
	Channel string `json:"channel"`
}

type wsSession struct {
	hub         *Hub
	scope       Scope
	conn        *websocket.Conn
	maxChannels int
	pingEvery   time.Duration

	mu   sync.Mutex
	subs map[string]*Subscription

	out  chan Frame
	ctrl chan []byte
	done chan struct{}

	wg        sync.WaitGroup
	forwardWg sync.WaitGroup
	closeOnce sync.Once
}

func (s *wsSession) run(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	s.wg.Add(2)
	go func() {
		defer s.wg.Done()
		defer func() { _ = recover() }()
		s.readLoop(ctx, cancel)
	}()
	go func() {
		defer s.wg.Done()
		defer func() { _ = recover() }()
		s.writeLoop(ctx, cancel)
	}()

	s.wg.Wait()
	s.unsubscribeAll()
	s.forwardWg.Wait()
	s.closeWith(websocket.StatusNormalClosure, "连接关闭")
}

func (s *wsSession) readLoop(ctx context.Context, cancel context.CancelFunc) {
	defer cancel()
	for {
		_, payload, err := s.conn.Read(ctx)
		if err != nil {
			return
		}
		var cmd clientCommand
		if err := json.Unmarshal(payload, &cmd); err != nil {
			s.pushError("命令格式非法")
			continue
		}
		switch strings.ToLower(strings.TrimSpace(cmd.Type)) {
		case "subscribe":
			s.subscribe(ctx, cmd.Channel)
		case "unsubscribe":
			s.unsubscribe(cmd.Channel)
		case "ping":
			// 应用层心跳：直接回 pong 帧（协议级心跳由 writeLoop 负责）。
			s.pushControl("pong", "", "")
		default:
			s.pushError("未知命令")
		}
	}
}

func (s *wsSession) subscribe(ctx context.Context, channel string) {
	channel = strings.TrimSpace(channel)
	if channel == "" {
		s.pushError("频道名不能为空")
		return
	}

	s.mu.Lock()
	if _, exists := s.subs[channel]; exists {
		s.mu.Unlock()
		s.pushControl("subscribed", channel, "")
		return
	}
	if len(s.subs) >= s.maxChannels {
		s.mu.Unlock()
		s.pushError("订阅数超过上限")
		return
	}
	s.mu.Unlock()

	sub, err := s.hub.Subscribe(ctx, s.scope, channel)
	if err != nil {
		s.pushError("订阅被拒绝")
		return
	}

	s.mu.Lock()
	if _, exists := s.subs[channel]; exists {
		s.mu.Unlock()
		sub.Close()
		return
	}
	s.subs[channel] = sub
	s.mu.Unlock()

	s.pushControl("subscribed", channel, "")
	s.forwardWg.Add(1)
	go func() {
		defer s.forwardWg.Done()
		defer func() { _ = recover() }()
		for {
			select {
			case <-ctx.Done():
				return
			case frame, ok := <-sub.C():
				if !ok {
					return
				}
				select {
				case s.out <- frame:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
}

func (s *wsSession) unsubscribe(channel string) {
	channel = strings.TrimSpace(channel)
	s.mu.Lock()
	sub, ok := s.subs[channel]
	delete(s.subs, channel)
	s.mu.Unlock()
	if ok && sub != nil {
		sub.Close()
	}
}

func (s *wsSession) unsubscribeAll() {
	s.mu.Lock()
	subs := make([]*Subscription, 0, len(s.subs))
	for ch, sub := range s.subs {
		subs = append(subs, sub)
		delete(s.subs, ch)
	}
	s.mu.Unlock()
	for _, sub := range subs {
		sub.Close()
	}
}

func (s *wsSession) writeLoop(ctx context.Context, cancel context.CancelFunc) {
	// 写入或心跳失败时必须取消会话 ctx，及时唤醒半开连接上阻塞的 readLoop，防止协程与连接泄漏。
	defer cancel()
	ticker := time.NewTicker(s.pingEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case frame := <-s.out:
			if err := s.writeFrame(ctx, frame); err != nil {
				return
			}
		case payload := <-s.ctrl:
			if err := s.conn.Write(ctx, websocket.MessageText, payload); err != nil {
				return
			}
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := s.conn.Ping(pingCtx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (s *wsSession) writeFrame(ctx context.Context, frame Frame) error {
	payload, err := encodeWSFrame(frame)
	if err != nil {
		return err
	}
	return s.conn.Write(ctx, websocket.MessageText, payload)
}

func (s *wsSession) pushControl(kind, channel, message string) {
	payload, err := json.Marshal(struct {
		Type    string `json:"type"`
		Channel string `json:"channel,omitempty"`
		Message string `json:"message,omitempty"`
	}{Type: kind, Channel: channel, Message: message})
	if err != nil {
		return
	}
	select {
	case s.ctrl <- payload:
	default:
	}
}

func (s *wsSession) pushError(message string) { s.pushControl("error", "", message) }

func (s *wsSession) closeWith(code websocket.StatusCode, reason string) {
	s.closeOnce.Do(func() {
		_ = s.conn.Close(code, reason)
	})
}

// encodeWSFrame 把帧编成客户端消息：Raw 或非 JSON 载荷按字符串发送，避免破坏协议。
func encodeWSFrame(frame Frame) ([]byte, error) {
	data := frame.Data
	if frame.Raw || !json.Valid(data) {
		quoted, err := json.Marshal(string(frame.Data))
		if err != nil {
			return nil, err
		}
		data = quoted
	}
	return json.Marshal(struct {
		Type    string `json:"type"`
		Channel string `json:"channel"`
		Event   string `json:"event,omitempty"`
		Data    any    `json:"data,omitempty"`
	}{
		Type:    "message",
		Channel: frame.Channel,
		Event:   frame.Event,
		Data:    json.RawMessage(data),
	})
}
