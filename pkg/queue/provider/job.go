package queueprovider

import (
	"errors"
)

// 持久化任务的状态机（sys_jobs.state）：
//
//	available --claim--> running --success--> completed
//	                        |--failure & attempt < max_attempts--> retryable --claim--> running
//	                        |--failure & attempt >= max_attempts--> discarded
//	                        |--lease expired--> retryable / discarded（按 attempt 判定）
//
// 状态值写进数据库并参与部分唯一索引谓词，改名必须同步 sys_jobs.sql。
const (
	JobStateAvailable = "available"
	JobStateRunning   = "running"
	JobStateCompleted = "completed"
	JobStateRetryable = "retryable"
	JobStateDiscarded = "discarded"
)

var (
	// ErrTxRequired 表示事务型入队既没显式给 tx，ctx 里也没有活跃事务。
	// 绝不静默退化成非事务写入：退化的后果是业务回滚后任务照跑。
	ErrTxRequired = errors.New("queue: 事务型入队需要显式事务或 ctx 中的活跃事务")

	// ErrTxEnqueueUnsupported 表示当前 provider 不支持事务型入队（如 asynq / memory）。
	ErrTxEnqueueUnsupported = errors.New("queue: 当前 provider 不支持事务型入队")

	// ErrLeaseLost 表示写回时租约已失效（行被回收并被新 worker 接手）。
	// 调用方必须放弃写回，不得覆盖新租约持有的状态。
	ErrLeaseLost = errors.New("queue: 租约已失效，写回被拒绝")

	// ErrJobNotFound 表示目标任务不存在，或当前状态不允许该运维操作。
	ErrJobNotFound = errors.New("queue: 任务不存在或状态不允许该操作")

	// ErrStatsUnsupported 表示当前 provider 没有可读的持久化队列统计。
	ErrStatsUnsupported = errors.New("queue: 当前 provider 不支持队列统计")
)

// JobStats 是队列按状态的只读计数。
type JobStats struct {
	Available int64
	Running   int64
	Completed int64
	Retryable int64
	Discarded int64
}

// Total 返回全部状态的行数之和。
func (s JobStats) Total() int64 {
	return s.Available + s.Running + s.Completed + s.Retryable + s.Discarded
}
