package fxmodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// SettingAuditEntity 是 setting_audit_logs 的一行（追加式）。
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

func (m *Model) InsertSettingAuditTx(ctx context.Context, tx *gorm.DB, rows []*SettingAuditEntity) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

func (m *Model) ListSettingAudits(ctx context.Context, projectID, module, key string, limit int) ([]*SettingAuditEntity, error) {
	out := make([]*SettingAuditEntity, 0, limit)
	pid := strings.TrimSpace(projectID)
	run := func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&SettingAuditEntity{}).
			Where("module = ?", module)
		if pid != "" {
			q = q.Where("(project_id = ? OR project_id IS NULL)", pid)
		}
		if key != "" {
			q = q.Where("setting_key = ?", key)
		}
		return q.Order("create_time DESC").Limit(limit).Find(&out).Error
	}
	if pid != "" {
		return out, rls.InProjectScope(ctx, m.db, pid, run)
	}
	return out, run(m.db)
}
