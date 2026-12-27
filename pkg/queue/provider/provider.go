package queueprovider

import (
	"context"
	"errors"
	"time"

	"github.com/hibiken/asynq"
	"gorm.io/gorm"
)

// RedisConfig 声明 asynq 队列使用的 Redis 连接参数。
type RedisConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

// PostgresTuneConfig 声明 postgres 队列调优项。
type PostgresTuneConfig struct {
	Concurrency  int `yaml:"concurrency"`
	LeaseSeconds int `yaml:"lease_seconds"`
	PollMillis   int `yaml:"poll_millis"`
}

// Config 声明任务队列组件的强类型配置。
type Config struct {
	Enabled          bool               `yaml:"enabled"`
	Provider         string             `yaml:"provider"`
	RunWorker        bool               `yaml:"run_worker"`
	DeferWorkerStart bool               `yaml:"-"`
	Concurrency      int                `yaml:"concurrency"`
	Queues           map[string]int     `yaml:"queues"`
	Redis            RedisConfig        `yaml:"redis"`
	Postgres         PostgresTuneConfig `yaml:"postgres"`
}

// ErrTaskAlreadyExists 表示提供方明确确认同一任务ID已有记录；不代表该任务已经执行。
var ErrTaskAlreadyExists = errors.New("queue: task ID already exists")

type Handler func(context.Context, []byte) error

type Option func(*providerOptionBag) error

// providerOptionBag 同时承载两套消费方：asynq 只认 asynqOptions，
// postgres provider 读下面的通用字段。with* 构造函数两处都填，
// 保证同一份 Option 在不同 provider 下语义一致。
type providerOptionBag struct {
	asynqOptions []asynq.Option

	Queue       string
	MaxRetry    int
	MaxRetrySet bool
	Timeout     time.Duration
	Deadline    time.Time
	Unique      time.Duration
	TaskID      string
	Retention   time.Duration
}

type Provider interface {
	Init(cfg Config) error
	IsInited() bool
	Start() error
	Shutdown() error
	Enqueue(taskType string, payload any, opts ...Option) error
	EnqueueIn(taskType string, delay time.Duration, payload any, opts ...Option) error
	EnqueueAt(taskType string, at time.Time, payload any, opts ...Option) error
	Register(taskType string, handler Handler)
}

// TxEnqueuer 由支持「与业务写同事务入队」的 provider 实现。
//
// 入队必须落在调用方给出的 tx 上：业务事务回滚时任务不得留在队列里 ——
// 这是本队列与 Redis 队列的根本差别，也是调用方唯一的正确用法。
type TxEnqueuer interface {
	EnqueueTx(ctx context.Context, tx *gorm.DB, taskType string, payload any, opts ...Option) error
}

// StatsReader 是首期只读运维口：按状态给队列计数，不提供大盘写入。
type StatsReader interface {
	Stats(ctx context.Context) (JobStats, error)
}

// DiscardedRetrier 按任务 ID 把死信重新放回可领取状态。
type DiscardedRetrier interface {
	RetryDiscarded(ctx context.Context, id int64) error
}
