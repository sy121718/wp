package model

import (
	"gorm.io/gorm"
	"time"
)

// SettingAuditLog 与共享配置审计表的安全字段一一对应。
type SettingAuditLog struct {
	ID, ProjectID, Module, SettingKey, OldValue, NewValue, OperatorID, OperatorName string
	CreateTime                                                                      time.Time
}

func (SettingAuditLog) TableName() string { return "setting_audit_logs" }

// AppendSettingAuditTx 与通道配置在同一事务写入审计。
func (s *Store) AppendSettingAuditTx(tx *gorm.DB, row *SettingAuditLog) error {
	return tx.Create(row).Error
}
