package securitymodel

import (
	"context"
	"go_wp/pkg/waf"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type SettingsEntity struct {
	ID            string    `gorm:"column:id;primaryKey"`
	Version       int64     `gorm:"column:version"`
	Enabled       bool      `gorm:"column:enabled"`
	BodyLimit     int64     `gorm:"column:body_limit"`
	ParanoiaLevel int       `gorm:"column:paranoia_level"`
	UpdateBy      uint64    `gorm:"column:update_by"`
	CreateTime    time.Time `gorm:"column:create_time;autoCreateTime:false"`
	UpdateTime    time.Time `gorm:"column:update_time;autoUpdateTime:false"`
}

func (SettingsEntity) TableName() string { return "sys_security_settings" }

type EventEntity struct {
	ID              string      `gorm:"column:id;primaryKey"`
	RequestID       string      `gorm:"column:request_id"`
	Route           string      `gorm:"column:route"`
	Method          string      `gorm:"column:method"`
	ClientIP        string      `gorm:"column:client_ip"`
	CountryCode     string      `gorm:"column:country_code"`
	BodyInspection  string      `gorm:"column:body_inspection"`
	Matches         []waf.Match `gorm:"column:matches;serializer:json"`
	InspectionError bool        `gorm:"column:inspection_error"`
	CreateTime      time.Time   `gorm:"column:create_time;autoCreateTime:false"`
	UpdateTime      time.Time   `gorm:"column:update_time;autoUpdateTime:false"`
}

func (EventEntity) TableName() string { return "sys_security_events" }

type EventFilter struct {
	RequestID string
	RuleID    int
	Coverage  string
}

type Model struct{ db *gorm.DB }

func New(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) Settings(ctx context.Context) (*SettingsEntity, error) {
	var out SettingsEntity
	if err := m.db.WithContext(ctx).Take(&out).Error; err != nil {
		return nil, err
	}
	return &out, nil
}

// PatchSettings 仅更新 WAF 观察策略，以版本号作原子比较交换。
func (m *Model) PatchSettings(ctx context.Context, row SettingsEntity, expected int64) (bool, error) {
	r := m.db.WithContext(ctx).Model(&SettingsEntity{}).Where("id = ? AND version = ?", row.ID, expected).Updates(map[string]any{
		"version": row.Version, "enabled": row.Enabled, "body_limit": row.BodyLimit, "paranoia_level": row.ParanoiaLevel, "update_by": row.UpdateBy, "update_time": row.UpdateTime,
	})
	return r.RowsAffected == 1, r.Error
}

func (m *Model) CreateBatch(ctx context.Context, rows []EventEntity) error {
	if len(rows) == 0 {
		return nil
	}
	return m.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

func (m *Model) eventQuery(ctx context.Context, f EventFilter) *gorm.DB {
	q := m.db.WithContext(ctx).Model(&EventEntity{})
	if f.RequestID != "" {
		q = q.Where("request_id = ?", f.RequestID)
	}
	if f.Coverage != "" {
		q = q.Where("body_inspection = ?", f.Coverage)
	}
	if f.RuleID > 0 {
		q = q.Where("matches @> jsonb_build_array(jsonb_build_object('id', ?::integer))", f.RuleID)
	}
	return q
}
func (m *Model) Count(ctx context.Context, f EventFilter) (int64, error) {
	var n int64
	err := m.eventQuery(ctx, f).Count(&n).Error
	return n, err
}
func (m *Model) List(ctx context.Context, f EventFilter, offset, limit int) ([]EventEntity, error) {
	var rows []EventEntity
	err := m.eventQuery(ctx, f).Offset(offset).Limit(limit).Order("create_time DESC, id DESC").Find(&rows).Error
	return rows, err
}

// DeleteExpired 批次删除过期或超过数量水位的观察记录，不影响追加式业务审计。
func (m *Model) DeleteExpired(ctx context.Context, before time.Time, maxRows, limit int) error {
	db := m.db.WithContext(ctx)
	expired := db.Model(&EventEntity{}).Select("id").Where("create_time < ?", before).Order("create_time,id").Limit(limit)
	overflow := db.Model(&EventEntity{}).Select("id").Where("id NOT IN (?)", expired).Order("create_time DESC,id DESC").Offset(maxRows).Limit(limit)
	return db.Where("id IN (?) OR id IN (?)", expired, overflow).Delete(&EventEntity{}).Error
}
