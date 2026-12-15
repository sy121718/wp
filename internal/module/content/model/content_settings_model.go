package contentmodel

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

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

// InsertContentSettingAudit 写一条文章设置审计（无事务外独立写入）。
func (m *Model) InsertContentSettingAudit(ctx context.Context, projectID, key, operatorID, operatorName string, at time.Time) error {
	return m.scoped(ctx, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Create(&SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &projectID, Module: "content", SettingKey: key,
			NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: at,
		}).Error
	})
}
