package queueprovider

import (
	"context"
	"time"

	"github.com/hibiken/asynq"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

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
	Init(v *viper.Viper) error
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
