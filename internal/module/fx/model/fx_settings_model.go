package fxmodel

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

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

func (m *Model) GetSettings(ctx context.Context, projectID string) (*SettingsEntity, error) {
	e := &SettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SettingsEntity{}).
			Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

// UpsertSettingsWithPrevTx 原子保存工程汇率设置并在同一事务内返回更新前旧值（首次创建返回 nil, nil）。
// 通过 ON CONFLICT DO NOTHING + SELECT FOR UPDATE 消除并发首次保存的唯一冲突 500 与事务外读旧值竞态。
func (m *Model) UpsertSettingsWithPrevTx(ctx context.Context, tx *gorm.DB, e *SettingsEntity) (*SettingsEntity, error) {
	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return nil, serr
	}
	ins := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoNothing: true,
	}).Create(e)
	if ins.Error != nil {
		return nil, ins.Error
	}
	if ins.RowsAffected == 1 {
		return nil, nil
	}
	var existing SettingsEntity
	if gerr := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Model(&SettingsEntity{}).Where("project_id = ?", e.ProjectID).First(&existing).Error; gerr != nil {
		return nil, gerr
	}
	e.ID = existing.ID
	if uerr := tx.WithContext(ctx).Model(&SettingsEntity{}).
		Where("project_id = ?", e.ProjectID).
		Updates(map[string]any{
			"auto_sync_enabled":       e.AutoSyncEnabled,
			"provider":                e.Provider,
			"deviation_threshold_pct": e.DeviationThresholdPct,
			"stale_alert_days":        e.StaleAlertDays,
			"block_on_stale":          e.BlockOnStale,
			"update_time":             e.UpdateTime,
		}).Error; uerr != nil {
		return nil, uerr
	}
	return &existing, nil
}

// ListAllSettings 取所有工程的设置（后台同步任务用）。
func (m *Model) ListAllSettings(ctx context.Context) ([]*SettingsEntity, error) {
	var out []*SettingsEntity
	err := m.db.WithContext(ctx).Model(&SettingsEntity{}).Find(&out).Error
	return out, err
}
