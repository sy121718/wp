package fxmodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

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
