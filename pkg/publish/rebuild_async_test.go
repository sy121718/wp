package publish

import (
	"context"
	"testing"
	"time"
)

func TestUniqueIDsDropsEmptyAndDuplicates(t *testing.T) {
	got := uniqueIDs([]string{"a", "", "b", "a"})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("批内去重应保留首次出现顺序并丢掉空 id，实际 %#v", got)
	}
	if uniqueIDs(nil) != nil {
		t.Fatal("空输入应返回 nil，不启动重建")
	}
}

type rebuildSpy struct {
	got  []string
	done chan struct{}
	err  error
}

func (s *rebuildSpy) RebuildStale(_ context.Context, ids []string) error {
	s.got = append(s.got, ids...)
	close(s.done)
	return s.err
}

func TestRebuildAsyncRebuildsUniqueBatch(t *testing.T) {
	spy := &rebuildSpy{done: make(chan struct{})}
	RebuildAsync("test", spy, []string{"page-1", "page-1", "page-2"})
	select {
	case <-spy.done:
	case <-time.After(2 * time.Second):
		t.Fatal("异步重建没有执行")
	}
	if len(spy.got) != 2 {
		t.Fatalf("同一批重复 id 只应重建一次，实际 %#v", spy.got)
	}
}

func TestRebuildAsyncIgnoresEmptyInput(t *testing.T) {
	spy := &rebuildSpy{done: make(chan struct{})}
	RebuildAsync("test", spy, nil)
	RebuildAsync("test", nil, []string{"page-1"})
	select {
	case <-spy.done:
		t.Fatal("没有待重建内容时不应启动重建")
	case <-time.After(100 * time.Millisecond):
	}
}
