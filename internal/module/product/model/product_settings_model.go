package productmodel

import (
	"context"
	"time"

	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

// SettingsEntity 是 product_settings 的一行。
type SettingsEntity struct {
	ID                  string    `gorm:"column:id;primaryKey"`
	ProjectID           string    `gorm:"column:project_id;not null"`
	WarnBelowCost       bool      `gorm:"column:warn_below_cost;not null"`
	DefaultBundleLayout string    `gorm:"column:default_bundle_layout;not null"`
	CreatedAt           time.Time `gorm:"column:create_time;not null"`
	UpdatedAt           time.Time `gorm:"column:update_time;not null"`
}

func (SettingsEntity) TableName() string { return "product_settings" }

func (m *Model) GetProductSettings(ctx context.Context, projectID string) (*SettingsEntity, error) {
	e := &SettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SettingsEntity{}).Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

func (m *Model) UpsertProductSettingsTx(ctx context.Context, tx *gorm.DB, e *SettingsEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	var existing SettingsEntity
	gerr := tx.WithContext(ctx).Model(&SettingsEntity{}).Where("project_id = ?", e.ProjectID).First(&existing).Error
	if gerr != nil {
		return tx.WithContext(ctx).Create(e).Error
	}
	return tx.WithContext(ctx).Model(&SettingsEntity{}).Where("project_id = ?", e.ProjectID).
		Updates(map[string]any{
			"warn_below_cost":       e.WarnBelowCost,
			"default_bundle_layout": e.DefaultBundleLayout,
			"update_time":           time.Now().UTC(),
		}).Error
}
