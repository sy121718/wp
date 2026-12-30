package main

import (
	"context"
	"math"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"time"
)

const (
	idleHeapBatch    = 64
	idleHeapWindow   = 30 * time.Second
	idleHeapCooldown = 5 * time.Minute
)

// completed 和 next 受在途计数的同一把锁保护。达到批量阈值才开始观察，
// 整轮流量共用一个计时器，停流后即退出。
type idleHeapRelease struct {
	ctx       context.Context
	completed uint64
	next      time.Time
	sample    func() idleHeapSample
	release   func()
}

type idleHeapSample struct {
	allocated, potential uint64
	defaultGC            bool
}

func sampleIdleHeap() idleHeapSample {
	s := []metrics.Sample{
		{Name: "/gc/heap/allocs:bytes"}, {Name: "/memory/classes/heap/free:bytes"},
		{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"},
		{Name: "/gc/gogc:percent"}, {Name: "/gc/gomemlimit:bytes"},
	}
	metrics.Read(s)
	// 最近一次标记之后新增的对象可能仍然存活，此处只估算潜力。
	objects, live := s[2].Value.Uint64(), s[3].Value.Uint64()
	return idleHeapSample{
		allocated: s[0].Value.Uint64(),
		potential: s[1].Value.Uint64() + objects - min(objects, live),
		defaultGC: s[4].Value.Uint64() == 100 && s[5].Value.Uint64() == math.MaxInt64,
	}
}

func (t *inflightTracker) enableIdleHeapRelease(ctx context.Context) {
	_, gc := os.LookupEnv("GOGC")
	_, limit := os.LookupEnv("GOMEMLIMIT")
	if gc || limit || !sampleIdleHeap().defaultGC {
		return
	}
	t.mu.Lock()
	t.idle = &idleHeapRelease{ctx: ctx, sample: sampleIdleHeap, release: debug.FreeOSMemory}
	t.mu.Unlock()
}

func (t *inflightTracker) awaitIdleHeap(h *idleHeapRelease) {
	previous := h.sample()
	completed := uint64(idleHeapBatch)
	timer := time.NewTimer(idleHeapWindow)
	defer timer.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-timer.C:
		}
		current := h.sample()
		t.mu.Lock()
		if t.active.Load() != 0 || h.completed != completed {
			completed, previous = h.completed, current
			t.mu.Unlock()
			timer.Reset(idleHeapWindow)
			continue
		}
		// 整个窗口没有请求也只检查一次。后台仍在大量分配时不打断它。
		h.completed = 0
		now := time.Now()
		release := current.defaultGC && !now.Before(h.next) &&
			current.allocated-previous.allocated < 8<<20 && current.potential >= 24<<20
		if release {
			h.next = now.Add(idleHeapCooldown)
		}
		t.mu.Unlock()
		if release && h.ctx.Err() == nil {
			h.release()
		}
		return
	}
}
