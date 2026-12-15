package model

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// NotifySettingsEntity 是 order_notify_settings 的一行（每工程一行）。
type NotifySettingsEntity struct {
	ID             string    `gorm:"column:id;primaryKey"`
	ProjectID      string    `gorm:"column:project_id;not null"`
	PendingTpl     string    `gorm:"column:pending_tpl;not null"`
	PaidTpl        string    `gorm:"column:paid_tpl;not null"`
	ProcessingTpl  string    `gorm:"column:processing_tpl;not null"`
	ShippedTpl     string    `gorm:"column:shipped_tpl;not null"`
	CompletedTpl   string    `gorm:"column:completed_tpl;not null"`
	CancelledTpl   string    `gorm:"column:cancelled_tpl;not null"`
	RefundedTpl    string    `gorm:"column:refunded_tpl;not null"`
	NoteTpl        string    `gorm:"column:note_tpl;not null"`
	CreateTime     time.Time `gorm:"column:create_time;not null"`
	UpdateTime     time.Time `gorm:"column:update_time;not null"`
}

func (NotifySettingsEntity) TableName() string { return "order_notify_settings" }

// GetNotifySettings 读订单通知设置；无行返回 gorm.ErrRecordNotFound。
func (m *OrderModel) GetNotifySettings(ctx context.Context, projectID string) (*NotifySettingsEntity, error) {
	e := &NotifySettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&NotifySettingsEntity{}).Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

// UpsertNotifySettingsTx 保存订单通知设置。
func (m *OrderModel) UpsertNotifySettingsTx(ctx context.Context, tx *gorm.DB, e *NotifySettingsEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"pending_tpl", "paid_tpl", "processing_tpl", "shipped_tpl",
			"completed_tpl", "cancelled_tpl", "refunded_tpl", "note_tpl", "update_time"}),
	}).Create(e).Error
}
