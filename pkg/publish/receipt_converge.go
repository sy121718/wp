package publish

import (
	"context"
	"time"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// ReceiptConvergeLog 描述一次发布回执收敛的日志字段与文案。
type ReceiptConvergeLog struct {
	SourceType string
	Claimed    int
	Converged  int
	Completed  int
	RolledBack int
	Failed     int
	Batches    int
	Cost       time.Duration

	WarnMsg  string
	InfoMsg  string
	DebugMsg string
}

// LogReceiptConverge 按约定结构记录一次发布回执收敛结果。
func LogReceiptConverge(l ReceiptConvergeLog) {
	entry := logger.Scene("publication")
	if l.SourceType != "" {
		entry = entry.With("sourceType", l.SourceType)
	}
	entry = entry.
		With("claimed", l.Claimed).
		With("converged", l.Converged).
		With("completed", l.Completed).
		With("rolledBack", l.RolledBack).
		With("failed", l.Failed).
		With("batches", l.Batches).
		With("costMs", l.Cost.Milliseconds())
	switch {
	case l.Failed > 0:
		entry.Warn(l.WarnMsg)
	case l.Claimed > 0:
		entry.Info(l.InfoMsg)
	default:
		entry.Debug(l.DebugMsg)
	}
}

// ReceiptSummaryItem 是待收敛回执的最小投影。
type ReceiptSummaryItem struct {
	SourceType string
	Action     string
	CreatedAt  string
}

// PendingReceiptStatus 统计待收敛回执数量及最近一次收敛时间。
func PendingReceiptStatus(ctx context.Context, countFn func(context.Context) (int64, error), lastUnix int64) (pending int64, lastConvergeAt time.Time, err error) {
	if countFn == nil {
		return 0, time.Time{}, nil
	}
	pending, err = countFn(ctx)
	if err != nil {
		return 0, time.Time{}, err
	}
	if lastUnix > 0 {
		lastConvergeAt = time.Unix(lastUnix, 0).UTC()
	}
	return pending, lastConvergeAt, nil
}

// PendingReceiptBacklog 返回待收敛回执条数、最老年龄与最近收敛时间。
func PendingReceiptBacklog(ctx context.Context,
	countFn func(context.Context) (int64, error),
	listFn func(context.Context) ([]ReceiptSummaryItem, error),
	sourceType string,
	matchAction func(string) bool,
	lastUnix int64,
	warnMsg string,
) (pending int64, oldestAge time.Duration, lastConvergeAt time.Time, err error) {
	pending, lastConvergeAt, err = PendingReceiptStatus(ctx, countFn, lastUnix)
	if err != nil || pending <= 0 {
		return pending, 0, lastConvergeAt, err
	}
	return pending, OldestPendingReceiptAge(ctx, listFn, sourceType, matchAction, warnMsg), lastConvergeAt, nil
}

// OldestPendingReceiptAge 计算指定来源与动作类型的最老未结案回执年龄。
func OldestPendingReceiptAge(ctx context.Context,
	listFn func(context.Context) ([]ReceiptSummaryItem, error),
	sourceType string,
	matchAction func(string) bool,
	warnMsg string,
) time.Duration {
	if listFn == nil {
		return 0
	}
	items, err := listFn(ctx)
	if err != nil {
		logger.Scene("publication").With("err", err).Warn(warnMsg)
		return 0
	}
	for _, item := range items {
		if item.SourceType != sourceType || (matchAction != nil && !matchAction(item.Action)) {
			continue
		}
		ts, perr := time.Parse(time.RFC3339, item.CreatedAt)
		if perr != nil || ts.IsZero() {
			return 0
		}
		if age := time.Since(ts); age > 0 {
			return age
		}
		return 0
	}
	return 0
}

// StartReceiptConvergenceScheduler 启动周期性回执收敛调度器，首轮先触发启动期恢复。
func StartReceiptConvergenceScheduler(ctx context.Context,
	interval, defaultInterval, startupTimeout, convergeTimeout time.Duration,
	wake <-chan struct{},
	recoverFn func(context.Context),
	convergeFn func(context.Context),
) func() {
	if interval <= 0 {
		interval = defaultInterval
	}
	firstRound := true
	return lifecycle.PeriodicTask{
		Round: func(roundCtx context.Context) {
			if firstRound {
				firstRound = false
				if recoverFn != nil {
					startupCtx, cancelStartup := context.WithTimeout(roundCtx, startupTimeout)
					recoverFn(startupCtx)
					cancelStartup()
				}
			}
			if convergeFn != nil {
				convergeCtx, cancelConverge := context.WithTimeout(roundCtx, convergeTimeout)
				convergeFn(convergeCtx)
				cancelConverge()
			}
		},
		Interval: interval,
		Wake:     wake,
	}.Start(ctx)
}
