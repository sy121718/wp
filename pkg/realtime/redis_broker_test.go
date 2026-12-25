package realtime

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// TestRedisBrokerCrossNodeNoEcho 双 Hub 经真实 Redis Pub/Sub 互通：
// 本机消息只收 1 次（回灌被 OriginNodeID 丢弃），对端收 1 次。
func TestRedisBrokerCrossNodeNoEcho(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("启动 miniredis: %v", err)
	}
	defer mr.Close()

	newClient := func() *redis.Client {
		return redis.NewClient(&redis.Options{Addr: mr.Addr()})
	}
	client1, client2 := newClient(), newClient()

	hub1 := mustNewHub(t, Config{NodeID: "node-1", Broker: NewRedisBroker(client1, "test:realtime")})
	hub2 := mustNewHub(t, Config{NodeID: "node-2", Broker: NewRedisBroker(client2, "test:realtime")})
	defer hub1.Close()
	defer hub2.Close()

	sub1, err := hub1.Subscribe(context.Background(), scopeA, "feed")
	if err != nil {
		t.Fatalf("节点 1 订阅: %v", err)
	}
	sub2, err := hub2.Subscribe(context.Background(), scopeA, "feed")
	if err != nil {
		t.Fatalf("节点 2 订阅: %v", err)
	}

	// Redis 订阅建立是异步的，等连接就绪再发布。
	time.Sleep(100 * time.Millisecond)

	if err := hub1.Publish(context.Background(), "proj-a", "feed", "order.paid", map[string]string{"id": "o-1"}); err != nil {
		t.Fatalf("发布: %v", err)
	}

	if frame := recvFrame(t, sub1, 2*time.Second); frame.Event != "order.paid" {
		t.Fatalf("本机应收到 1 条, got=%s", frame.Event)
	}
	if frame := recvFrame(t, sub2, 2*time.Second); frame.Event != "order.paid" {
		t.Fatalf("对端应收到转发, got=%s", frame.Event)
	}
	expectNoFrame(t, sub1, 200*time.Millisecond)
	expectNoFrame(t, sub2, 200*time.Millisecond)
}

// TestRedisBrokerPublishAfterCloseFails 关闭后再发布返回 ErrBrokerClosed。
func TestRedisBrokerPublishAfterCloseFails(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("启动 miniredis: %v", err)
	}
	defer mr.Close()

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	broker := NewRedisBroker(client, "test:realtime")
	if err := broker.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := broker.Publish(context.Background(), Envelope{}); err == nil {
		t.Fatal("关闭后发布应失败")
	}
}
