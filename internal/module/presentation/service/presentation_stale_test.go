package presentationservice

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeBuildQueue struct {
	mu       sync.Mutex
	enqueued []string
	seen     map[string]bool
}

func newFakeBuildQueue() *fakeBuildQueue {
	return &fakeBuildQueue{seen: map[string]bool{}}
}

func (f *fakeBuildQueue) EnqueuePresentationBuild(_ context.Context, presentationID, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.seen[presentationID] {
		return nil
	}
	f.seen[presentationID] = true
	f.enqueued = append(f.enqueued, presentationID)
	return nil
}

func (f *fakeBuildQueue) EnqueuePresentationBuilds(_ context.Context, items [][2]string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	added := 0
	for _, it := range items {
		if f.seen[it[0]] {
			continue
		}
		f.seen[it[0]] = true
		f.enqueued = append(f.enqueued, it[0])
		added++
	}
	return added, nil
}

func (f *fakeBuildQueue) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.enqueued...)
}

func TestEnqueueInstancesSendsAllIDs(t *testing.T) {
	s := &Service{}
	q := newFakeBuildQueue()
	s.Link(PresentationLinkDeps{BuildQueue: q})

	ids := []string{"inst-1", "inst-2", "inst-3"}
	if err := s.enqueueInstances(context.Background(), "project", ids); err != nil {
		t.Fatalf("RebuildStale 入队路径报错: %v", err)
	}
	got := q.snapshot()
	if len(got) != len(ids) {
		t.Fatalf("入队条数 = %d, 期望 %d（%v）", len(got), len(ids), got)
	}
	for i, id := range ids {
		if got[i] != id {
			t.Fatalf("入队顺序[%d] = %s, 期望 %s", i, got[i], id)
		}
	}
}

func TestEnqueueInstancesConcurrentEnqueueStaysUnique(t *testing.T) {
	s := &Service{}
	q := newFakeBuildQueue()
	s.Link(PresentationLinkDeps{BuildQueue: q})

	ids := []string{"inst-a", "inst-b", "inst-c"}
	const workers = 8
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.enqueueInstances(context.Background(), "project", ids); err != nil {
				t.Errorf("并发 RebuildStale 报错: %v", err)
			}
		}()
	}
	wg.Wait()

	got := q.snapshot()
	if len(got) != len(ids) {
		t.Fatalf("并发触发后任务条数 = %d, 期望去重后的 %d（%v）", len(got), len(ids), got)
	}
}

func TestRebuildStaleFailsWithoutRequiredDependencies(t *testing.T) {
	s := &Service{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.RebuildStale(ctx, []string{"id"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("未返回取消信号 %v", err)
	}
	if err := s.RebuildStale(t.Context(), make([]string, maxAutoRebuildInstances+1)); err == nil {
		t.Fatal("无队列且超限不能报告成功")
	}
	if err := s.RebuildStale(t.Context(), []string{"id"}); err == nil {
		t.Fatal("同步重建失败不能报告成功")
	}
	s.Link(PresentationLinkDeps{BuildQueue: newFakeBuildQueue()})
	if err := s.RebuildStale(t.Context(), []string{"id"}); err == nil {
		t.Fatal("缺少工程归属不能入队")
	}
}

func TestRebuildStaleEmptyIDsIsNoop(t *testing.T) {
	s := &Service{}
	q := newFakeBuildQueue()
	s.Link(PresentationLinkDeps{BuildQueue: q})
	if err := s.RebuildStale(context.Background(), nil); err != nil {
		t.Fatalf("空列表报错: %v", err)
	}
	if n := len(q.snapshot()); n != 0 {
		t.Fatalf("空列表不该入队, 实际 %d 条", n)
	}
}

func TestLinkNilReceiverSafe(t *testing.T) {
	var s *Service
	s.Link(PresentationLinkDeps{BuildQueue: newFakeBuildQueue()})
}

func TestConvergeInstanceBatchThrottlesRepeatedRequeue(t *testing.T) {
	s := &Service{}
	base := time.Unix(1_700_000_000, 0)
	const instID = "inst-loop-1"

	if !s.allowConvergeRequeue(instID, base) {
		t.Fatal("首次触发批次收敛入队应允许")
	}
	if s.allowConvergeRequeue(instID, base.Add(time.Minute)) {
		t.Fatal("冷却窗口内重复触发应被节流拒绝")
	}
	if !s.allowConvergeRequeue(instID, base.Add(convergeRequeueCooldown)) {
		t.Fatal("超过冷却窗口后应允许再次触发")
	}
	s.convergeRequeueAt.Delete(instID)
	if !s.allowConvergeRequeue(instID, base.Add(convergeRequeueCooldown+time.Second)) {
		t.Fatal("清除冷却记录后应恢复允许")
	}
}
