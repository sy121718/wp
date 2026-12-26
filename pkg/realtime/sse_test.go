package realtime

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newSSEServer(t *testing.T, hub *Hub, heartbeat time.Duration, scopeErr error) *httptest.Server {
	t.Helper()
	handler := NewSSEHandler(StreamConfig{
		Hub: hub,
		ScopeOf: func(*http.Request) (Scope, error) {
			if scopeErr != nil {
				return Scope{}, scopeErr
			}
			return scopeA, nil
		},
		ChannelOf: func(r *http.Request) (string, error) {
			return r.URL.Query().Get("channel"), nil
		},
		Heartbeat: heartbeat,
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func readSSEEvent(t *testing.T, reader *bufio.Reader) string {
	t.Helper()
	var buf strings.Builder
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("读取 SSE 失败: %v", err)
		}
		buf.WriteString(line)
		if line == "\n" {
			return buf.String()
		}
	}
	t.Fatal("等待 SSE 事件超时")
	return ""
}

// TestSSEStreamsPublishedHTML SSE 端点把 PublishHTML 的片段原样推给客户端。
func TestSSEStreamsPublishedHTML(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	server := newSSEServer(t, hub, time.Hour, nil)

	resp, err := http.Get(server.URL + "?channel=orders")
	if err != nil {
		t.Fatalf("连接 SSE: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type 应为 text/event-stream, got=%s", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store, no-cache, must-revalidate, private" {
		t.Fatalf("Cache-Control 应为 no-store, no-cache, must-revalidate, private, got=%s", cc)
	}
	if ab := resp.Header.Get("X-Accel-Buffering"); ab != "no" {
		t.Fatalf("X-Accel-Buffering 应为 no, got=%s", ab)
	}

	reader := bufio.NewReader(resp.Body)
	if head := readSSEEvent(t, reader); !strings.HasPrefix(head, ":") {
		t.Fatalf("首帧应是订阅确认注释, got=%q", head)
	}

	html := `<tr id="order-o1"><td>已支付</td></tr>`
	if err := hub.PublishHTML(context.Background(), "proj-a", "orders", "order-row", html); err != nil {
		t.Fatalf("发布: %v", err)
	}

	event := readSSEEvent(t, reader)
	if !strings.Contains(event, "event: order-row") || !strings.Contains(event, "data: "+html) {
		t.Fatalf("SSE 事件帧不符: %q", event)
	}
}

// TestSSEHeartbeat SSE 长连接按间隔发注释心跳，避免被反代判定为空闲。
func TestSSEHeartbeat(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	server := newSSEServer(t, hub, 20*time.Millisecond, nil)

	resp, err := http.Get(server.URL + "?channel=orders")
	if err != nil {
		t.Fatalf("连接 SSE: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	reader := bufio.NewReader(resp.Body)
	_ = readSSEEvent(t, reader)
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("读心跳: %v", err)
	}
	if !strings.HasPrefix(line, ": ping") {
		t.Fatalf("应是心跳注释, got=%q", line)
	}
}

// TestSSERejectsUnauthorizedIdentity 身份缺失直接 401，不建立流。
func TestSSERejectsUnauthorizedIdentity(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	server := newSSEServer(t, hub, time.Hour, errors.New("未登录"))

	resp, err := http.Get(server.URL + "?channel=orders")
	if err != nil {
		t.Fatalf("请求: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("应返回 401, got=%d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("未认证 SSE 应返回 no-store, got=%q", cc)
	}
}

// TestSSERejectsPrivateChannel 默认鉴权拒绝私密频道。
func TestSSERejectsPrivateChannel(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	server := newSSEServer(t, hub, time.Hour, nil)

	resp, err := http.Get(server.URL + "?channel=private-orders")
	if err != nil {
		t.Fatalf("请求: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("应返回 403, got=%d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("拒绝的 SSE 应返回 no-store, got=%q", cc)
	}
}

// TestSSEDisconnectUnsubscribes 客户端断开后订阅自动移除。
func TestSSEDisconnectUnsubscribes(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	server := newSSEServer(t, hub, time.Hour, nil)

	resp, err := http.Get(server.URL + "?channel=orders")
	if err != nil {
		t.Fatalf("连接: %v", err)
	}
	reader := bufio.NewReader(resp.Body)
	_ = readSSEEvent(t, reader)
	if got := hub.countSubscriptions("proj-a", "orders"); got != 1 {
		t.Fatalf("应存在 1 个订阅, got=%d", got)
	}

	_ = resp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.countSubscriptions("proj-a", "orders") == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("断连后订阅应自动退订")
}
