package realtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	json "go_wp/pkg/jsonx"
)

func newWSServer(t *testing.T, hub *Hub, cfg WSConfig) (*httptest.Server, string) {
	t.Helper()
	cfg.Hub = hub
	server := httptest.NewServer(NewWSHandler(cfg))
	t.Cleanup(server.Close)
	return server, "ws" + strings.TrimPrefix(server.URL, "http")
}

func dialWS(t *testing.T, url string) (*websocket.Conn, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("连接 WebSocket: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn, ctx
}

func writeCommand(t *testing.T, conn *websocket.Conn, ctx context.Context, body string) {
	t.Helper()
	if err := conn.Write(ctx, websocket.MessageText, []byte(body)); err != nil {
		t.Fatalf("发送命令 %s: %v", body, err)
	}
}

func readWSMessage(t *testing.T, conn *websocket.Conn, ctx context.Context) map[string]any {
	t.Helper()
	_, payload, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("读取 WebSocket 消息: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("消息不是 JSON: %s", payload)
	}
	return decoded
}

// TestWSSubscribeAndReceive 订阅后能收到频道推送（含 HTML 片段）。
func TestWSSubscribeAndReceive(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	_, url := newWSServer(t, hub, WSConfig{
		ScopeOf: func(*http.Request) (Scope, error) { return scopeA, nil },
	})
	conn, ctx := dialWS(t, url)

	writeCommand(t, conn, ctx, `{"type":"subscribe","channel":"orders"}`)
	if msg := readWSMessage(t, conn, ctx); msg["type"] != "subscribed" || msg["channel"] != "orders" {
		t.Fatalf("订阅确认不符: %v", msg)
	}

	if err := hub.PublishHTML(context.Background(), "proj-a", "orders", "order-row", `<tr id="o1"></tr>`); err != nil {
		t.Fatalf("发布: %v", err)
	}
	msg := readWSMessage(t, conn, ctx)
	if msg["type"] != "message" || msg["event"] != "order-row" || msg["data"] != `<tr id="o1"></tr>` {
		t.Fatalf("推送消息不符: %v", msg)
	}
}

// TestWSRejectsCrossOriginHandshake 非白名单 Origin 的握手被拒（防 CSWSH）。
func TestWSRejectsCrossOriginHandshake(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	_, url := newWSServer(t, hub, WSConfig{
		ScopeOf: func(*http.Request) (Scope, error) { return scopeA, nil },
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://evil.example"}},
	})
	if err == nil {
		t.Fatal("跨源握手应被拒绝")
	}
	if resp != nil && resp.StatusCode != http.StatusForbidden {
		t.Fatalf("应返回 403, got=%d", resp.StatusCode)
	}
}

// TestWSAllowsConfiguredOrigin 显式白名单后跨源可用。
func TestWSAllowsConfiguredOrigin(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	_, url := newWSServer(t, hub, WSConfig{
		ScopeOf:        func(*http.Request) (Scope, error) { return scopeA, nil },
		OriginPatterns: []string{"trusted.example"},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"https://trusted.example"}},
	})
	if err != nil {
		t.Fatalf("白名单 Origin 应放行: %v", err)
	}
	conn.CloseNow()
}

// TestWSKickClosesConnection 权限撤销后在途 WebSocket 连接收到 kicked 并断开。
func TestWSKickClosesConnection(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	_, url := newWSServer(t, hub, WSConfig{
		ScopeOf: func(*http.Request) (Scope, error) { return scopeA, nil },
	})
	conn, ctx := dialWS(t, url)

	writeCommand(t, conn, ctx, `{"type":"subscribe","channel":"orders"}`)
	_ = readWSMessage(t, conn, ctx)

	if n := hub.KickUser("proj-a", "user-1"); n != 1 {
		t.Fatalf("应踢掉 1 个订阅, got=%d", n)
	}
	msg := readWSMessage(t, conn, ctx)
	if msg["event"] != EventKicked {
		t.Fatalf("应收到 kicked 帧, got=%v", msg)
	}
	// 连接随后关闭：再读必然失败。
	readCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, _, err := conn.Read(readCtx); err == nil {
		t.Fatal("被踢连接应已关闭")
	}
}

// TestWSMaxChannelsLimit 超过订阅上限时返回错误帧，不建订阅。
func TestWSMaxChannelsLimit(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	_, url := newWSServer(t, hub, WSConfig{
		ScopeOf:     func(*http.Request) (Scope, error) { return scopeA, nil },
		MaxChannels: 1,
	})
	conn, ctx := dialWS(t, url)

	writeCommand(t, conn, ctx, `{"type":"subscribe","channel":"orders"}`)
	_ = readWSMessage(t, conn, ctx)

	writeCommand(t, conn, ctx, `{"type":"subscribe","channel":"other"}`)
	msg := readWSMessage(t, conn, ctx)
	if msg["type"] != "error" {
		t.Fatalf("超过上限应返回错误帧, got=%v", msg)
	}
	if got := hub.countSubscriptions("proj-a", "orders"); got != 1 {
		t.Fatalf("已有订阅应保持, got=%d", got)
	}
}

// TestWSUnsubscribeStopsPush 退订后不再收到该频道消息。
func TestWSUnsubscribeStopsPush(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	_, url := newWSServer(t, hub, WSConfig{
		ScopeOf:      func(*http.Request) (Scope, error) { return scopeA, nil },
		PingInterval: time.Hour,
	})
	conn, ctx := dialWS(t, url)

	writeCommand(t, conn, ctx, `{"type":"subscribe","channel":"orders"}`)
	_ = readWSMessage(t, conn, ctx)
	writeCommand(t, conn, ctx, `{"type":"unsubscribe","channel":"orders"}`)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.countSubscriptions("proj-a", "orders") == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := hub.Publish(context.Background(), "proj-a", "orders", "order.paid", 1); err != nil {
		t.Fatalf("发布: %v", err)
	}
	readCtx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, _, err := conn.Read(readCtx); err == nil {
		t.Fatal("退订后不应再收到消息")
	}
}

// TestWSRejectsMissingIdentity 无身份直接 401，不升级连接。
func TestWSRejectsMissingIdentity(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	_, url := newWSServer(t, hub, WSConfig{
		ScopeOf: func(*http.Request) (Scope, error) { return Scope{}, ErrScopeRequired },
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, url, nil)
	if err == nil {
		t.Fatal("无身份握手应失败")
	}
	if resp != nil && resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("应返回 401, got=%d", resp.StatusCode)
	}
}
