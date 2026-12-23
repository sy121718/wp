package seomodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// ReportRun 是一次 SEO 报告运行。
type ReportRun struct {
	ID         int64      `gorm:"column:id;primaryKey"`
	ProjectID  string     `gorm:"column:project_id"`
	ReportID   string     `gorm:"column:report_id"`
	Status     string     `gorm:"column:status"`
	Params     RawJSON    `gorm:"column:params;type:jsonb"`
	RangeStart *time.Time `gorm:"column:range_start"`
	RangeEnd   *time.Time `gorm:"column:range_end"`
	Result     RawJSON    `gorm:"column:result;type:jsonb"`
	Evidence   RawJSON    `gorm:"column:evidence;type:jsonb"`
	Findings   RawJSON    `gorm:"column:findings;type:jsonb"`
	Caveats    RawJSON    `gorm:"column:caveats;type:jsonb"`
	Provenance RawJSON    `gorm:"column:provenance;type:jsonb"`
	Warning    string     `gorm:"column:warning"`
	Error      string     `gorm:"column:error"`
	StartedAt  time.Time  `gorm:"column:started_at;autoCreateTime"`
	FinishedAt *time.Time `gorm:"column:finished_at"`
	CreateTime time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (ReportRun) TableName() string { return "seo_report_runs" }

// CreateReportRun 在工程作用域内创建报告批次。
func (m *Model) CreateReportRun(ctx context.Context, projectID string, run *ReportRun) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		run.ProjectID = projectID
		if len(run.Params) == 0 {
			run.Params = RawJSON(`{}`)
		}
		if len(run.Evidence) == 0 {
			run.Evidence = RawJSON(`{}`)
		}
		if len(run.Findings) == 0 {
			run.Findings = RawJSON(`[]`)
		}
		if len(run.Caveats) == 0 {
			run.Caveats = RawJSON(`[]`)
		}
		if len(run.Provenance) == 0 {
			run.Provenance = RawJSON(`{}`)
		}
		return tx.Create(run).Error
	})
}

// SetReportRunStatus 仅在批次仍为 queued/running 时更新状态，避免覆盖已取消/已结束终态。
func (m *Model) SetReportRunStatus(ctx context.Context, projectID string, runID int64, status, errText string) (bool, error) {
	var affected int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&ReportRun{}).
			Where("project_id = ? AND id = ? AND status IN ?", projectID, runID, []string{"queued", "running"}).
			Updates(map[string]any{"status": status, "error": errText, "update_time": time.Now()})
		affected = res.RowsAffected
		return res.Error
	})
	return affected > 0, err
}

// FinishReportRun 写入报告结果与终态；仅更新 queued/running 批次，不覆盖已取消终态。
func (m *Model) FinishReportRun(ctx context.Context, projectID string, run *ReportRun) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if len(run.Evidence) == 0 {
			run.Evidence = RawJSON(`{}`)
		}
		if len(run.Findings) == 0 {
			run.Findings = RawJSON(`[]`)
		}
		if len(run.Caveats) == 0 {
			run.Caveats = RawJSON(`[]`)
		}
		if len(run.Provenance) == 0 {
			run.Provenance = RawJSON(`{}`)
		}
		return tx.Model(&ReportRun{}).
			Where("project_id = ? AND id = ? AND status IN ?", projectID, run.ID, []string{"queued", "running"}).
			Updates(map[string]any{
				"status": run.Status, "range_start": run.RangeStart, "range_end": run.RangeEnd,
				"result": run.Result, "evidence": run.Evidence, "findings": run.Findings,
				"caveats": run.Caveats, "provenance": run.Provenance,
				"warning": run.Warning, "error": run.Error, "finished_at": run.FinishedAt,
				"update_time": time.Now(),
			}).Error
	})
}

// ReportRunByID 读取本工程的报告批次。
func (m *Model) ReportRunByID(ctx context.Context, projectID string, runID int64) (*ReportRun, error) {
	var row ReportRun
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, runID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListReportRuns 读取最近报告批次。
func (m *Model) ListReportRuns(ctx context.Context, projectID string, limit int) ([]ReportRun, error) {
	var rows []ReportRun
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("started_at DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// CancelReportRun 取消排队或运行中的报告。
func (m *Model) CancelReportRun(ctx context.Context, projectID string, runID int64) (bool, error) {
	var affected int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		result := tx.Model(&ReportRun{}).
			Where("project_id = ? AND id = ? AND status IN ?", projectID, runID, []string{"queued", "running"}).
			Updates(map[string]any{
				"status": "cancelled", "finished_at": time.Now(), "update_time": time.Now(),
			})
		affected = result.RowsAffected
		return result.Error
	})
	return affected > 0, err
}

// FailStaleReportRuns 回收进程重启后遗留的运行中批次。
func (m *Model) FailStaleReportRuns(ctx context.Context, projectID string, before time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&ReportRun{}).
			Where("project_id = ? AND status IN ? AND started_at < ?", projectID,
				[]string{"queued", "running"}, before).
			Updates(map[string]any{
				"status": "failed", "error": "interrupted", "finished_at": time.Now(), "update_time": time.Now(),
			}).Error
	})
}
