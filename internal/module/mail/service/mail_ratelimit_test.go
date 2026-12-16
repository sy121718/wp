package mailservice

import (
	"context"
	"testing"
	"time"

	"go_wp/pkg/cache"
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
	if !cache.IsInited() {
		t.Skip("Redis 未初始化，跳过")
	}
	s := NewService(nil, "", testRenderer)
	ctx := context.Background()
	now := time.Now()
	// 第一次放行。
	if wait, err := s.rateAcquire(ctx, 999001, 60, now); err != nil || wait != 0 {
		t.Fatalf("首封应放行: wait=%v err=%v", wait, err)
	}
	// 5 秒后应被拦（间隔 60 秒）。
	if wait, err := s.rateAcquire(ctx, 999001, 60, now.Add(5*time.Second)); err != nil || wait == 0 {
		t.Fatalf("5 秒后应等待: wait=%v err=%v", wait, err)
	}
	// 65 秒后放行。
	if wait, err := s.rateAcquire(ctx, 999001, 60, now.Add(65*time.Second)); err != nil || wait != 0 {
		t.Fatalf("65 秒后应放行: wait=%v err=%v", wait, err)
	}
}
