package queue

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/database"
	queueprovider "go_wp/pkg/queue/provider"

	"gorm.io/gorm"
)

type Config = queueprovider.Config
type RedisConfig = queueprovider.RedisConfig
type PostgresTuneConfig = queueprovider.PostgresTuneConfig
type Handler = queueprovider.Handler
type Option = queueprovider.Option
type EnqueuedRecord = queueprovider.EnqueuedRecord
type MemoryQueue = queueprovider.MemoryProvider
type JobStats = queueprovider.JobStats
type PostgresProvider = queueprovider.PostgresProvider
type PostgresOption = queueprovider.PostgresOption

// 持久化队列的状态值（sys_jobs.state）。
const (
	JobStateAvailable = queueprovider.JobStateAvailable
	JobStateRunning   = queueprovider.JobStateRunning
	JobStateCompleted = queueprovider.JobStateCompleted
	JobStateRetryable = queueprovider.JobStateRetryable
	JobStateDiscarded = queueprovider.JobStateDiscarded
)

// 事务型入队与运维口的确定错误。
var (
	ErrTaskAlreadyExists    = queueprovider.ErrTaskAlreadyExists
	ErrTxRequired           = queueprovider.ErrTxRequired
	ErrTxEnqueueUnsupported = queueprovider.ErrTxEnqueueUnsupported
	ErrLeaseLost            = queueprovider.ErrLeaseLost
	ErrJobNotFound          = queueprovider.ErrJobNotFound
	ErrStatsUnsupported     = queueprovider.ErrStatsUnsupported
)

// NewPostgresProvider 显式注入数据库句柄构造 PG 队列 provider（组合根与测试共用）。
func NewPostgresProvider(db *gorm.DB, opts ...PostgresOption) *PostgresProvider {
	return queueprovider.NewPostgresProvider(db, opts...)
}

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

// SupportsTxEnqueue 返回当前队列 provider 是否支持与业务事务共提交的持久入队（仅 postgres）。
func SupportsTxEnqueue() bool {
	_, ok := currentProvider().(queueprovider.TxEnqueuer)
	return ok
}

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

// EnqueueTx 与调用方事务一起提交任务：业务回滚则任务不落库。
//
// 只接受持久化 PG 队列。asynq / memory 返回 ErrTxEnqueueUnsupported，
// 这是刻意的：Redis 队列没有事务回滚能力，静默退化成「先写库再入队」会在回滚时留下孤儿任务。
func EnqueueTx(ctx context.Context, tx *gorm.DB, taskType string, payload any, opts ...Option) error {
	if tx == nil {
		active, _, ok := database.ActiveTx(ctx)
		if !ok || active == nil {
			return ErrTxRequired
		}
		tx = active
	}
	enqueuer, ok := currentProvider().(queueprovider.TxEnqueuer)
	if !ok {
		return ErrTxEnqueueUnsupported
	}
	return enqueuer.EnqueueTx(ctx, tx, taskType, payload, opts...)
}

// Stats 读取持久化队列按状态的计数；其他 provider 返回 ErrStatsUnsupported。
func Stats(ctx context.Context) (JobStats, error) {
	reader, ok := currentProvider().(queueprovider.StatsReader)
	if !ok {
		return JobStats{}, ErrStatsUnsupported
	}
	return reader.Stats(ctx)
}

// RetryDiscarded 按任务 ID 把死信放回可领取状态；非持久化 provider 返回 ErrTxEnqueueUnsupported。
func RetryDiscarded(ctx context.Context, id int64) error {
	retrier, ok := currentProvider().(queueprovider.DiscardedRetrier)
	if !ok {
		return ErrTxEnqueueUnsupported
	}
	return retrier.RetryDiscarded(ctx, id)
}

func buildProvider(cfg Config) (queueprovider.Provider, error) {
	providerName := strings.TrimSpace(strings.ToLower(cfg.Provider))
	if providerName == "" {
		return nil, fmt.Errorf("queue.provider 不能为空")
	}

	switch providerName {
	case "asynq":
		return queueprovider.NewAsynqProvider(), nil
	case "memory":
		return queueprovider.NewMemoryProvider(), nil
	case "postgres":
		db, err := database.GetDB()
		if err != nil {
			return nil, fmt.Errorf("队列 provider=postgres 需要已初始化的数据库: %w", err)
		}
		return queueprovider.NewPostgresProvider(db), nil
	default:
		return nil, fmt.Errorf("不支持的队列 provider: %s", providerName)
	}
}

var (
	stateMu             sync.RWMutex
	defaultProvider     queueprovider.Provider = queueprovider.NewAsynqProvider()
	registrations                              = map[string]Handler{}
	deferredWorkerStart bool
)

func Init(cfg Config) error {
	provider, err := buildProvider(cfg)
	if err != nil {
		return err
	}

	stateMu.Lock()
	for taskType, handler := range registrations {
		provider.Register(taskType, handler)
	}
	defaultProvider = provider
	stateMu.Unlock()

	if err := provider.Init(cfg); err != nil {
		return err
	}
	stateMu.Lock()
	deferredWorkerStart = cfg.RunWorker && cfg.DeferWorkerStart
	stateMu.Unlock()
	if cfg.RunWorker && !cfg.DeferWorkerStart {
		if err := provider.Start(); err != nil {
			return err
		}
	}
	return nil
}

// StartConfiguredWorker 在所有模块队列处理器注册就绪后启动由 Init 延迟的工作协程（幂等）。
func StartConfiguredWorker() error {
	stateMu.Lock()
	shouldStart := deferredWorkerStart
	p := defaultProvider
	if shouldStart {
		deferredWorkerStart = false
	}
	stateMu.Unlock()
	if !shouldStart {
		return nil
	}
	return p.Start()
}

func Register(taskType string, handler Handler) {
	stateMu.Lock()
	registrations[taskType] = handler
	p := defaultProvider
	stateMu.Unlock()
	p.Register(taskType, handler)
}

// UseProvider 显式把默认队列切换为指定 provider，返回还原函数。
//
// 供组合根在 Init 之外注入自建 provider（例如用给定连接构造的 PostgresProvider），
// 也供 pkg 层测试把持久入队接上真实库；注册表会重放到新 provider。
func UseProvider(p queueprovider.Provider) func() {
	stateMu.Lock()
	prev := defaultProvider
	for taskType, handler := range registrations {
		p.Register(taskType, handler)
	}
	defaultProvider = p
	stateMu.Unlock()

	return func() {
		stateMu.Lock()
		defaultProvider = prev
		stateMu.Unlock()
	}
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
