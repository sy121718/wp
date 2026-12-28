package presentationmodel

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// FormNotification 是一条收件的通知意图，和收件共用工程及站点归属。
type FormNotification struct {
	ID                string     `gorm:"column:id;primaryKey"`
	ProjectID         string     `gorm:"column:project_id"`
	SiteID            string     `gorm:"column:site_id"`
	SubmissionID      int64      `gorm:"column:submission_id"`
	State             string     `gorm:"column:state"`
	Round             int        `gorm:"column:round"`
	Attempts          int        `gorm:"column:attempts"`
	RoundAttempts     int        `gorm:"column:round_attempts"`
	AttemptID         *string    `gorm:"column:attempt_id"`
	Recipient         string     `gorm:"column:recipient"`
	FailureKind       string     `gorm:"column:failure_kind"`
	ProviderMessageID string     `gorm:"column:provider_message_id"`
	DispatchAfter     time.Time  `gorm:"column:dispatch_after"`
	DispatchedAt      *time.Time `gorm:"column:dispatched_at"`
	StartedAt         *time.Time `gorm:"column:started_at"`
	UpdatedAt         time.Time  `gorm:"column:update_time"`
	CreatedAt         time.Time  `gorm:"column:create_time"`
}

func (FormNotification) TableName() string { return "site_form_notifications" }

type FormNotificationAttempt struct {
	ID                string     `gorm:"column:id;primaryKey"`
	NotificationID    string     `gorm:"column:notification_id"`
	ProjectID         string     `gorm:"column:project_id"`
	SiteID            string     `gorm:"column:site_id"`
	Round             int        `gorm:"column:round"`
	State             string     `gorm:"column:state"`
	Recipient         string     `gorm:"column:recipient"`
	FailureKind       string     `gorm:"column:failure_kind"`
	ProviderMessageID string     `gorm:"column:provider_message_id"`
	ReviewNote        string     `gorm:"column:review_note"`
	Resolution        string     `gorm:"column:resolution"`
	OperatorID        string     `gorm:"column:operator_id"`
	StartedAt         time.Time  `gorm:"column:started_at"`
	FinishedAt        *time.Time `gorm:"column:finished_at"`
}

func (FormNotificationAttempt) TableName() string { return "site_form_notification_attempts" }
func (m *Model) CreateFormNotificationTx(tx *gorm.DB, row *FormNotification) error {
	return tx.Create(row).Error
}
func (m *Model) LockFormNotificationTx(tx *gorm.DB, projectID, siteID, id string) (*FormNotification, error) {
	var row FormNotification
	err := tx.Where("project_id = ? AND site_id = ? AND id = ?", projectID, siteID, id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *Model) GetFormSubmissionTx(tx *gorm.DB, projectID, siteID string, id int64) (*FormSubmissionEntity, error) {
	var row FormSubmissionEntity
	err := tx.Where("project_id = ? AND source_site_id = ? AND id = ?", projectID, siteID, id).Take(&row).Error
	return &row, err
}
func (m *Model) BeginFormNotificationAttemptTx(tx *gorm.DB, row *FormNotification, attempt *FormNotificationAttempt) error {
	if err := tx.Create(attempt).Error; err != nil {
		return err
	}
	return tx.Model(&FormNotification{}).Where("id = ?", row.ID).Updates(map[string]any{"state": "sending", "attempt_id": attempt.ID, "attempts": gorm.Expr("attempts + 1"), "round_attempts": gorm.Expr("round_attempts + 1"), "started_at": attempt.StartedAt, "update_time": attempt.StartedAt, "failure_kind": ""}).Error
}

// FinishFormNotificationAttemptTx 返回本次回执是否仍有权推进通知；人工核对后的attempt是终态。
func (m *Model) FinishFormNotificationAttemptTx(tx *gorm.DB, row *FormNotification, attemptID, state, kind, recipient, messageID string, at time.Time) (bool, error) {
	result := tx.Model(&FormNotificationAttempt{}).Where("id = ? AND notification_id = ? AND state IN ? AND resolution = ''", attemptID, row.ID, []string{"sending", "unknown"}).Updates(map[string]any{"state": state, "failure_kind": kind, "recipient": recipient, "provider_message_id": messageID, "finished_at": at})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}
	states := []string{"sending"}
	if state == "accepted" {
		states = append(states, "unknown")
	}
	result = tx.Model(&FormNotification{}).Where("id = ? AND round = ? AND attempt_id = ? AND state IN ?", row.ID, row.Round, attemptID, states).Updates(map[string]any{"state": state, "failure_kind": kind, "recipient": recipient, "provider_message_id": messageID, "update_time": at, "dispatch_after": at})
	return result.RowsAffected == 1, result.Error
}

// BlockQueuedFormNotificationsTx 使已投递到队列的旧轮次失效，保留发送历史。
func (m *Model) BlockQueuedFormNotificationsTx(tx *gorm.DB, projectID string, ids []int64, kind string, at time.Time) error {
	return tx.Model(&FormNotification{}).Where("project_id = ? AND submission_id IN ? AND state = ?", projectID, ids, "queued").
		Updates(map[string]any{"state": "blocked", "failure_kind": kind, "round": gorm.Expr("round + 1"), "update_time": at}).Error
}

func (m *Model) RequeueFormNotificationTx(tx *gorm.DB, row *FormNotification, manual bool, at time.Time) error {
	updates := map[string]any{"state": "queued", "attempt_id": nil, "started_at": nil, "failure_kind": "", "update_time": at, "dispatch_after": at, "dispatched_at": nil}
	updates["round"] = row.Round + 1
	if manual {
		updates["round_attempts"] = 0
	}
	return tx.Model(&FormNotification{}).Where("id = ?", row.ID).Updates(updates).Error
}
func (m *Model) ResolveFormNotificationTx(tx *gorm.DB, row *FormNotification, resolution, operator, note string, at time.Time) error {
	if row.AttemptID == nil {
		return nil
	}
	updates := map[string]any{"resolution": resolution, "operator_id": operator, "review_note": note, "finished_at": at}
	if resolution == "confirmed_accepted" {
		updates["state"] = "accepted"
	}
	return tx.Model(&FormNotificationAttempt{}).Where("id = ? AND notification_id = ?", *row.AttemptID, row.ID).Updates(updates).Error
}
func (m *Model) ConfirmFormNotificationTx(tx *gorm.DB, row *FormNotification, at time.Time) error {
	return tx.Model(&FormNotification{}).Where("id = ?", row.ID).Updates(map[string]any{"state": "accepted", "failure_kind": "confirmed", "update_time": at}).Error
}
func (m *Model) FormNotifications(ctx context.Context, projectID string, submissionIDs []int64) ([]FormNotification, error) {
	rows := []FormNotification{}
	if len(submissionIDs) == 0 {
		return rows, nil
	}
	err := m.FormSubmissionsTx(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND submission_id IN ?", projectID, submissionIDs).Find(&rows).Error
	})
	return rows, err
}

// ClaimFormNotificationDispatchesTx 给待派发意图短租约；队列投递之前崩溃会在下一窗口恢复。
func (m *Model) ClaimFormNotificationDispatchesTx(tx *gorm.DB, projectID string, sites []string, now time.Time, limit int) ([]FormNotification, error) {
	rows := []FormNotification{}
	if err := tx.Where("site_id IN ?", sites).Where("project_id = ? AND state = ? AND dispatch_after <= ?", projectID, "queued", now).Order("dispatch_after,id").Limit(limit).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := tx.Model(&FormNotification{}).Where("id = ?", row.ID).Update("dispatch_after", now.Add(time.Minute)).Error; err != nil {
			return nil, err
		}
	}
	return rows, nil
}
func (m *Model) RecordFormNotificationDispatchTx(tx *gorm.DB, row *FormNotification, success bool, at time.Time) error {
	updates := map[string]any{"update_time": at}
	if success {
		updates["dispatched_at"] = at
		updates["failure_kind"] = ""
	} else {
		updates["failure_kind"] = "queue_unavailable"
	}
	return tx.Model(&FormNotification{}).Where("id = ? AND round = ? AND state = ?", row.ID, row.Round, "queued").Updates(updates).Error
}

func (m *Model) LockExpiredFormNotificationsTx(tx *gorm.DB, projectID string, sites []string, before time.Time, limit int) ([]FormNotification, error) {
	rows := []FormNotification{}
	err := tx.Where("site_id IN ?", sites).Where("project_id = ? AND state = ? AND started_at <= ?", projectID, "sending", before).Order("started_at,id").Limit(limit).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Find(&rows).Error
	return rows, err
}

func (m *Model) LockFormNotificationsBySubmissionsTx(tx *gorm.DB, projectID string, ids []int64) ([]FormNotification, error) {
	rows := []FormNotification{}
	err := tx.Where("project_id = ? AND submission_id IN ?", projectID, ids).Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}
