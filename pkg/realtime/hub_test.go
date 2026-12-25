package realtime

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	json "go_wp/pkg/jsonx"
)

var (
	scopeA = Scope{ProjectID: "proj-a", UserID: "user-1"}
	scopeB = Scope{ProjectID: "proj-b", UserID: "user-2"}
)

// allowAll 供需要在私密频道上验证传输语义的用例使用（鉴权本身另有专测）。
var allowAll = AuthorizerFunc(func(context.Context, Scope, string, Visibility) error { return nil })

func recvFrame(t *testing.T, sub *Subscription, timeout time.Duration) Frame {
	t.Helper()
	select {
	case frame, ok := <-sub.C():
		if !ok {
			t.Fatal("订阅已关闭，未收到期望帧")
		}
		return frame
	case <-time.After(timeout):
		t.Fatal("等待帧超时")
		return Frame{}
	}
}

func expectNoFrame(t *testing.T, sub *Subscription, wait time.Duration) {
	t.Helper()
	select {
	case frame := <-sub.C():
		t.Fatalf("不应收到帧, got=%+v", frame)
	case <-time.After(wait):
	}
}

func mustNewHub(t *testing.T, cfg Config) *Hub {
	t.Helper()
	hub, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return hub
}

// TestCrossProjectIsolation 工程 A 与 B 订阅同名频道，彼此不可见。
func TestCrossProjectIsolation(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()

	subA, err := hub.Subscribe(context.Background(), scopeA, "orders")
	if err != nil {
		t.Fatalf("A 订阅: %v", err)
	}
	subB, err := hub.Subscribe(context.Background(), scopeB, "orders")
	if err != nil {
		t.Fatalf("B 订阅: %v", err)
	}

	if err := hub.Publish(context.Background(), scopeA.ProjectID, "orders", "order.paid", map[string]string{"id": "o-1"}); err != nil {
		t.Fatalf("发布: %v", err)
	}

	frame := recvFrame(t, subA, time.Second)
	if frame.Event != "order.paid" {
		t.Fatalf("A 应收到事件, got=%s", frame.Event)
	}
	expectNoFrame(t, subB, 100*time.Millisecond)
	if subA.Key() == subB.Key() {
		t.Fatalf("不同工程的同名频道物理键必须不同: %s", subA.Key())
	}
}

// TestPublishHTMLKeepsRawFragment HTMX 局部更新走 HTML 片段，不做 JSON 包装。
func TestPublishHTMLKeepsRawFragment(t *testing.T) {
	hub := mustNewHub(t, Config{Authorizer: allowAll})
	defer hub.Close()

	sub, err := hub.Subscribe(context.Background(), scopeA, "private-orders")
	if err != nil {
		t.Fatalf("订阅: %v", err)
	}
	html := `<tr id="order-o1"><td>已支付</td></tr>`
	if err := hub.PublishHTML(context.Background(), scopeA.ProjectID, "private-orders", "order-row", html); err != nil {
		t.Fatalf("发布 HTML: %v", err)
	}
	frame := recvFrame(t, sub, time.Second)
	if !frame.Raw || string(frame.Data) != html {
		t.Fatalf("HTML 帧应原样保留, raw=%v data=%s", frame.Raw, frame.Data)
	}
}

// TestOverflowSendsResync 慢消费者不阻塞广播，溢出后收到 resync。
func TestOverflowSendsResync(t *testing.T) {
	hub := mustNewHub(t, Config{Buffer: 1})
	defer hub.Close()

	sub, err := hub.Subscribe(context.Background(), scopeA, "events")
	if err != nil {
		t.Fatalf("订阅: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := hub.Publish(context.Background(), scopeA.ProjectID, "events", "tick", i); err != nil {
			t.Fatalf("发布 %d: %v", i, err)
		}
	}

	frame := recvFrame(t, sub, time.Second)
	if frame.Event != EventResync {
		t.Fatalf("溢出后应收到 resync, got=%s", frame.Event)
	}
	if sub.Resyncs() == 0 {
		t.Fatal("应记录溢出次数")
	}
}

// TestOverflowDisconnect 断连策略下订阅被关闭。
func TestOverflowDisconnect(t *testing.T) {
	hub := mustNewHub(t, Config{Buffer: 1, Overflow: OverflowDisconnect})
	defer hub.Close()

	sub, err := hub.Subscribe(context.Background(), scopeA, "events")
	if err != nil {
		t.Fatalf("订阅: %v", err)
	}
	for i := 0; i < 5; i++ {
		_ = hub.Publish(context.Background(), scopeA.ProjectID, "events", "tick", i)
	}
	deadline := time.After(time.Second)
	for {
		select {
		case <-sub.Done():
			return
		case <-deadline:
			t.Fatal("断连策略应在溢出后关闭订阅")
		}
	}
}

// TestKickUserClosesConnections 权限撤销后立即断连，后续消息不再到达。
func TestKickUserClosesConnections(t *testing.T) {
	hub := mustNewHub(t, Config{Authorizer: allowAll})
	defer hub.Close()

	sub, err := hub.Subscribe(context.Background(), scopeA, "private-orders")
	if err != nil {
		t.Fatalf("订阅: %v", err)
	}
	other, err := hub.Subscribe(context.Background(), Scope{ProjectID: "proj-a", UserID: "user-9"}, "private-orders")
	if err != nil {
		t.Fatalf("他人订阅: %v", err)
	}

	if n := hub.KickUser("proj-a", "user-1"); n != 1 {
		t.Fatalf("应踢掉 1 个订阅, got=%d", n)
	}
	select {
	case <-sub.Done():
	case <-time.After(time.Second):
		t.Fatal("被踢订阅应立即关闭")
	}
	if !sub.Kicked() {
		t.Fatal("被踢订阅应标记 Kicked")
	}

	if err := hub.Publish(context.Background(), "proj-a", "private-orders", "order.paid", 1); err != nil {
		t.Fatalf("发布: %v", err)
	}
	recvFrame(t, other, time.Second) // 他人不受影响
}

// TestRevokeChannelOnlyClosesTarget 只切断指定用户在指定频道的订阅。
func TestRevokeChannelOnlyClosesTarget(t *testing.T) {
	hub := mustNewHub(t, Config{Authorizer: allowAll})
	defer hub.Close()

	target, _ := hub.Subscribe(context.Background(), scopeA, "private-a")
	sibling, _ := hub.Subscribe(context.Background(), scopeA, "private-b")

	if n := hub.RevokeChannel("proj-a", "user-1", "private-a"); n != 1 {
		t.Fatalf("应撤销 1 个订阅, got=%d", n)
	}
	select {
	case <-target.Done():
	case <-time.After(time.Second):
		t.Fatal("目标频道订阅应关闭")
	}
	select {
	case <-sibling.Done():
		t.Fatal("其他频道订阅不应受影响")
	default:
	}
}

// TestAuthorizerGate 鉴权失败不建订阅。
func TestAuthorizerGate(t *testing.T) {
	hub := mustNewHub(t, Config{Authorizer: AuthorizerFunc(func(_ context.Context, _ Scope, channel string, _ Visibility) error {
		if channel == "private-secret" {
			return ErrNotAuthorized
		}
		return nil
	})})
	defer hub.Close()

	if _, err := hub.Subscribe(context.Background(), scopeA, "private-secret"); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("应被鉴权拒绝, got=%v", err)
	}
	if _, err := hub.Subscribe(context.Background(), scopeA, "public-feed"); err != nil {
		t.Fatalf("公开频道应放行, got=%v", err)
	}
}

// TestPrivateChannelRejectedByDefault 未配置鉴权时私密频道默认拒绝。
func TestPrivateChannelRejectedByDefault(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	if _, err := hub.Subscribe(context.Background(), scopeA, "private-orders"); !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("默认应拒绝私密频道, got=%v", err)
	}
}

// TestPresenceMembers Presence 成员按用户去重。
func TestPresenceMembers(t *testing.T) {
	hub := mustNewHub(t, Config{Authorizer: allowAll})
	defer hub.Close()

	if _, err := hub.Subscribe(context.Background(), scopeA, "presence-room"); err != nil {
		t.Fatalf("订阅: %v", err)
	}
	if _, err := hub.Subscribe(context.Background(), scopeA, "presence-room"); err != nil {
		t.Fatalf("同用户再次订阅: %v", err)
	}
	other := Scope{ProjectID: "proj-a", UserID: "user-2"}
	if _, err := hub.Subscribe(context.Background(), other, "presence-room"); err != nil {
		t.Fatalf("他人订阅: %v", err)
	}

	members := hub.Members("proj-a", "presence-room")
	if len(members) != 2 {
		t.Fatalf("成员应按用户去重为 2, got=%+v", members)
	}
	if members[0].UserID != "user-1" || members[1].UserID != "user-2" {
		t.Fatalf("成员顺序应稳定: %+v", members)
	}
	if got := hub.Members("proj-b", "presence-room"); len(got) != 0 {
		t.Fatalf("跨工程不应看到成员, got=%+v", got)
	}
}

// TestBrokerNoEchoAcrossNodes 两个 Hub 经内存桥互通：本机只收 1 次、对端收 1 次。
func TestBrokerNoEchoAcrossNodes(t *testing.T) {
	broker := NewMemoryBroker()
	defer broker.Close()

	hub1 := mustNewHub(t, Config{NodeID: "node-1", Broker: broker})
	hub2 := mustNewHub(t, Config{NodeID: "node-2", Broker: broker})
	defer hub1.Close()
	defer hub2.Close()

	sub1, _ := hub1.Subscribe(context.Background(), scopeA, "feed")
	sub2, _ := hub2.Subscribe(context.Background(), scopeA, "feed")

	if err := hub1.Publish(context.Background(), "proj-a", "feed", "ping", map[string]int{"n": 1}); err != nil {
		t.Fatalf("发布: %v", err)
	}

	recvFrame(t, sub1, time.Second)
	recvFrame(t, sub2, time.Second)
	// 防回环：本机消息经 broker 回来后必须被丢弃，不能出现第 2 条。
	expectNoFrame(t, sub1, 100*time.Millisecond)
	expectNoFrame(t, sub2, 100*time.Millisecond)
}

// TestCloseStopsSubscriptionsClose 关闭 Hub 后订阅全部结束且不再接收。
func TestCloseStopsSubscriptionsClose(t *testing.T) {
	hub := mustNewHub(t, Config{})
	sub, _ := hub.Subscribe(context.Background(), scopeA, "feed")
	if err := hub.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-sub.Done():
	case <-time.After(time.Second):
		t.Fatal("Close 应关闭全部订阅")
	}
	if err := hub.Publish(context.Background(), "proj-a", "feed", "x", 1); !errors.Is(err, ErrClosed) {
		t.Fatalf("关闭后发布应报 ErrClosed, got=%v", err)
	}
	if _, err := hub.Subscribe(context.Background(), scopeA, "feed"); !errors.Is(err, ErrClosed) {
		t.Fatalf("关闭后订阅应报 ErrClosed, got=%v", err)
	}
}

// TestInvalidInputsRejected 非法身份与频道名直接拒绝。
func TestInvalidInputsRejected(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()

	if _, err := hub.Subscribe(context.Background(), Scope{}, "feed"); !errors.Is(err, ErrScopeRequired) {
		t.Fatalf("缺身份应拒绝, got=%v", err)
	}
	for _, bad := range []string{"", "with space", "中文", "a/b"} {
		if _, err := hub.Subscribe(context.Background(), scopeA, bad); !errors.Is(err, ErrChannelInvalid) {
			t.Fatalf("非法频道 %q 应拒绝, got=%v", bad, err)
		}
	}
}

// TestPublishPayloadIsJSON 普通发布把载荷 JSON 编码。
func TestPublishPayloadIsJSON(t *testing.T) {
	hub := mustNewHub(t, Config{})
	defer hub.Close()
	sub, _ := hub.Subscribe(context.Background(), scopeA, "feed")

	if err := hub.Publish(context.Background(), "proj-a", "feed", "order.paid", map[string]string{"id": "o-1"}); err != nil {
		t.Fatalf("发布: %v", err)
	}
	frame := recvFrame(t, sub, time.Second)
	var decoded map[string]string
	if err := json.Unmarshal(frame.Data, &decoded); err != nil {
		t.Fatalf("载荷应是合法 JSON: %v", err)
	}
	if decoded["id"] != "o-1" {
		t.Fatalf("载荷内容不符: %v", decoded)
	}
}

// TestNoGoroutineLeakAfterClose 关闭 Hub 后不残留广播 goroutine。
func TestNoGoroutineLeakAfterClose(t *testing.T) {
	before := runtime.NumGoroutine()
	hub := mustNewHub(t, Config{})
	for i := 0; i < 20; i++ {
		_, _ = hub.Subscribe(context.Background(), scopeA, "feed")
	}
	_ = hub.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= before+2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("关闭后 goroutine 未回落: before=%d now=%d", before, runtime.NumGoroutine())
}
