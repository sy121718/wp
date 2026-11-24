package seomodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	seoenums "go_wp/internal/module/seo/enums"
	"go_wp/pkg/rls"
)

// Task 是由报告 finding 生成的复核任务。
type Task struct {
	ID             int64      `gorm:"column:id;primaryKey"`
	ProjectID      string     `gorm:"column:project_id"`
	Title          string     `gorm:"column:title"`
	TaskType       string     `gorm:"column:task_type"`
	Status         string     `gorm:"column:status"`
	Priority       int        `gorm:"column:priority"`
	SourceType     string     `gorm:"column:source_type"`
	SourceID       int64      `gorm:"column:source_id"`
	SourceReportID string     `gorm:"column:source_report_id"`
	SourceKey      string     `gorm:"column:source_key"`
	FindingCode    string     `gorm:"column:finding_code"`
	Severity       string     `gorm:"column:severity"`
	Query          string     `gorm:"column:query"`
	URL            string     `gorm:"column:url"`
	Evidence       string     `gorm:"column:evidence"`
	CreatedBy      uint64     `gorm:"column:created_by"`
	ApprovedBy     uint64     `gorm:"column:approved_by"`
	ApprovedAt     *time.Time `gorm:"column:approved_at"`
	ApprovalNote   string     `gorm:"column:approval_note"`
	CreateTime     time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime     time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (Task) TableName() string { return "seo_tasks" }

// TaskApproval 是一次审批流水。
type TaskApproval struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	ProjectID  string    `gorm:"column:project_id"`
	TaskID     int64     `gorm:"column:task_id"`
	Decision   string    `gorm:"column:decision"`
	Note       string    `gorm:"column:note"`
	ActorID    uint64    `gorm:"column:actor_id"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (TaskApproval) TableName() string { return "seo_task_approvals" }

// CreateTasks 批量创建报告任务；同 source_key 已存在时跳过。
func (m *Model) CreateTasks(ctx context.Context, projectID string, tasks []Task) (int64, error) {
	if len(tasks) == 0 {
		return 0, nil
	}
	var inserted int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		for i := range tasks {
			tasks[i].ProjectID = projectID
		}
		result := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}, {Name: "source_key"}},
			DoNothing: true,
		}).CreateInBatches(tasks, 100)
		inserted = result.RowsAffected
		return result.Error
	})
	return inserted, err
}

// ListTasks 读取本工程任务；statuses 为空表示全部。
func (m *Model) ListTasks(ctx context.Context, projectID string, statuses []string, limit int) ([]Task, error) {
	var rows []Task
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		query := tx.Where("project_id = ?", projectID)
		if len(statuses) > 0 {
			query = query.Where("status IN ?", statuses)
		}
		return query.Order("priority DESC, create_time DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// TaskByID 读取本工程的一个任务。
func (m *Model) TaskByID(ctx context.Context, projectID string, taskID int64) (*Task, error) {
	var row Task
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

// CountTasksForSource 统计一份报告已经转出的任务数。
func (m *Model) CountTasksForSource(ctx context.Context, projectID string, sourceID int64) (int64, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Task{}).
			Where("project_id = ? AND source_type = ? AND source_id = ?", projectID, "report_run", sourceID).
			Count(&count).Error
	})
	return count, err
}

// DecideTask 在事务内追加审批流水并更新任务终态。
func (m *Model) DecideTask(ctx context.Context, projectID string, taskID int64,
	decision, note string, actorID uint64, now time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var task Task
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND id = ?", projectID, taskID).First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return seoenums.Err(seoenums.ErrTaskMissing)
		}
		if err != nil {
			return err
		}
		if task.Status != "pending_approval" {
			return seoenums.Err(seoenums.ErrTaskState)
		}
		if err := tx.Create(&TaskApproval{
			ProjectID: projectID, TaskID: taskID, Decision: decision, Note: note,
			ActorID: actorID, CreateTime: now,
		}).Error; err != nil {
			return err
		}
		return tx.Model(&Task{}).Where("project_id = ? AND id = ?", projectID, taskID).
			Updates(map[string]any{
				"status": decision, "approved_by": actorID, "approved_at": now,
				"approval_note": note, "update_time": time.Now(),
			}).Error
	})
}

// CompleteTask 把已通过的任务标记完成。
func (m *Model) CompleteTask(ctx context.Context, projectID string, taskID int64) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var task Task
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND id = ?", projectID, taskID).First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return seoenums.Err(seoenums.ErrTaskMissing)
		}
		if err != nil {
			return err
		}
		if task.Status != "approved" {
			return seoenums.Err(seoenums.ErrTaskState)
		}
		return tx.Model(&Task{}).Where("project_id = ? AND id = ?", projectID, taskID).
			Updates(map[string]any{"status": "done", "update_time": time.Now()}).Error
	})
}
