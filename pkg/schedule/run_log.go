package schedule

import (
	"context"
	"fmt"
	"time"

	"go_wp/pkg/logger"
)

// 运行记录状态（sys_schedule_runs.status）。
const (
	RunStatusRunning = "running"
	RunStatusSuccess = "success"
	RunStatusFailed  = "failed"
	RunStatusSkipped = "skipped"
)

// DefaultRetentionDays 是运行记录默认保留天数。
const DefaultRetentionDays = 30

const finishRunTimeout = 5 * time.Second

// RunRecord 是一次调度执行的持久事实。
type RunRecord struct {
	ID          int64
	TaskName    string
	ScheduledAt time.Time
	StartedAt   time.Time
	FinishedAt  *time.Time
	DurationMS  int64
	Status      string
	Error       string
}

func (s *Scheduler) insertRun(ctx context.Context, taskName string, scheduled, started time.Time, status string) int64 {
	if s.db == nil {
		return 0
	}
	var id int64
	err := s.db.WithContext(ctx).Raw(
		`INSERT INTO public.sys_schedule_runs (task_name, scheduled_at, started_at, status, create_time)
		 VALUES (?, ?, ?, ?, ?) RETURNING id`,
		taskName, scheduled, started, status, started,
	).Scan(&id).Error
	if err != nil {
		// 运行记录是观测，不是调度前提：写不进去也要继续跑，只留日志。
		logger.Scene("schedule").
			WithFields(map[string]any{"task": taskName}).
			Error(err, "写入调度运行记录失败")
		return 0
	}
	return id
}

func (s *Scheduler) finishRun(ctx context.Context, id int64, started, finished time.Time, runErr error) {
	if s.db == nil || id == 0 {
		return
	}
	status := RunStatusSuccess
	message := ""
	if runErr != nil {
		status = RunStatusFailed
		message = truncateRunError(runErr)
	}
	duration := finished.Sub(started)
	if duration < 0 {
		duration = 0
	}
	// 回填运行记录脱离原 ctx 取消信号，避免停机超时取消后状态永久卡在 running。
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishRunTimeout)
	defer cancel()
	err := s.db.WithContext(finishCtx).Exec(
		`UPDATE public.sys_schedule_runs
		 SET finished_at = ?, duration_ms = ?, status = ?, error = ?
		 WHERE id = ?`,
		finished, duration.Milliseconds(), status, message, id,
	).Error
	if err != nil {
		logger.Scene("schedule").
			WithFields(map[string]any{"run_id": id}).
			Error(err, "回填调度运行记录失败")
	}
}

func truncateRunError(err error) string {
	if err == nil {
		return ""
	}
	const limit = 2000
	msg := err.Error()
	if len(msg) <= limit {
		return msg
	}
	return msg[:limit]
}

// PruneRuns 清理早于 keepDays 天的运行记录；keepDays <= 0 时用默认 30 天。
func (s *Scheduler) PruneRuns(ctx context.Context, keepDays int) (int64, error) {
	if s.db == nil {
		return 0, errNoDatabase
	}
	if keepDays <= 0 {
		keepDays = DefaultRetentionDays
	}
	cutoff := s.clock.Now().AddDate(0, 0, -keepDays)
	res := s.db.WithContext(ctx).Exec(
		`DELETE FROM public.sys_schedule_runs WHERE started_at < ?`, cutoff,
	)
	if res.Error != nil {
		return 0, fmt.Errorf("schedule: 清理运行记录失败: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// Runs 返回某个任务最近的运行记录（按 started_at 倒序）；taskName 为空时返回全部。
func (s *Scheduler) Runs(ctx context.Context, taskName string, limit int) ([]RunRecord, error) {
	if s.db == nil {
		return nil, errNoDatabase
	}
	if limit <= 0 || limit > 1000 {
		limit = 50
	}
	query := `SELECT id, task_name, scheduled_at, started_at, finished_at, duration_ms, status, error
	          FROM public.sys_schedule_runs`
	args := make([]any, 0, 2)
	if taskName != "" {
		query += ` WHERE task_name = ?`
		args = append(args, taskName)
	}
	query += ` ORDER BY started_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	var out []RunRecord
	if err := s.db.WithContext(ctx).Raw(query, args...).Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("schedule: 读取运行记录失败: %w", err)
	}
	return out, nil
}

// RunCount 返回任务当前的运行记录条数（诊断与测试断言共用）。
func (s *Scheduler) RunCount(ctx context.Context, taskName string) (int64, error) {
	if s.db == nil {
		return 0, errNoDatabase
	}
	var n int64
	query := `SELECT count(*) FROM public.sys_schedule_runs`
	args := []any{}
	if taskName != "" {
		query += ` WHERE task_name = ?`
		args = append(args, taskName)
	}
	if err := s.db.WithContext(ctx).Raw(query, args...).Scan(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}
