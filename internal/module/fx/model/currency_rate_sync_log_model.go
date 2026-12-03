package fxmodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
)

type SyncLogEntity struct {
	ID            string     `gorm:"column:id;primaryKey"`
	ProjectID     *string    `gorm:"column:project_id"`
	BaseCode      string     `gorm:"column:base_code;not null"`
	QuoteCode     string     `gorm:"column:quote_code;not null"`
	Rate          *string    `gorm:"column:rate"`
	PreviousRate  *string    `gorm:"column:previous_rate"`
	DeviationPct  *string    `gorm:"column:deviation_pct"`
	Source        string     `gorm:"column:source;not null"`
	SyncDay       time.Time  `gorm:"column:sync_day;not null"`
	Status        string     `gorm:"column:status;not null"`
	Message       string     `gorm:"column:message;not null"`
	RateID        *int64     `gorm:"column:rate_id"`
	ReviewedBy    string     `gorm:"column:reviewed_by;not null"`
	ReviewedAt    *time.Time `gorm:"column:reviewed_at"`
	ResolvedLogID *string    `gorm:"column:resolved_log_id"`
	CreateTime    time.Time  `gorm:"column:create_time;not null"`
}

func (SyncLogEntity) TableName() string { return "currency_rate_sync_logs" }

func (m *Model) InsertSyncLogTx(ctx context.Context, tx *gorm.DB, e *SyncLogEntity) error {
	// numeric 列不接受空串：调用方可能留空，这里统一归一成 NULL。
	if e.Rate != nil && strings.TrimSpace(*e.Rate) == "" {
		e.Rate = nil
	}
	if e.PreviousRate != nil && strings.TrimSpace(*e.PreviousRate) == "" {
		e.PreviousRate = nil
	}
	if e.DeviationPct != nil && strings.TrimSpace(*e.DeviationPct) == "" {
		e.DeviationPct = nil
	}
	return tx.WithContext(ctx).Create(e).Error
}

// ListSyncLogs 列出同步日志。pending_review 只返回「尚未被处理」的原行：
// 已有结果行（resolved_log_id 指回它）的旧待确认不再出现，避免重复确认。
// projectID 非空时只取该工程与全局（project_id IS NULL）的行。
func (m *Model) ListSyncLogs(ctx context.Context, projectID, status string, limit int) ([]*SyncLogEntity, error) {
	out := make([]*SyncLogEntity, 0, limit)
	q := m.db.WithContext(ctx).Table("currency_rate_sync_logs AS l").
		Select("l.*")
	if strings.TrimSpace(projectID) != "" {
		q = q.Where("(l.project_id = ? OR l.project_id IS NULL)", projectID)
	}
	if status != "" {
		q = q.Where("l.status = ?", status)
	}
	if status == "" || status == "pending_review" {
		// 排除已被结果行处理过的待确认原行。
		q = q.Where(`NOT (l.status = 'pending_review' AND EXISTS (
			SELECT 1 FROM currency_rate_sync_logs AS r WHERE r.resolved_log_id = l.id))`)
	}
	err := q.Order("l.create_time DESC").Limit(limit).Find(&out).Error
	return out, err
}

// PendingResolved 判断某条待确认是否已有处理结果行。
func (m *Model) PendingResolved(ctx context.Context, id string) (bool, error) {
	var n int64
	err := m.db.WithContext(ctx).Model(&SyncLogEntity{}).
		Where("resolved_log_id = ?", id).Count(&n).Error
	return n > 0, err
}

func (m *Model) GetSyncLog(ctx context.Context, id string) (*SyncLogEntity, error) {
	e := &SyncLogEntity{}
	err := m.db.WithContext(ctx).Model(&SyncLogEntity{}).Where("id = ?", id).First(e).Error
	return e, err
}
