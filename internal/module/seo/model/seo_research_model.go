package seomodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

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

// LockResearchProviderTx 在短事务内串行检查与登记，同一连接的并发提交不能重复领用。
func (m *Model) LockResearchProviderTx(tx *gorm.DB, provider string) error {
	return tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Where("provider = ?", provider).Take(&Connection{}).Error
}

func (m *Model) RecentResearchTaskTx(tx *gorm.DB, task *ResearchTask, since time.Time, ignored []string) (*ResearchTask, error) {
	var row ResearchTask
	// JSONB 双向包含按集合比较关键词数组，大小写与顺序变化不产生新批次。
	omit := strings.Join(ignored, ",")
	match := `lower((params - string_to_array(?, ','))::text)::jsonb @> lower((?::jsonb - string_to_array(?, ','))::text)::jsonb
 AND lower((params - string_to_array(?, ','))::text)::jsonb <@ lower((?::jsonb - string_to_array(?, ','))::text)::jsonb`
	err := tx.Where("project_id = ? AND provider = ? AND action = ? AND started_at >= ?", task.ProjectID, task.Provider, task.Action, since).
		Where(match, omit, string(task.Params), omit, omit, string(task.Params), omit).Order("started_at DESC, id DESC").Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *Model) CreateResearchTaskTx(tx *gorm.DB, task *ResearchTask) error {
	return tx.Create(task).Error
}

func (m *Model) LatestCompletedResearch(ctx context.Context, projectID, provider string) (*ResearchTask, error) {
	var row ResearchTask
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND provider = ? AND status = 'completed'", projectID, provider).Order("started_at DESC, id DESC").Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FinishResearchTask 写入拉取结果与终态。
func (m *Model) FinishResearchTask(ctx context.Context, projectID string, task *ResearchTask) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&ResearchTask{}).Where("project_id = ? AND id = ? AND status = 'running'", projectID, task.ID).
			Updates(map[string]any{
				"provider_task_id": task.ProviderTaskID, "status": task.Status,
				"result": task.Result, "cost": task.Cost, "currency": task.Currency,
				"error": task.Error, "duration_ms": task.DurationMS,
				"finished_at": task.FinishedAt, "update_time": time.Now(),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

// ListResearchTasks 读取最近拉取批次。
func (m *Model) ListResearchTasks(ctx context.Context, projectID string, limit int) ([]ResearchTask, error) {
	var rows []ResearchTask
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Omit("result", "params").Where("project_id = ?", projectID).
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

// ResearchArtifact 是一次提供方 HTTP 调用的原始证据。
type ResearchArtifact struct {
	ID             int64     `gorm:"column:id;primaryKey"`
	ProjectID      string    `gorm:"column:project_id"`
	TaskID         int64     `gorm:"column:task_id"`
	CallIndex      int       `gorm:"column:call_index"`
	Action         string    `gorm:"column:action"`
	Endpoint       string    `gorm:"column:endpoint"`
	Label          string    `gorm:"column:label"`
	RequestBody    RawJSON   `gorm:"column:request_body;type:jsonb"`
	ResponseBody   RawJSON   `gorm:"column:response_body;type:jsonb"`
	ResponseRaw    string    `gorm:"column:response_raw"`
	ResponseSHA256 string    `gorm:"column:response_sha256"`
	HTTPStatus     int       `gorm:"column:http_status"`
	ProviderTaskID string    `gorm:"column:provider_task_id"`
	Cost           *float64  `gorm:"column:cost"`
	Currency       string    `gorm:"column:currency"`
	Error          string    `gorm:"column:error"`
	ObservedAt     time.Time `gorm:"column:observed_at"`
	CreateTime     time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (ResearchArtifact) TableName() string { return "seo_research_artifacts" }

// RecordResearchArtifact 立即落库一次提供方调用的原始记录。
func (m *Model) RecordResearchArtifact(ctx context.Context, projectID string, artifact *ResearchArtifact) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		artifact.ProjectID = projectID
		if len(artifact.RequestBody) == 0 {
			artifact.RequestBody = RawJSON(`{}`)
		}
		if artifact.Currency == "" {
			artifact.Currency = "USD"
		}
		return tx.Create(artifact).Error
	})
}

// CountResearchArtifacts 统计一次研究保留的原始调用数。
func (m *Model) CountResearchArtifacts(ctx context.Context, projectID string, taskID int64) (int64, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&ResearchArtifact{}).Where("project_id = ? AND task_id = ?", projectID, taskID).Count(&count).Error
	})
	return count, err
}
