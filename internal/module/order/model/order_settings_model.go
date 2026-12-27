package model

import (
	"context"
	"time"

	"github.com/google/uuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// SettingsEntity 是 order_settings 的一行。
type SettingsEntity struct {
	ID                  string          `gorm:"column:id;primaryKey"`
	ProjectID           string          `gorm:"column:project_id;not null"`
	UnpaidCancelMinutes int             `gorm:"column:unpaid_cancel_minutes;not null"`
	PendingRemindDays   int             `gorm:"column:pending_remind_days;not null"`
	ReturnWindowDays    int             `gorm:"column:return_window_days;not null"`
	OrderNoPrefix       string          `gorm:"column:order_no_prefix;not null"`
	AutoFinishEnabled      bool            `gorm:"column:auto_finish_enabled"`
	AutoFinishDays         int             `gorm:"column:auto_finish_days"`
	AllowUnreservedOrder   bool            `gorm:"column:allow_unreserved_order;not null"`
	AutoDispatchOnReserved bool            `gorm:"column:auto_dispatch_on_reserved;not null"`
	NotifyTemplates        json.RawMessage `gorm:"column:notify_templates;not null"`
	CreateTime          time.Time       `gorm:"column:create_time;not null"`
	UpdateTime          time.Time       `gorm:"column:update_time;not null"`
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

// LockSettingsForReadTx 在完结事务里锁定工程设置，避免与调整开关并发。
func (m *OrderModel) LockSettingsForReadTx(ctx context.Context, tx *gorm.DB, projectID string) (*SettingsEntity, error) {
	var row SettingsEntity
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).
		Where("project_id = ?", projectID).First(&row).Error
	return &row, err
}

// UpsertSettingsTx 保存订单基础设置（不覆盖 notify_templates）。
func (m *OrderModel) UpsertSettingsTx(ctx context.Context, tx *gorm.DB, e *SettingsEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if len(e.NotifyTemplates) == 0 {
		e.NotifyTemplates = json.RawMessage("{}")
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"unpaid_cancel_minutes", "pending_remind_days",
			"return_window_days", "order_no_prefix", "auto_finish_enabled", "auto_finish_days",
			"allow_unreserved_order", "auto_dispatch_on_reserved", "update_time"}),
	}).Create(e).Error
}

// UpsertNotifyTemplatesTx 保存订单通知模板映射（行不存在时按默认订单设置建行，不覆盖基础设置列）。
func (m *OrderModel) UpsertNotifyTemplatesTx(ctx context.Context, tx *gorm.DB, projectID string, raw json.RawMessage, at time.Time) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	e := &SettingsEntity{
		ID: uuid.NewString(), ProjectID: projectID,
		UnpaidCancelMinutes: 30, PendingRemindDays: 3, ReturnWindowDays: 7, AutoFinishDays: 14,
		NotifyTemplates: raw, CreateTime: at, UpdateTime: at,
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"notify_templates", "update_time"}),
	}).Create(e).Error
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
