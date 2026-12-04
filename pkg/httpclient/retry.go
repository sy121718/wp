package httpclient

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// RetryPolicy 是幂等重试策略。
type RetryPolicy struct {
	// MaxAttempts 含首次请求，<=0 用默认 3。
	MaxAttempts int
	// BaseDelay 是指数退避基数，<=0 用默认 200ms。
	BaseDelay time.Duration
	// MaxDelay 是单次退避上限，<=0 用默认 5s。
	MaxDelay time.Duration
	// RetryOnStatus 是可重试状态码，空用 {429,500,502,503,504}。
	RetryOnStatus []int
}

// DefaultRetryPolicy 返回默认策略：最多 3 次，200ms 起步，封顶 5s。
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		MaxAttempts:   3,
		BaseDelay:     200 * time.Millisecond,
		MaxDelay:      5 * time.Second,
		RetryOnStatus: []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout},
	}
}

type retryableKey struct{}

// WithRetryable 显式声明本次请求可重试（非幂等方法确实幂等时使用）。
func WithRetryable(ctx context.Context) context.Context {
	return context.WithValue(ctx, retryableKey{}, true)
}

func retryableFrom(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(retryableKey{}).(bool)
	return v
}

// plan 判断这一轮是否重试，并给出等待时长。
func (p RetryPolicy) plan(attempt int, req *http.Request, resp *http.Response, err error, now func() time.Time) (time.Duration, bool) {
	policy := p.normalized()
	if attempt+1 >= policy.MaxAttempts {
		return 0, false
	}
	if req == nil || !(isIdempotent(req.Method) || retryableFrom(req.Context())) {
		return 0, false
	}
	if now == nil {
		now = time.Now
	}

	if err != nil {
		return policy.backoff(attempt), true
	}
	if resp == nil {
		return 0, false
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		if wait, ok := parseRetryAfter(resp.Header.Get("Retry-After"), now()); ok {
			return clamp(wait, policy.MaxDelay), true
		}
		return policy.backoff(attempt), true
	}
	for _, code := range policy.RetryOnStatus {
		if resp.StatusCode == code {
			return policy.backoff(attempt), true
		}
	}
	return 0, false
}

func (p RetryPolicy) normalized() RetryPolicy {
	def := DefaultRetryPolicy()
	if p.MaxAttempts <= 0 {
		p.MaxAttempts = def.MaxAttempts
	}
	if p.BaseDelay <= 0 {
		p.BaseDelay = def.BaseDelay
	}
	if p.MaxDelay <= 0 {
		p.MaxDelay = def.MaxDelay
	}
	if len(p.RetryOnStatus) == 0 {
		p.RetryOnStatus = def.RetryOnStatus
	}
	return p
}

func (p RetryPolicy) backoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	// 指数退避：base * 2^attempt，指数过大时直接取上限，避免溢出。
	if attempt > 20 {
		return p.MaxDelay
	}
	delay := p.BaseDelay << attempt
	if delay <= 0 || delay > p.MaxDelay {
		delay = p.MaxDelay
	}
	return delay
}

func isIdempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

func clamp(v, max time.Duration) time.Duration {
	if v < 0 {
		return 0
	}
	if max > 0 && v > max {
		return max
	}
	return v
}

// BreakerConfig 配置按主机熔断。
type BreakerConfig struct {
	// Threshold 是连续失败阈值，<=0 用默认 5。
	Threshold int
	// Cooldown 是熔断持续时长，<=0 用默认 30s。
	Cooldown time.Duration
	// Clock 注入时钟，供确定性单测。
	Clock func() time.Time
}

// Breaker 是「每主机」轻量熔断器：连续失败到阈值即开路，冷却后半开放行一次探测。
//
// 用 clock.Now（经 Clock 注入）驱动，不依赖 time.Sleep，可在单测里确定性验证。
type Breaker struct {
	threshold int
	cooldown  time.Duration
	now       func() time.Time

	mu     sync.Mutex
	states map[string]*breakerState
}

type breakerState struct {
	failures  int
	openUntil time.Time
	halfOpen  bool
	probe     bool
}

// NewBreaker 构造熔断器。
func NewBreaker(cfg BreakerConfig) *Breaker {
	threshold := cfg.Threshold
	if threshold <= 0 {
		threshold = 5
	}
	cooldown := cfg.Cooldown
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	now := cfg.Clock
	if now == nil {
		now = time.Now
	}
	return &Breaker{
		threshold: threshold,
		cooldown:  cooldown,
		now:       now,
		states:    make(map[string]*breakerState),
	}
}

// Allow 判断当前是否放行该主机的请求。
func (b *Breaker) Allow(host string) error {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	st, ok := b.states[host]
	if !ok || st.openUntil.IsZero() {
		return nil
	}
	now := b.now()
	if now.Before(st.openUntil) {
		return ErrBreakerOpen
	}
	// 冷却结束：半开，只放一个探测请求。
	if !st.halfOpen {
		st.halfOpen = true
		st.probe = false
	}
	if st.probe {
		return ErrBreakerOpen
	}
	st.probe = true
	return nil
}

// Record 记录一次请求结果（err 为 nil 表示成功）。
func (b *Breaker) Record(host string, err error) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	st, ok := b.states[host]
	if !ok {
		st = &breakerState{}
		b.states[host] = st
	}
	if err == nil {
		st.failures = 0
		st.openUntil = time.Time{}
		st.halfOpen = false
		st.probe = false
		return
	}

	st.failures++
	if st.halfOpen || st.failures >= b.threshold {
		st.openUntil = b.now().Add(b.cooldown)
		st.halfOpen = false
		st.probe = false
	}
}

// State 返回主机状态：closed / open / half-open，供诊断与测试。
func (b *Breaker) State(host string) string {
	if b == nil {
		return "closed"
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st, ok := b.states[host]
	if !ok {
		return "closed"
	}
	if st.openUntil.IsZero() {
		return "closed"
	}
	if b.now().Before(st.openUntil) {
		return "open"
	}
	return "half-open"
}
