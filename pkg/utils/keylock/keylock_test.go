package keylock

import (
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestGroupWaitersShareEntryAndLastReleaseDeletesIt(t *testing.T) {
	var g Group[int]
	unlock := g.Lock(7)
	const waiters = 16
	var wg sync.WaitGroup
	count := 0
	for range waiters {
		wg.Go(func() {
			defer g.Lock(7)()
			count++
		})
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		g.mu.Lock()
		refs := g.entries[7].refs
		g.mu.Unlock()
		if refs == waiters+1 {
			break
		}
		if time.Now().After(deadline) {
			unlock()
			wg.Wait()
			t.Fatalf("等待者未登记，引用数 %d", refs)
		}
		runtime.Gosched()
	}
	// 不同键可同时持有，多批不同 ID 不应留下锁。
	for i := 100; i < 10100; i++ {
		g.Lock(i)()
	}
	unlock()
	wg.Wait()
	if count != waiters || len(g.entries) != 0 {
		t.Fatalf("执行次数 %d，残留锁 %d", count, len(g.entries))
	}
}

func TestGroupConcurrentHandoff(t *testing.T) {
	var g Group[string]
	var wg sync.WaitGroup
	var count int
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				unlock := g.Lock("shared")
				count++
				unlock()
			}
		})
	}
	wg.Wait()
	if count != 8000 || len(g.entries) != 0 {
		t.Fatalf("交接丢失，执行次数 %d，残留锁 %d", count, len(g.entries))
	}
}
