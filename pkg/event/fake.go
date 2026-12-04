package event

import (
	"context"
	"sync"
)

// FakeBus 是测试桩：在真实事件总线之上记录每一次派发，便于断言「业务确实发了什么事件」。
//
// 它不改动三档语义（订阅者照常执行），只额外留痕；供各模块测试替代真实 Bus。
type FakeBus struct {
	*Bus

	mu     sync.Mutex
	events []any
}

// NewFake 构造一个带记录能力的总线。
func NewFake(opts ...Option) *FakeBus {
	return &FakeBus{Bus: New(opts...)}
}

// Dispatch 先记录事件再走真实派发；派发失败时同样留痕（便于定位失败事件）。
func (f *FakeBus) Dispatch[E any](ctx context.Context, event E) error {
	f.mu.Lock()
	f.events = append(f.events, event)
	f.mu.Unlock()
	return f.Bus.Dispatch(ctx, event)
}

// Events 返回按派发顺序记录的事件副本。
func (f *FakeBus) Events() []any {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]any, len(f.events))
	copy(out, f.events)
	return out
}

// Count 返回已记录的事件数。
func (f *FakeBus) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.events)
}

// Last 返回最后一条事件。
func (f *FakeBus) Last() (any, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.events) == 0 {
		return nil, false
	}
	return f.events[len(f.events)-1], true
}

// Reset 清空记录，不影响已注册的订阅者。
func (f *FakeBus) Reset() {
	f.mu.Lock()
	f.events = nil
	f.mu.Unlock()
}
