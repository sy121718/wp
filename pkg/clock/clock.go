// Package clock 提供基于 context.Context 的可控时钟原语（对标 laravel/go date.Now）。
//
// 生产代码未注入时钟时零配置直接返回 time.Now()；测试可通过 WithFixed 或 NewFake
// 冻结、拨快当前时刻，测试过期/定时业务无需 time.Sleep。
package clock

import (
	"context"
	"sync"
	"time"
)

type clockKey struct{}

// Source 抽象当前时刻的提供者。
type Source interface {
	Now() time.Time
}

type fixedSource struct{ at time.Time }

func (f fixedSource) Now() time.Time { return f.at }

// Fake 是并发安全的可推进测试时钟。
type Fake struct {
	mu  sync.RWMutex
	now time.Time
}

// NewFake 创建一个起始于 start 的可控测试时钟。
func NewFake(start time.Time) *Fake {
	return &Fake{now: start}
}

// Now 返回当前假时钟时刻。
func (f *Fake) Now() time.Time {
	f.mu.RLock()
	t := f.now
	f.mu.RUnlock()
	return t
}

// Set 将假时钟设为指定时刻。
func (f *Fake) Set(at time.Time) {
	f.mu.Lock()
	f.now = at
	f.mu.Unlock()
}

// Advance 将假时钟向前拨动 d，并返回拨动后的时刻。
func (f *Fake) Advance(d time.Duration) time.Time {
	f.mu.Lock()
	f.now = f.now.Add(d)
	t := f.now
	f.mu.Unlock()
	return t
}

// With 把当前假时钟注入 parent 上下文。
func (f *Fake) With(parent context.Context) context.Context {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithValue(parent, clockKey{}, f)
}

// WithSource 把自定义时钟源注入 parent 上下文。
func WithSource(parent context.Context, src Source) context.Context {
	if parent == nil {
		parent = context.Background()
	}
	if src == nil {
		return parent
	}
	return context.WithValue(parent, clockKey{}, src)
}

// WithFixed 返回固定在 at 时刻的派生上下文。
func WithFixed(parent context.Context, at time.Time) context.Context {
	return WithSource(parent, fixedSource{at: at})
}

// Now 读取 ctx 携带的时钟；未注入时回退到系统 time.Now()。
func Now(ctx context.Context) time.Time {
	if ctx != nil {
		if src, ok := ctx.Value(clockKey{}).(Source); ok && src != nil {
			return src.Now()
		}
	}
	return time.Now()
}

// Since 等价于 Now(ctx).Sub(t)。
func Since(ctx context.Context, t time.Time) time.Duration {
	return Now(ctx).Sub(t)
}

// Until 等价于 t.Sub(Now(ctx))。
func Until(ctx context.Context, t time.Time) time.Duration {
	return t.Sub(Now(ctx))
}

// IsPast 判断 t 是否早于当前时钟时刻。
func IsPast(ctx context.Context, t time.Time) bool {
	return Now(ctx).After(t)
}
