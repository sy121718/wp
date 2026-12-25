package l10nservice

import (
	"context"
	"errors"
	"sort"
	"time"

	"gorm.io/gorm"

	l10nmodel "go_wp/internal/module/l10n/model"
	"go_wp/pkg/logger"
	"go_wp/pkg/realtime"
	"go_wp/pkg/rls"
	"go_wp/pkg/task"
)

// AIProgressChannel 是 AI 预译进度的固定频道名。
//
// 频道名里不放工程号：工程命名空间由 realtime.Scope.ProjectID 补（物理键
// p:<projectID>:<channel>），跨工程同名频道互不可见。
const AIProgressChannel = "l10n.ai"

// AIProgressEvent 是进度帧的事件名，与模板的 data-sse-event 对齐。
const AIProgressEvent = "progress"

// AIProgressErrorTopN 是失败原因榜单长度。
const AIProgressErrorTopN = 5

// AIProgressError 是一个失败原因（error_key）的作业条数。
type AIProgressError struct {
	ErrorKey string `json:"errorKey"`
	Count    int    `json:"count"`
}

// AIProgressRow 是进度片段里的一行：状态 + 条数。
type AIProgressRow struct {
	Status string
	Count  int
}

// AIProgress 是一次进度快照：只读聚合事实，不含任何界面成品句。
//
// Percent 是「终态作业 / 全部作业」的百分比口径，由 service 算好交给前端，
// 模板与前端只读结果、不再做除法。
type AIProgress struct {
	Total    int               `json:"total"`
	Statuses map[string]int    `json:"statuses"`
	Rows     []AIProgressRow   `json:"rows"`
	Finished int               `json:"finished"`
	Percent  int               `json:"percent"`
	Failed   []AIProgressError `json:"failed"`
	Oldest   *time.Time        `json:"oldestStartedAt,omitempty"`
}

// JobBucket 是进度分组行：表访问归 model，聚合口径归 service。
type JobBucket = l10nmodel.JobProgressBucket

// ProgressBroadcaster 是进度广播端口，*realtime.Hub 满足它（组合根注入）。
type ProgressBroadcaster interface {
	Publish(ctx context.Context, projectID, channel, event string, data any) error
}

// Progress 读一次工程内的预译进度快照。
func (s *Service) Progress(ctx context.Context, projectID string) (AIProgress, error) {
	if s == nil || s.db == nil || projectID == "" {
		return AIProgress{}, nil
	}
	return rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (AIProgress, error) {
		return s.progressTx(ctx, tx)
	})
}

// progressTx 在调用方事务内取分组计数并折算成快照。
//
// 分组语句本身归 model（service 不持有 DB 句柄）；这里只把行折算成口径。
func (s *Service) progressTx(ctx context.Context, tx *gorm.DB) (AIProgress, error) {
	rows, err := s.jobs.ProgressBucketsTx(ctx, tx)
	if err != nil {
		return AIProgress{}, err
	}
	return AggregateJobBuckets(rows), nil
}

// AggregateJobBuckets 把分组行折算成进度快照。
//
// 纯函数：不读库、不取词，方便直接对着分组结果断言口径。
func AggregateJobBuckets(rows []JobBucket) AIProgress {
	out := AIProgress{Statuses: make(map[string]int, len(rows)), Failed: []AIProgressError{}}
	byKey := make(map[string]int)
	for _, row := range rows {
		out.Statuses[row.Status] += row.Count
		out.Total += row.Count
		if row.Status == l10nmodel.JobFailed && row.ErrorKey != "" {
			byKey[row.ErrorKey] += row.Count
		}
		// 最早开始时刻只认仍在执行的作业：pending 没有 started_at，
		// 终态作业的开始时刻对「卡了多久」没有意义。
		if row.Status == l10nmodel.JobRunning && row.Oldest != nil {
			if out.Oldest == nil || row.Oldest.Before(*out.Oldest) {
				started := *row.Oldest
				out.Oldest = &started
			}
		}
	}
	for key, count := range byKey {
		out.Failed = append(out.Failed, AIProgressError{ErrorKey: key, Count: count})
	}
	sort.Slice(out.Failed, func(i, j int) bool {
		if out.Failed[i].Count != out.Failed[j].Count {
			return out.Failed[i].Count > out.Failed[j].Count
		}
		return out.Failed[i].ErrorKey < out.Failed[j].ErrorKey
	})
	if len(out.Failed) > AIProgressErrorTopN {
		out.Failed = out.Failed[:AIProgressErrorTopN]
	}
	out.Finished = out.Statuses[l10nmodel.JobDone] + out.Statuses[l10nmodel.JobFailed] +
		out.Statuses[l10nmodel.JobSkipped] + out.Statuses[l10nmodel.JobCanceled]
	if out.Total > 0 {
		out.Percent = out.Finished * 100 / out.Total
	}
	// 状态行按固定顺序给出（排队 → 执行 → 终态），模板只渲染、不排序。
	for _, status := range []string{l10nmodel.JobPending, l10nmodel.JobRunning, l10nmodel.JobDone,
		l10nmodel.JobFailed, l10nmodel.JobSkipped, l10nmodel.JobCanceled} {
		if count := out.Statuses[status]; count > 0 {
			out.Rows = append(out.Rows, AIProgressRow{Status: status, Count: count})
		}
	}
	return out
}

// PublishProgressAfterCommit 在事务提交后广播进度快照。
//
// 事中推送会把回滚掉的中间态播给客户端，所以一律登记 task.AfterCommit；
// ctx 不在事务作用域内（领取作业这类已提交的写点）时立即广播。
// tx 为 nil 表示调用点已经在事务之外。
func PublishProgressAfterCommit(ctx context.Context, tx *gorm.DB, out ProgressBroadcaster, projectID string, snapshot AIProgress) {
	if out == nil || projectID == "" {
		return
	}
	publish := func() {
		// 请求可能已经返回，广播不该跟着请求取消而丢。
		if err := out.Publish(context.WithoutCancel(ctx), projectID, AIProgressChannel, AIProgressEvent, snapshot); err != nil && !errors.Is(err, realtime.ErrClosed) {
			logger.Scene("l10n").With("project_id", projectID).With("err", err).Warn("广播 AI 预译进度失败")
		}
	}
	if !task.AfterCommit(txCtxOf(tx, ctx), publish) {
		publish()
	}
}

// publishProgress 读一次快照并立即广播；调用点必须已经在事务之外（提交之后）。
func (s *Service) publishProgress(ctx context.Context, projectID string) {
	if s == nil || s.progress == nil || projectID == "" {
		return
	}
	snapshot, err := s.Progress(ctx, projectID)
	if err != nil {
		return
	}
	PublishProgressAfterCommit(ctx, nil, s.progress, projectID, snapshot)
}
