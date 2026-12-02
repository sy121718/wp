package model

import (
	"context"
	"time"

	"github.com/google/uuid"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// SettingsEntity 是 order_settings 的一行。
type SettingsEntity struct {
	ID                  string    `gorm:"column:id;primaryKey"`
	ProjectID           string    `gorm:"column:project_id;not null"`
	UnpaidCancelMinutes int       `gorm:"column:unpaid_cancel_minutes;not null"`
	PendingRemindDays   int       `gorm:"column:pending_remind_days;not null"`
	ReturnWindowDays    int       `gorm:"column:return_window_days;not null"`
	OrderNoPrefix       string    `gorm:"column:order_no_prefix;not null"`
	CreateTime          time.Time `gorm:"column:create_time;not null"`
	UpdateTime          time.Time `gorm:"column:update_time;not null"`
}

func (SettingsEntity) TableName() string { return "order_settings" }

// GetSettings 读订单设置；无行返回 ErrRecordNotFound。
func (m *OrderModel) GetSettings(ctx context.Context, projectID string) (*SettingsEntity, error) {
	e := &SettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SettingsEntity{}).Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

// UpsertSettingsTx 保存订单设置。
func (m *OrderModel) UpsertSettingsTx(ctx context.Context, tx *gorm.DB, e *SettingsEntity) error {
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
			"unpaid_cancel_minutes": e.UnpaidCancelMinutes,
			"pending_remind_days":   e.PendingRemindDays,
			"return_window_days":    e.ReturnWindowDays,
			"order_no_prefix":       e.OrderNoPrefix,
			"update_time":           time.Now().UTC(),
		}).Error
}

// SettingAuditEntity 是 setting_audit_logs 的一行（订单模块）。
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

// InsertOrderSettingAuditTx 写一条订单设置审计。
func (m *OrderModel) InsertOrderSettingAuditTx(ctx context.Context, tx *gorm.DB, projectID, key, operatorID, operatorName string, at time.Time) error {
	return tx.WithContext(ctx).Create(&SettingAuditEntity{
		ID: uuid.NewString(), ProjectID: &projectID, Module: "order", SettingKey: key,
		NewValue: "saved", OperatorID: operatorID, OperatorName: operatorName, CreateTime: at,
	}).Error
}
