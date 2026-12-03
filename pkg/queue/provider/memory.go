package queueprovider

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"slices"
	"sync"
	"time"

	"github.com/spf13/viper"
)

// EnqueuedRecord 记录一次内存入队事实（对标 laravel/go queuetest）。
type EnqueuedRecord struct {
	TaskType string
	Payload  []byte
	Delay    time.Duration
	RunAt    time.Time
}

// MemoryProvider 是无需外部 Redis/Asynq 的内存队列实现，供单测与集成测试直接断言与消费。
type MemoryProvider struct {
	mu       sync.RWMutex
	inited   bool
	records  []EnqueuedRecord
	handlers map[string]Handler
}

// NewMemoryProvider 创建内存队列实例。
func NewMemoryProvider() *MemoryProvider {
	return &MemoryProvider{
		inited:   true,
		handlers: make(map[string]Handler),
	}
}

func (m *MemoryProvider) Init(_ *viper.Viper) error {
	m.mu.Lock()
	m.inited = true
	m.mu.Unlock()
	return nil
}

func (m *MemoryProvider) IsInited() bool {
	m.mu.RLock()
	ok := m.inited
	m.mu.RUnlock()
	return ok
}

func (m *MemoryProvider) Start() error    { return nil }
func (m *MemoryProvider) Shutdown() error { return nil }

func (m *MemoryProvider) Register(taskType string, handler Handler) {
	m.mu.Lock()
	if m.handlers == nil {
		m.handlers = make(map[string]Handler)
	}
	m.handlers[taskType] = handler
	m.mu.Unlock()
}

func (m *MemoryProvider) Enqueue(taskType string, payload any, opts ...Option) error {
	return m.record(taskType, payload, 0, time.Time{}, opts...)
}

func (m *MemoryProvider) EnqueueIn(taskType string, delay time.Duration, payload any, opts ...Option) error {
	return m.record(taskType, payload, delay, time.Time{}, opts...)
}

func (m *MemoryProvider) EnqueueAt(taskType string, at time.Time, payload any, opts ...Option) error {
	return m.record(taskType, payload, 0, at, opts...)
}

func (m *MemoryProvider) record(taskType string, payload any, delay time.Duration, runAt time.Time, opts ...Option) error {
	var bag providerOptionBag
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&bag); err != nil {
			return err
		}
	}
	var raw []byte
	switch v := payload.(type) {
	case nil:
	case []byte:
		raw = slices.Clone(v)
	default:
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("序列化任务载荷失败: %w", err)
		}
		raw = encoded
	}
	m.mu.Lock()
	m.records = append(m.records, EnqueuedRecord{
		TaskType: taskType,
		Payload:  raw,
		Delay:    delay,
		RunAt:    runAt,
	})
	m.mu.Unlock()
	return nil
}

// Records 返回当前已入队的全部记录快照。
func (m *MemoryProvider) Records() []EnqueuedRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]EnqueuedRecord, len(m.records))
	for i, r := range m.records {
		r.Payload = slices.Clone(r.Payload)
		out[i] = r
	}
	return out
}

// Count 返回指定任务类型的累计入队次数（传空串统计全部）。
func (m *MemoryProvider) Count(taskType string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if taskType == "" {
		return len(m.records)
	}
	n := 0
	for _, r := range m.records {
		if r.TaskType == taskType {
			n++
		}
	}
	return n
}

// Reset 清空已记录的入队任务（保留已注册的 Handler）。
func (m *MemoryProvider) Reset() {
	m.mu.Lock()
	m.records = nil
	m.mu.Unlock()
}

// Drain 取出当前全部待处理记录并同步调用已注册 Handler（执行期间新入队的任务留待下一轮 Drain）。
func (m *MemoryProvider) Drain(ctx context.Context) error {
	m.mu.Lock()
	batch := m.records
	m.records = nil
	handlers := make(map[string]Handler, len(m.handlers))
	for k, h := range m.handlers {
		handlers[k] = h
	}
	m.mu.Unlock()

	for _, rec := range batch {
		h, ok := handlers[rec.TaskType]
		if !ok || h == nil {
			return fmt.Errorf("未注册的任务处理器: %s", rec.TaskType)
		}
		if err := h(ctx, rec.Payload); err != nil {
			return err
		}
	}
	return nil
}
