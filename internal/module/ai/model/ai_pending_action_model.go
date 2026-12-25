package aimodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

const tableNameAIPendingAction = "ai_pending_action"

// AIPendingActionEntity 对应 ai_pending_action 表，记录 AI 预演通过、等待用户确认的写操作。
type AIPendingActionEntity struct {
	ID                    int64      `gorm:"column:id;primaryKey"`
	ActionUID             string     `gorm:"column:action_uid"`
	SessionID             int64      `gorm:"column:session_id"`
	TaskID                *string    `gorm:"column:task_id"`
	StepUID               string     `gorm:"column:step_uid"`
	UserID                int64      `gorm:"column:user_id"`
	ProjectID             string     `gorm:"column:project_id"`
	SiteID                string     `gorm:"column:site_id"`
	CandidateVersion      int        `gorm:"column:candidate_version"`
	ExpectedTargetVersion int64      `gorm:"column:expected_target_version"`
	TargetObjectsJSON     string     `gorm:"column:target_objects_json"`
	Method                string     `gorm:"column:method"`
	Path                  string     `gorm:"column:path"`
	QueryJSON             string     `gorm:"column:query_json"`
	BodyJSON              string     `gorm:"column:body_json"`
	DryRunSummary         *string    `gorm:"column:dry_run_summary"`
	IdempotencyKey        string     `gorm:"column:idempotency_key"`
	Status                string     `gorm:"column:status"`
	ResultJSON            *string    `gorm:"column:result_json"`
	ExpiresAt             *time.Time `gorm:"column:expires_at"`
	CreateTime            time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime            time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (AIPendingActionEntity) TableName() string { return tableNameAIPendingAction }

// PendingActionModel 封装 ai_pending_action 的原子读写与状态迁移原语。
type PendingActionModel struct {
	db *gorm.DB
}

func NewPendingActionModel(db *gorm.DB) *PendingActionModel {
	return &PendingActionModel{db: db}
}

func (m *PendingActionModel) CreateTx(tx *gorm.DB, row *AIPendingActionEntity) error {
	if m == nil || m.db == nil || row == nil {
		return errors.New("pending action db unavailable")
	}
	return tx.Create(row).Error
}

func (m *PendingActionModel) GetByUID(ctx context.Context, uid string) (*AIPendingActionEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("pending action db unavailable")
	}
	var row AIPendingActionEntity
	err := m.db.WithContext(ctx).Where("action_uid = ?", uid).Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ClaimExecuting 原子抢占 pending -> executing；仅属主本人且未过期才成功，返回受影响行数。
func (m *PendingActionModel) ClaimExecutingTx(tx *gorm.DB, uid string, userID int64, now time.Time) (int64, error) {
	if m == nil || m.db == nil {
		return 0, errors.New("pending action db unavailable")
	}
	res := tx.Model(&AIPendingActionEntity{}).
		Where("action_uid = ? AND user_id = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)",
			uid, userID, "pending", now).
		Updates(map[string]any{"status": "executing", "update_time": now})
	return res.RowsAffected, res.Error
}

// MarkFinished 在执行完成后记录最终状态与 JSON 结果。
func (m *PendingActionModel) MarkFinished(ctx context.Context, uid, status string, resultJSON *string, now time.Time) error {
	if m == nil || m.db == nil {
		return errors.New("pending action db unavailable")
	}
	return m.db.WithContext(ctx).Model(&AIPendingActionEntity{}).
		Where("action_uid = ?", uid).
		Updates(map[string]any{"status": status, "result_json": resultJSON, "update_time": now}).Error
}

// CancelPending 原子将本人名下 pending 动作置为 cancelled。
func (m *PendingActionModel) CancelPending(ctx context.Context, uid string, userID int64, now time.Time) (int64, error) {
	if m == nil || m.db == nil {
		return 0, errors.New("pending action db unavailable")
	}
	res := m.db.WithContext(ctx).Model(&AIPendingActionEntity{}).
		Where("action_uid = ? AND user_id = ? AND status = ?", uid, userID, "pending").
		Updates(map[string]any{"status": "cancelled", "update_time": now})
	return res.RowsAffected, res.Error
}

// InvalidateByTaskCandidateTx 在指定事务内将旧候选版本下的 pending 动作批量失效。
func (m *PendingActionModel) InvalidateByTaskCandidateTx(tx *gorm.DB, taskID string, beforeCandidateVersion int, now time.Time) (int64, error) {
	res := tx.Model(&AIPendingActionEntity{}).
		Where("task_id = ? AND status = ? AND candidate_version < ?", taskID, "pending", beforeCandidateVersion).
		Updates(map[string]any{"status": "expired", "update_time": now})
	return res.RowsAffected, res.Error
}

// InvalidateByTaskStepsTx 在指定事务内将受影响步骤的 pending 动作失效。
func (m *PendingActionModel) InvalidateByTaskStepsTx(tx *gorm.DB, taskID string, stepUIDs []string, now time.Time) (int64, error) {
	if len(stepUIDs) == 0 {
		return 0, nil
	}
	res := tx.Model(&AIPendingActionEntity{}).
		Where("task_id = ? AND status = ? AND step_uid IN ?", taskID, "pending", stepUIDs).
		Updates(map[string]any{"status": "expired", "update_time": now})
	return res.RowsAffected, res.Error
}

// RunActionStatusesTx 调用方已锁任务行，只统计这一轮产生的确认。
func (m *PendingActionModel) RunActionStatusesTx(tx *gorm.DB, task, run string) ([]string, error) {
	var states []string
	err := tx.Model(&AIPendingActionEntity{}).Where("task_id = ? AND step_uid = ?", task, run).Pluck("status", &states).Error
	return states, err
}
