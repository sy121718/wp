package seomodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// ResearchTask 是一次 DataForSEO 只读研究拉取。
type ResearchTask struct {
	ID             int64      `gorm:"column:id;primaryKey"`
	ProjectID      string     `gorm:"column:project_id"`
	Provider       string     `gorm:"column:provider"`
	Action         string     `gorm:"column:action"`
	Params         RawJSON    `gorm:"column:params;type:jsonb"`
	ProviderTaskID string     `gorm:"column:provider_task_id"`
	Status         string     `gorm:"column:status"`
	Result         RawJSON    `gorm:"column:result;type:jsonb"`
	Cost           *float64   `gorm:"column:cost"`
	Currency       string     `gorm:"column:currency"`
	Error          string     `gorm:"column:error"`
	DurationMS     int        `gorm:"column:duration_ms"`
	StartedAt      time.Time  `gorm:"column:started_at;autoCreateTime"`
	FinishedAt     *time.Time `gorm:"column:finished_at"`
	CreateTime     time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime     time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (ResearchTask) TableName() string { return "seo_research_tasks" }

// CreateResearchTask 在工程作用域内创建拉取批次。
func (m *Model) CreateResearchTask(ctx context.Context, projectID string, task *ResearchTask) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		task.ProjectID = projectID
		if len(task.Params) == 0 {
			task.Params = RawJSON(`{}`)
		}
		if task.Currency == "" {
			task.Currency = "USD"
		}
		return tx.Create(task).Error
	})
}

// FinishResearchTask 写入拉取结果与终态。
func (m *Model) FinishResearchTask(ctx context.Context, projectID string, task *ResearchTask) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&ResearchTask{}).Where("project_id = ? AND id = ?", projectID, task.ID).
			Updates(map[string]any{
				"provider_task_id": task.ProviderTaskID, "status": task.Status,
				"result": task.Result, "cost": task.Cost, "currency": task.Currency,
				"error": task.Error, "duration_ms": task.DurationMS,
				"finished_at": task.FinishedAt, "update_time": time.Now(),
			}).Error
	})
}

// ListResearchTasks 读取最近拉取批次。
func (m *Model) ListResearchTasks(ctx context.Context, projectID string, limit int) ([]ResearchTask, error) {
	var rows []ResearchTask
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("started_at DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// ResearchTaskByID 读取本工程的一次拉取。
func (m *Model) ResearchTaskByID(ctx context.Context, projectID string, taskID int64) (*ResearchTask, error) {
	var row ResearchTask
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, taskID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}
