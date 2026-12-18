package im

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSplitText(t *testing.T) {
	if got := SplitText("", 10); got != nil {
		t.Fatalf("空串应返回 nil，实际 %v", got)
	}
	text := "第一行内容\n第二行内容\n第三行特别长需要切开"
	parts := SplitText(text, 10)
	if len(parts) < 3 {
		t.Fatalf("期望至少拆成 3 段，实际 %d: %v", len(parts), parts)
	}
	joined := strings.Join(parts, "")
	if !strings.Contains(joined, "第一行内容") || !strings.Contains(joined, "第三行特别长需要切开") {
		t.Fatalf("拆分后内容丢失: %v", parts)
	}
}

func TestDedupCache(t *testing.T) {
	c := NewDedupCache(50*time.Millisecond, 2)
	if c.SeenOrAdd("m1") {
		t.Fatal("首次 m1 不应判定重复")
	}
	if !c.SeenOrAdd("m1") {
		t.Fatal("TTL 内 m1 应判定重复")
	}
	time.Sleep(60 * time.Millisecond)
	if c.SeenOrAdd("m1") {
		t.Fatal("过期后 m1 不应判定重复")
	}
}

func TestAggregatorBatchesAndStopsCleanly(t *testing.T) {
	var mu sync.Mutex
	var batches [][]InboundEvent
	done := make(chan struct{}, 1)

	agg := NewAggregator(30*time.Millisecond, func(_ context.Context, _ string, events []InboundEvent) {
		mu.Lock()
		batches = append(batches, events)
		mu.Unlock()
		select {
		case done <- struct{}{}:
		default:
		}
	})
	defer agg.Stop()

	agg.Push("s1", InboundEvent{Text: "你好"})
	agg.Push("s1", InboundEvent{Text: "在吗"})

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("等待聚合回调超时")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(batches) != 1 || len(batches[0]) != 2 {
		t.Fatalf("期望合并为 1 批 2 条，实际 %+v", batches)
	}
}
