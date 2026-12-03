package provider

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
)

// MemorySender 是并发安全的内存邮件捕获发送器（对标 laravel/go mailtest）。
type MemorySender struct {
	mu   sync.RWMutex
	seq  atomic.Uint64
	sent []Message
}

// NewMemorySender 创建内存邮件发送器。
func NewMemorySender() *MemorySender {
	return &MemorySender{}
}

func (m *MemorySender) Name() string { return "memory" }

func (m *MemorySender) Send(_ context.Context, msg *Message) (*Result, error) {
	if msg == nil {
		return nil, &Error{Kind: KindPermanent, Provider: "memory", Message: "邮件内容不能为空"}
	}
	rcpts := msg.Recipients()
	if len(rcpts) == 0 {
		return nil, &Error{Kind: KindPermanent, Provider: "memory", Message: "收件人不能为空"}
	}
	cloned := cloneMessage(*msg)
	m.mu.Lock()
	m.sent = append(m.sent, cloned)
	m.mu.Unlock()

	id := fmt.Sprintf("mem-%d", m.seq.Add(1))
	return &Result{
		Provider:  "memory",
		MessageID: id,
		Accepted:  rcpts,
	}, nil
}

// Sent 返回所有已捕获邮件的深拷贝快照。
func (m *MemorySender) Sent() []Message {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Message, len(m.sent))
	for i, msg := range m.sent {
		out[i] = cloneMessage(msg)
	}
	return out
}

// Last 返回最近发出的一封邮件。
func (m *MemorySender) Last() (Message, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.sent) == 0 {
		return Message{}, false
	}
	return cloneMessage(m.sent[len(m.sent)-1]), true
}

// Count 返回累计发送封数。
func (m *MemorySender) Count() int {
	m.mu.RLock()
	n := len(m.sent)
	m.mu.RUnlock()
	return n
}

// Reset 清空已记录邮件。
func (m *MemorySender) Reset() {
	m.mu.Lock()
	m.sent = nil
	m.mu.Unlock()
}

func cloneMessage(in Message) Message {
	out := in
	out.To = slices.Clone(in.To)
	out.Cc = slices.Clone(in.Cc)
	out.Bcc = slices.Clone(in.Bcc)
	if in.ReplyTo != nil {
		cp := *in.ReplyTo
		out.ReplyTo = &cp
	}
	if in.Headers != nil {
		out.Headers = maps.Clone(in.Headers)
	}
	if len(in.Attachments) > 0 {
		out.Attachments = make([]Attachment, len(in.Attachments))
		for i, att := range in.Attachments {
			att.Data = slices.Clone(att.Data)
			out.Attachments[i] = att
		}
	}
	return out
}
