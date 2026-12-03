package purchasemodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// PurchaseSettingsEntity 是 purchase_settings 的一行。
type PurchaseSettingsEntity struct {
	ID                    string    `gorm:"column:id;primaryKey"`
	ProjectID             string    `gorm:"column:project_id;not null"`
	DefaultCurrency       string    `gorm:"column:default_currency;not null"`
	DefaultTermDays       int       `gorm:"column:default_term_days;not null"`
	AllocMethod           string    `gorm:"column:alloc_method;not null"`
	MatchTolerancePct     int       `gorm:"column:match_tolerance_pct;not null"`
	DueAlertDays          int       `gorm:"column:due_alert_days;not null"`
	CodePrefix            string    `gorm:"column:code_prefix;not null"`
	RequireReceiptVoucher bool      `gorm:"column:require_receipt_voucher;not null"`
	CreateTime            time.Time `gorm:"column:create_time;not null"`
	UpdateTime            time.Time `gorm:"column:update_time;not null"`
}

func (PurchaseSettingsEntity) TableName() string { return "purchase_settings" }

func (m *Model) GetPurchaseSettings(ctx context.Context, projectID string) (*PurchaseSettingsEntity, error) {
	e := &PurchaseSettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseSettingsEntity{}).Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

func (m *Model) UpsertPurchaseSettingsTx(ctx context.Context, tx *gorm.DB, e *PurchaseSettingsEntity) error {
	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	var existing PurchaseSettingsEntity
	gerr := tx.WithContext(ctx).Model(&PurchaseSettingsEntity{}).Where("project_id = ?", e.ProjectID).First(&existing).Error
	if gerr != nil {
		return tx.WithContext(ctx).Create(e).Error
	}
	return tx.WithContext(ctx).Model(&PurchaseSettingsEntity{}).Where("project_id = ?", e.ProjectID).
		Updates(map[string]any{
			"default_currency": e.DefaultCurrency, "default_term_days": e.DefaultTermDays,
			"alloc_method": e.AllocMethod, "match_tolerance_pct": e.MatchTolerancePct,
			"due_alert_days": e.DueAlertDays, "code_prefix": e.CodePrefix,
			"require_receipt_voucher": e.RequireReceiptVoucher, "update_time": time.Now().UTC(),
		}).Error
}
