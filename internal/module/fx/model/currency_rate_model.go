package fxmodel

import (
	"context"
	"go_wp/pkg/database"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Model 提供汇率、设置和同步日志的表访问。
type Model struct{ db *gorm.DB }

// NewModel 创建汇率模块的表访问模型。
func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

// MarkSyncLogTx 写回确认 / 忽略结果；因该表有防改删触发器，
// 只有在本事务内已 SET LOCAL app.correction_id 时才可能成功 —— 这里改用「另插一条结果行」，
// 保持追加语义。见 service：ResolvePending 不更新原行，而是追加 approved/ignored 行。
func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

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
