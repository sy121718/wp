package main

import (
	"context"
	"math"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestIdleHeapRespectsGCSettings(t *testing.T) {
	for _, key := range []string{"GOGC", "GOMEMLIMIT"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	defer debug.SetGCPercent(debug.SetGCPercent(100))
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	check := func(t *testing.T, enabled bool) {
		t.Helper()
		tracker := newInflightTracker()
		tracker.enableIdleHeapRelease(t.Context())
		if (tracker.idle != nil) != enabled {
			t.Fatalf("停流回收预期启用=%v", enabled)
		}
	}
	check(t, true)
	for key, value := range map[string]string{"GOGC": "100", "GOMEMLIMIT": "off"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			check(t, false)
		})
	}
	debug.SetGCPercent(65)
	check(t, false)
	debug.SetGCPercent(100)
	debug.SetMemoryLimit(1 << 30)
	check(t, false)
}

func TestIdleHeapAfterTraffic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tracker := newInflightTracker()
		var samples, releases atomic.Int64
		tracker.idle = &idleHeapRelease{
			ctx: t.Context(),
			sample: func() idleHeapSample {
				samples.Add(1)
				return idleHeapSample{defaultGC: true, potential: 24 << 20}
			},
			release: func() {
				// 回收期间不能持有在途计数锁。
				tracker.mu.Lock()
				tracker.mu.Unlock()
				releases.Add(1)
			},
		}
		load := func(n int) {
			var wg sync.WaitGroup
			for range n {
				wg.Go(func() {
					tracker.begin()
					tracker.end()
				})
			}
			wg.Wait()
			synctest.Wait()
		}
		advance := func(d time.Duration) {
			time.Sleep(d)
			synctest.Wait()
		}
		load(idleHeapBatch - 1)
		advance(time.Hour)
		if samples.Load() != 0 {
			t.Fatal("零散请求不应启动计时")
		}
		load(1)
		advance(idleHeapWindow / 2)
		load(3 * idleHeapBatch)
		advance(idleHeapWindow / 2)
		if releases.Load() != 0 || samples.Load() != 2 {
			t.Fatalf("流量持续时应只采一次基准和一次窗口，采样=%d，回收=%d", samples.Load(), releases.Load())
		}
		tracker.begin()
		advance(idleHeapWindow)
		tracker.end()
		advance(idleHeapWindow)
		if releases.Load() != 0 {
			t.Fatal("在途或刚结束的请求不能触发回收")
		}
		advance(idleHeapWindow)
		if releases.Load() != 1 {
			t.Fatalf("停流后应仅归还一次，实际 %d", releases.Load())
		}
		load(idleHeapBatch)
		advance(idleHeapWindow)
		if releases.Load() != 1 {
			t.Fatal("冷却期间重复归还")
		}
		before := samples.Load()
		advance(idleHeapCooldown)
		if samples.Load() != before {
			t.Fatal("停流结束后仍在轮询")
		}
		load(idleHeapBatch)
		advance(idleHeapWindow)
		if releases.Load() != 2 {
			t.Fatal("冷却后新一轮流量未触发归还")
		}
	})
}

func TestIdleHeapSkipsRelease(t *testing.T) {
	for _, tc := range []struct {
		name    string
		current idleHeapSample
		cancel  bool
	}{
		{"堆余量不足", idleHeapSample{defaultGC: true, potential: (24 << 20) - 1}, false},
		{"后台繁忙", idleHeapSample{defaultGC: true, potential: 44 << 20, allocated: 8 << 20}, false},
		{"运行时参数改变", idleHeapSample{potential: 44 << 20}, false},
		{"服务退出", idleHeapSample{defaultGC: true, potential: 44 << 20}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tracker := newInflightTracker()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var samples atomic.Int64
				tracker.idle = &idleHeapRelease{
					ctx: ctx,
					sample: func() idleHeapSample {
						samples.Add(1)
						if samples.Load() == 1 {
							return idleHeapSample{defaultGC: true}
						}
						return tc.current
					},
					release: func() { t.Error("不应触发回收") },
				}
				for range idleHeapBatch {
					tracker.begin()
					tracker.end()
				}
				synctest.Wait()
				want := int64(2)
				if tc.cancel {
					cancel()
					synctest.Wait()
					want = 1
				}
				time.Sleep(2 * idleHeapWindow)
				synctest.Wait()
				if samples.Load() != want {
					t.Fatalf("采样次数 %d，预期 %d", samples.Load(), want)
				}
			})
		})
	}
}
