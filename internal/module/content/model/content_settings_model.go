package contentmodel

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// SettingsEntity 是 content_settings 的一行。
type SettingsEntity struct {
	ID              string    `gorm:"column:id;primaryKey"`
	ProjectID       string    `gorm:"column:project_id;not null"`
	ArticlePageSize int       `gorm:"column:article_page_size;not null"`
	CreateTime      time.Time `gorm:"column:create_time;not null"`
	UpdateTime      time.Time `gorm:"column:update_time;not null"`
}

func (SettingsEntity) TableName() string { return "content_settings" }

// GetSettings 读文章设置；无行返回 gorm.ErrRecordNotFound。
func (m *Model) GetSettings(ctx context.Context, projectID string) (*SettingsEntity, error) {
	e := &SettingsEntity{}
	err := m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SettingsEntity{}).Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

// UpsertSettingsTx 保存文章设置。
func (m *Model) UpsertSettingsTx(ctx context.Context, tx *gorm.DB, e *SettingsEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"article_page_size", "update_time"}),
	}).Create(e).Error
}

// SettingAuditEntity 是 setting_audit_logs 的一行（内容模块）。
type SettingAuditEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	ProjectID    *string   `gorm:"column:project_id"`
	Module       string    `gorm:"column:module;not null"`
	SettingKey   string    `gorm:"column:setting_key;not null"`
	OldValue     string    `gorm:"column:old_value;not null"`
	NewValue     string    `gorm:"column:new_value;not null"`
	OperatorID   string    `gorm:"column:operator_id;not null"`
	OperatorName string    `gorm:"column:operator_name;not null"`
	CreateTime   time.Time `gorm:"column:create_time;not null"`
}

func (SettingAuditEntity) TableName() string { return "setting_audit_logs" }

// InsertContentSettingAuditTx 写一条文章设置审计。
func (m *Model) InsertContentSettingAuditTx(ctx context.Context, tx *gorm.DB, projectID, key, operatorID, operatorName string, at time.Time) error {
	return tx.WithContext(ctx).Create(&SettingAuditEntity{
		ID: uuid.NewString(), ProjectID: &projectID, Module: "content", SettingKey: key,
		NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: at,
	}).Error
}
