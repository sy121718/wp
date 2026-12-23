package queueprovider

import (
	"context"
	"net"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func TestParseConfigUsesCustomQueueWeights(t *testing.T) {
	parsed := normalizeAsynqConfig(Config{
		Concurrency: 5,
		Queues: map[string]int{
			"critical": 10,
			"default":  2,
			"low":      1,
		},
	})

	if parsed.Concurrency != 5 {
		t.Fatalf("Concurrency 不正确: got=%d want=%d", parsed.Concurrency, 5)
	}

	want := map[string]int{
		"critical": 10,
		"default":  2,
		"low":      1,
	}
	if !reflect.DeepEqual(parsed.Queues, want) {
		t.Fatalf("队列权重不正确: got=%v want=%v", parsed.Queues, want)
	}
}

func TestAsynqShutdownDoesNotDeadlockWithInFlightDispatchAndEnqueue(t *testing.T) {
	mr := miniredis.RunT(t)
	host, portStr, err := net.SplitHostPort(mr.Addr())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	p := NewAsynqProvider().(*asynqProvider)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	enqueued := make(chan error, 1)

	p.Register("slow_task", func(context.Context, []byte) error {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		// 在途任务执行期间调用 Enqueue（需要 RLock），若 Shutdown 持写锁等待 server.Shutdown() 将直接死锁。
		enqueued <- p.Enqueue("follow_up", map[string]string{"ok": "1"})
		return nil
	})
	p.Register("follow_up", func(context.Context, []byte) error { return nil })

	if err := p.Init(Config{
		Concurrency: 2,
		Queues:      map[string]int{"default": 1},
		Redis:       RedisConfig{Host: host, Port: port},
	}); err != nil {
		t.Fatalf("Init 失败: %v", err)
	}
	if err := p.Start(); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	if err := p.Enqueue("slow_task", map[string]string{"step": "1"}); err != nil {
		t.Fatalf("Enqueue 失败: %v", err)
	}

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("任务未在超时内启动")
	}

	shutDone := make(chan error, 1)
	go func() {
		shutDone <- p.Shutdown()
	}()

	// 留出时间让 Shutdown 进入 s.Shutdown() 阻塞等待阶段。
	time.Sleep(80 * time.Millisecond)
	close(release)

	select {
	case err := <-enqueued:
		if err != nil {
			t.Fatalf("停机等待期间在途任务调用 Enqueue 不应死锁或失败: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("疑似死锁：在途任务无法完成 Enqueue")
	}

	select {
	case err := <-shutDone:
		if err != nil {
			t.Fatalf("Shutdown 失败: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("疑似死锁：Shutdown 未能在超时内返回")
	}
}
