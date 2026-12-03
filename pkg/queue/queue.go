package queue

import (
	"fmt"
	"strings"
	"sync"
	"time"

	queueprovider "go_wp/pkg/queue/provider"

	"github.com/spf13/viper"
)

type Handler = queueprovider.Handler
type Option = queueprovider.Option
type EnqueuedRecord = queueprovider.EnqueuedRecord
type MemoryQueue = queueprovider.MemoryProvider

type cleanupHook interface {
	Cleanup(func())
}

type Task struct {
	taskType string
	options  []Option
}

func WithQueue(name string) Option {
	return queueprovider.WithQueue(name)
}

func WithMaxRetry(n int) Option {
	return queueprovider.WithMaxRetry(n)
}

func WithTimeout(timeout time.Duration) Option {
	return queueprovider.WithTimeout(timeout)
}

func WithDeadline(deadline time.Time) Option {
	return queueprovider.WithDeadline(deadline)
}

func WithUnique(ttl time.Duration) Option {
	return queueprovider.WithUnique(ttl)
}

func WithTaskID(id string) Option {
	return queueprovider.WithTaskID(id)
}

func WithRetention(retention time.Duration) Option {
	return queueprovider.WithRetention(retention)
}

func NewTask(taskType string, options ...Option) Task {
	return Task{
		taskType: taskType,
		options:  append([]Option(nil), options...),
	}
}

func currentProvider() queueprovider.Provider {
	stateMu.RLock()
	p := defaultProvider
	stateMu.RUnlock()
	return p
}

func Start() error    { return currentProvider().Start() }
func Shutdown() error { return currentProvider().Shutdown() }
func Close() error    { return Shutdown() }
func IsInited() bool  { return currentProvider().IsInited() }

func Ready() error {
	if !IsInited() {
		return fmt.Errorf("任务队列组件未初始化")
	}
	return nil
}

func Enqueue(taskType string, payload any, opts ...Option) error {
	return currentProvider().Enqueue(taskType, payload, opts...)
}

func EnqueueIn(taskType string, delay time.Duration, payload any, opts ...Option) error {
	return currentProvider().EnqueueIn(taskType, delay, payload, opts...)
}

func EnqueueAt(taskType string, at time.Time, payload any, opts ...Option) error {
	return currentProvider().EnqueueAt(taskType, at, payload, opts...)
}

func buildProvider(v *viper.Viper) (queueprovider.Provider, error) {
	if v == nil {
		return nil, fmt.Errorf("queue 配置不能为空")
	}

	providerName := strings.TrimSpace(strings.ToLower(v.GetString("queue.provider")))
	if providerName == "" {
		return nil, fmt.Errorf("queue.provider 不能为空")
	}

	switch providerName {
	case "asynq":
		return queueprovider.NewAsynqProvider(), nil
	case "memory":
		return queueprovider.NewMemoryProvider(), nil
	default:
		return nil, fmt.Errorf("不支持的队列 provider: %s", providerName)
	}
}

var (
	stateMu         sync.RWMutex
	defaultProvider queueprovider.Provider = queueprovider.NewAsynqProvider()
	registrations                          = map[string]Handler{}
)

func Init(v *viper.Viper) error {
	provider, err := buildProvider(v)
	if err != nil {
		return err
	}

	stateMu.Lock()
	for taskType, handler := range registrations {
		provider.Register(taskType, handler)
	}
	defaultProvider = provider
	stateMu.Unlock()

	if err := provider.Init(v); err != nil {
		return err
	}
	if v != nil && v.GetBool("queue.run_worker") {
		if err := provider.Start(); err != nil {
			return err
		}
	}
	return nil
}

func Register(taskType string, handler Handler) {
	stateMu.Lock()
	registrations[taskType] = handler
	p := defaultProvider
	stateMu.Unlock()
	p.Register(taskType, handler)
}

// UseMemory 在测试中把默认队列切换为内存假体（对标 laravel/go queuetest），测试结束自动还原。
func UseMemory(tb cleanupHook) *MemoryQueue {
	mem := queueprovider.NewMemoryProvider()
	stateMu.Lock()
	prev := defaultProvider
	for taskType, handler := range registrations {
		mem.Register(taskType, handler)
	}
	defaultProvider = mem
	stateMu.Unlock()

	if tb != nil {
		tb.Cleanup(func() {
			stateMu.Lock()
			defaultProvider = prev
			stateMu.Unlock()
		})
	}
	return mem
}

func (t Task) Enqueue(payload any, options ...Option) error {
	return Enqueue(t.taskType, payload, append(t.options, options...)...)
}

func (t Task) EnqueueIn(delay time.Duration, payload any, options ...Option) error {
	return EnqueueIn(t.taskType, delay, payload, append(t.options, options...)...)
}

func (t Task) EnqueueAt(at time.Time, payload any, options ...Option) error {
	return EnqueueAt(t.taskType, at, payload, append(t.options, options...)...)
}
