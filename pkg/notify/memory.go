package notify

import (
	"context"
	"sync"
)

// MemoryChannel 是内存通道假体：记录收到的每条通知，可注入失败用于测试重试路径。
//
// 它不代表真实通道的传输语义，只用来在测试与本地演示里替换 mail/webhook/inbox。
type MemoryChannel struct {
	name string

	mu       sync.Mutex
	received []Notification
	failErr  error
}

// NewMemoryChannel 构造名为 "memory" 的内存通道（多通道测试用 NewNamedMemoryChannel）。
func NewMemoryChannel() *MemoryChannel { return NewNamedMemoryChannel("memory") }

// NewNamedMemoryChannel 构造指定名字的内存通道，便于扮演 mail / webhook 等角色。
func NewNamedMemoryChannel(name string) *MemoryChannel {
	if name == "" {
		name = "memory"
	}
	return &MemoryChannel{name: name}
}

// Name 实现 Channel。
func (c *MemoryChannel) Name() string { return c.name }

// Send 记录通知；设定了失败时返回该错误且不记录（模拟「没送到」）。
func (c *MemoryChannel) Send(_ context.Context, n Notification) error {
	if c == nil {
		return ErrChannelUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failErr != nil {
		return c.failErr
	}
	c.received = append(c.received, n)
	return nil
}

// Fail 设定（err 非 nil）或清除（err 为 nil）该通道的投递失败。
func (c *MemoryChannel) Fail(err error) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.failErr = err
	c.mu.Unlock()
}

// Received 返回已收到的通知副本。
func (c *MemoryChannel) Received() []Notification {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Notification, len(c.received))
	copy(out, c.received)
	return out
}

// Count 返回已收到的通知条数。
func (c *MemoryChannel) Count() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.received)
}

// Last 返回最后一条通知。
func (c *MemoryChannel) Last() (Notification, bool) {
	if c == nil {
		return Notification{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.received) == 0 {
		return Notification{}, false
	}
	return c.received[len(c.received)-1], true
}

// Reset 清空记录与失败状态。
func (c *MemoryChannel) Reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.received = nil
	c.failErr = nil
	c.mu.Unlock()
}

// MemoryInbox 是 InboxStore 的内存实现，按 Notification.ID 幂等去重。
type MemoryInbox struct {
	mu   sync.Mutex
	seen map[string]Notification
}

// NewMemoryInbox 构造内存站内信箱。
func NewMemoryInbox() *MemoryInbox {
	return &MemoryInbox{seen: map[string]Notification{}}
}

// Save 实现 InboxStore：同一通知号只落一条。
func (m *MemoryInbox) Save(_ context.Context, n Notification) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.seen[n.ID]; ok {
		return nil
	}
	m.seen[n.ID] = n
	return nil
}

// Count 返回已落库的通知数。
func (m *MemoryInbox) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.seen)
}
