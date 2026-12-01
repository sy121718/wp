package fxmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// RateEntity 是 currency_rates 的一行（追加式历史）。
type RateEntity struct {
	ID           int64      `gorm:"column:id;primaryKey"`
	ProjectID    *string    `gorm:"column:project_id"`
	BaseCode     string     `gorm:"column:base_code;not null"`
	QuoteCode    string     `gorm:"column:quote_code;not null"`
	Rate         string     `gorm:"column:rate;not null"`
	EffectiveAt  time.Time  `gorm:"column:effective_at;not null"`
	Source       string     `gorm:"column:source;not null"`
	SyncDay      *time.Time `gorm:"column:sync_day"`
	OperatorID   string     `gorm:"column:operator_id;not null"`
	OperatorName string     `gorm:"column:operator_name;not null"`
	CreateTime   time.Time  `gorm:"column:create_time;not null"`
}

func (RateEntity) TableName() string { return "currency_rates" }

// TrimmedRate 去掉 numeric 读回时补齐的尾随零（7 -> 7.00000000 -> 7）。
func (e *RateEntity) TrimmedRate() string {
	return trimNumeric(e.Rate)
}

func trimNumeric(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

type SettingsEntity struct {
	ID                    string    `gorm:"column:id;primaryKey"`
	ProjectID             string    `gorm:"column:project_id;not null"`
	AutoSyncEnabled       bool      `gorm:"column:auto_sync_enabled;not null"`
	Provider              string    `gorm:"column:provider;not null"`
	DeviationThresholdPct int       `gorm:"column:deviation_threshold_pct;not null"`
	StaleAlertDays        int       `gorm:"column:stale_alert_days;not null"`
	BlockOnStale          bool      `gorm:"column:block_on_stale;not null"`
	CreateTime            time.Time `gorm:"column:create_time;not null"`
	UpdateTime            time.Time `gorm:"column:update_time;not null"`
}

func (SettingsEntity) TableName() string { return "fx_settings" }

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

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

// LatestRateAt 取 effective_at <= at 的最新一条。
func (m *Model) LatestRateAt(ctx context.Context, base, quote string, at time.Time) (*RateEntity, error) {
	e := &RateEntity{}
	err := m.db.WithContext(ctx).Model(&RateEntity{}).
		Where("upper(base_code) = ? AND upper(quote_code) = ? AND effective_at <= ?",
			strings.ToUpper(base), strings.ToUpper(quote), at).
		Order("effective_at DESC, id DESC").First(e).Error
	return e, err
}

func (m *Model) PreviousRate(ctx context.Context, base, quote string) (*RateEntity, error) {
	e := &RateEntity{}
	err := m.db.WithContext(ctx).Model(&RateEntity{}).
		Where("upper(base_code) = ? AND upper(quote_code) = ?",
			strings.ToUpper(base), strings.ToUpper(quote)).
		Order("effective_at DESC, id DESC").First(e).Error
	return e, err
}

func (m *Model) InsertRate(ctx context.Context, e *RateEntity) error {
	return m.db.WithContext(ctx).Create(e).Error
}

func (m *Model) InsertRateTx(ctx context.Context, tx *gorm.DB, e *RateEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListRates(ctx context.Context, base, quote string, limit int) ([]*RateEntity, error) {
	out := make([]*RateEntity, 0, limit)
	err := m.db.WithContext(ctx).Model(&RateEntity{}).
		Where("upper(base_code) = ? AND upper(quote_code) = ?",
			strings.ToUpper(base), strings.ToUpper(quote)).
		Order("effective_at DESC, id DESC").Limit(limit).Find(&out).Error
	return out, err
}

// RateExistsOnSyncDay 判断同币对同源同同步日是否已有记录（自动同步幂等）。
func (m *Model) RateExistsOnSyncDay(ctx context.Context, base, quote, source string, day time.Time) (bool, error) {
	var n int64
	err := m.db.WithContext(ctx).Model(&RateEntity{}).
		Where("upper(base_code) = ? AND upper(quote_code) = ? AND source = ? AND sync_day = ?",
			strings.ToUpper(base), strings.ToUpper(quote), source, day.Format("2006-01-02")).
		Count(&n).Error
	return n > 0, err
}

func (m *Model) GetSettings(ctx context.Context, projectID string) (*SettingsEntity, error) {
	e := &SettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SettingsEntity{}).
			Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

func (m *Model) UpsertSettingsTx(ctx context.Context, tx *gorm.DB, e *SettingsEntity) error {
	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	var existing SettingsEntity
	gerr := tx.WithContext(ctx).Model(&SettingsEntity{}).
		Where("project_id = ?", e.ProjectID).First(&existing).Error
	if errors.Is(gerr, gorm.ErrRecordNotFound) {
		return tx.WithContext(ctx).Create(e).Error
	}
	if gerr != nil {
		return gerr
	}
	e.ID = existing.ID
	return tx.WithContext(ctx).Model(&SettingsEntity{}).
		Where("project_id = ?", e.ProjectID).
		Updates(map[string]any{
			"auto_sync_enabled":       e.AutoSyncEnabled,
			"provider":                e.Provider,
			"deviation_threshold_pct": e.DeviationThresholdPct,
			"stale_alert_days":        e.StaleAlertDays,
			"block_on_stale":          e.BlockOnStale,
			"update_time":             e.UpdateTime,
		}).Error
}

// ListAllSettings 取所有工程的设置（后台同步任务用）。
func (m *Model) ListAllSettings(ctx context.Context) ([]*SettingsEntity, error) {
	var out []*SettingsEntity
	err := m.db.WithContext(ctx).Model(&SettingsEntity{}).Find(&out).Error
	return out, err
}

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

// MarkSyncLogTx 写回确认 / 忽略结果；因该表有防改删触发器，
// 只有在本事务内已 SET LOCAL app.correction_id 时才可能成功 —— 这里改用「另插一条结果行」，
// 保持追加语义。见 service：ResolvePending 不更新原行，而是追加 approved/ignored 行。
func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.db.WithContext(ctx).Transaction(fn)
}
