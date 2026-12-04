package realtime

import (
	"context"
	"errors"
	"sync"
)

// Broker 是跨节点广播桥。单机部署把它留空即可，无需 Redis。
type Broker interface {
	// Publish 把信封投给其它节点（实现可以同时回投本节点，由 OriginNodeID 去重）。
	Publish(ctx context.Context, env Envelope) error
	// Subscribe 注册信封处理函数；实现自行管理读取循环与关闭。
	Subscribe(ctx context.Context, fn func(Envelope)) error
	// Close 停止读取循环并释放连接。
	Close() error
}

// ErrBrokerClosed 表示桥已关闭。
var ErrBrokerClosed = errors.New("realtime: broker 已关闭")

// MemoryBroker 是进程内多 Hub 的 Pub/Sub 替身：把信封同步分发给所有订阅者，
// 包括发布者自己——Hub 靠 OriginNodeID 丢弃本机消息，从而在无 Redis 环境下
// 也能验证防回环与跨节点转发语义。
type MemoryBroker struct {
	mu       sync.RWMutex
	handlers map[int]func(Envelope)
	nextID   int
	closed   bool
}

// NewMemoryBroker 构造内存桥。
func NewMemoryBroker() *MemoryBroker {
	return &MemoryBroker{handlers: make(map[int]func(Envelope))}
}

// Publish 实现 Broker：同步分发给当前所有订阅者。
func (b *MemoryBroker) Publish(_ context.Context, env Envelope) error {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return ErrBrokerClosed
	}
	handlers := make([]func(Envelope), 0, len(b.handlers))
	for _, fn := range b.handlers {
		handlers = append(handlers, fn)
	}
	b.mu.RUnlock()

	for _, fn := range handlers {
		fn(env)
	}
	return nil
}

// Subscribe 实现 Broker。
func (b *MemoryBroker) Subscribe(_ context.Context, fn func(Envelope)) error {
	if fn == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return ErrBrokerClosed
	}
	b.nextID++
	b.handlers[b.nextID] = fn
	return nil
}

// Close 实现 Broker：停止后续分发。
func (b *MemoryBroker) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	b.handlers = make(map[int]func(Envelope))
	return nil
}
