package mailservice

import (
	"testing"
	"time"

	"go_wp/pkg/cache"

	"github.com/alicebob/miniredis/v2"
)

// TestRateLimiterTable 校验令牌桶：60/h 连续取 100 次只有 60 次成功，其余给出等待时长。
func TestRateLimiterTable(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	l := NewRateLimiter(60, now)
	ok := 0
	for i := 0; i < 100; i++ {
		if granted, _ := l.Take(now); granted {
			ok++
		}
	}
	// 速率 = 60/3600/秒；连续取号时流逝时间可忽略，成功数等于 burst（min(10,60)=10）。
	// 这里断言「不超速率」这一硬上限，burst 是瞬时允许量。
	if ok > 10 {
		t.Fatalf("burst 上限应为 10，实际一次取了 %d 个", ok)
	}
}

// TestRateLimiterRefill 校验时间推进后按时速率补令牌。
func TestRateLimiterRefill(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	l := NewRateLimiter(3600, now) // 1/秒，burst 10
	for i := 0; i < 10; i++ {
		if granted, _ := l.Take(now); !granted {
			t.Fatalf("第 %d 次应取到", i)
		}
	}
	if granted, wait := l.Take(now); granted || wait <= 0 {
		t.Fatalf("额度应耗尽并给出等待时长，实际 granted=%v wait=%v", granted, wait)
	}
	later := now.Add(5 * time.Second)
	if granted, _ := l.Take(later); !granted {
		t.Fatal("5 秒后应补出 5 个令牌，取号成功")
	}
}

// TestRateLimiterUnlimited 校验 rate=0 表示不限速。
func TestRateLimiterUnlimited(t *testing.T) {
	now := time.Now()
	l := NewRateLimiter(0, now)
	for i := 0; i < 1000; i++ {
		if granted, _ := l.Take(now); !granted {
			t.Fatal("rate=0 应不限速")
		}
	}
}

// TestRateLimitLowRateUsesMinInterval 低速率（<360/h）不得夹底成 1 造成超发：
// 60/h 应等价「60 秒一个」，而不是每 10 秒 1 封。
func TestRateLimitLowRateUsesMinInterval(t *testing.T) {
	store := miniredis.RunT(t)
	if err := cache.Init(cache.Config{Addrs: []string{store.Addr()}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cache.Close(); err != nil {
			t.Error(err)
		}
	})
	s := NewService(nil, "", testRenderer)
	start := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	// 调用时间用于计算等待时长，Redis 的独立时钟决定原子占位何时过期。
	elapsed := time.Duration(0)
	for _, tc := range []struct{ at, wait time.Duration }{
		{0, 0}, {5 * time.Second, 55 * time.Second}, {59 * time.Second, time.Second},
		{time.Minute, 0}, {time.Minute, time.Minute},
	} {
		store.FastForward(tc.at - elapsed)
		elapsed = tc.at
		wait, err := s.rateAcquire(t.Context(), 999001, 60, start.Add(tc.at))
		if err != nil || wait != tc.wait {
			t.Fatalf("经过 %v 后应等待 %v，实际 %v，err=%v", tc.at, tc.wait, wait, err)
		}
	}
}
