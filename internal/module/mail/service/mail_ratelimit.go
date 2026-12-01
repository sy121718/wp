package mailservice

import (
	"time"
)

// RateLimiter 是按账号的令牌桶限速器（纯函数式状态，便于表驱动测试）。
// 多实例部署时把状态存 Redis，见 mail_ratelimit_store.go 的 RateStore。
type RateLimiter struct {
	RatePerSecond float64
	Burst         int
	Tokens        float64
	LastRefill    time.Time
}

// NewRateLimiter 按每小时限额建桶：速率 = rate/3600，burst = min(10, rate)；rate=0 表示不限。
func NewRateLimiter(ratePerHour int, now time.Time) *RateLimiter {
	if ratePerHour <= 0 {
		return &RateLimiter{LastRefill: now}
	}
	burst := ratePerHour
	if burst > 10 {
		burst = 10
	}
	return &RateLimiter{
		RatePerSecond: float64(ratePerHour) / 3600.0,
		Burst:         burst,
		Tokens:        float64(burst),
		LastRefill:    now,
	}
}

// Unlimited 判断该桶是否不限速。
func (l *RateLimiter) Unlimited() bool {
	return l == nil || l.RatePerSecond <= 0 && l.Burst <= 0
}

// Take 尝试取一个令牌；取到返回 true 并扣减，取不到返回 false 与还需等待的时长。
func (l *RateLimiter) Take(now time.Time) (bool, time.Duration) {
	if l.Unlimited() {
		return true, 0
	}
	l.refill(now)
	if l.Tokens >= 1 {
		l.Tokens -= 1
		return true, 0
	}
	need := 1 - l.Tokens
	wait := time.Duration(need / l.RatePerSecond * float64(time.Second))
	if wait < time.Second {
		wait = time.Second
	}
	return false, wait
}

func (l *RateLimiter) refill(now time.Time) {
	if l.RatePerSecond <= 0 || now.Before(l.LastRefill) {
		l.LastRefill = now
		return
	}
	elapsed := now.Sub(l.LastRefill).Seconds()
	l.Tokens += elapsed * l.RatePerSecond
	if l.Tokens > float64(l.Burst) {
		l.Tokens = float64(l.Burst)
	}
	l.LastRefill = now
}
