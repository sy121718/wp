package model

import (
	"context"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"time"
)

type TaxRuleEntity struct {
	ID                                         string `gorm:"primaryKey"`
	ProjectID, SiteID, Name, Country, Province string
	RatePPM                                    int64
	PricesIncludeTax, TaxShipping, Enabled     bool
	UpdateBy                                   uint64
	UpdateTime                                 time.Time
}

func (TaxRuleEntity) TableName() string { return "order_tax_rules" }
func (m *OrderModel) TaxRulesTx(ctx context.Context, tx *gorm.DB, project string) (rows []TaxRuleEntity, err error) {
	err = tx.WithContext(ctx).Model(&TaxRuleEntity{}).Where("project_id = ?", project).Order("site_id, country, province, id").Find(&rows).Error
	return
}
func (m *OrderModel) TaxRules(ctx context.Context, project string) (rows []TaxRuleEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error { rows, err = m.TaxRulesTx(ctx, tx, project); return err })
	return
}
func (m *OrderModel) TaxRule(ctx context.Context, project, site, id string) (*TaxRuleEntity, error) {
	return rls.InProjectScopeTx(ctx, m.db, project, func(tx *gorm.DB) (*TaxRuleEntity, error) {
		var rule TaxRuleEntity
		result := tx.Model(&TaxRuleEntity{}).Where("project_id = ? AND site_id = ? AND id = ?", project, site, id).Limit(1).Find(&rule)
		if result.Error != nil || result.RowsAffected == 0 {
			return nil, result.Error
		}
		return &rule, nil
	})
}

func (m *OrderModel) CreateTaxRuleTx(ctx context.Context, tx *gorm.DB, row *TaxRuleEntity) error {
	return tx.WithContext(ctx).Model(&TaxRuleEntity{}).Create(row).Error
}
func (m *OrderModel) ReplaceTaxRuleTx(ctx context.Context, tx *gorm.DB, row *TaxRuleEntity) error {
	return tx.WithContext(ctx).Model(&TaxRuleEntity{}).Where("project_id = ? AND id = ?", row.ProjectID, row.ID).Select("name", "country", "province", "rate_ppm", "prices_include_tax", "tax_shipping", "enabled", "update_by", "update_time").Updates(row).Error
}
func (m *OrderModel) DeleteTaxRuleTx(ctx context.Context, tx *gorm.DB, project, id string) error {
	return tx.WithContext(ctx).Model(&TaxRuleEntity{}).Where("project_id = ? AND id = ?", project, id).Delete(&TaxRuleEntity{}).Error
}

type TaxRefundEntity struct {
	ID                      string `gorm:"primaryKey"`
	ProjectID               string
	OrderID                 uint64
	SourceRef               string
	RefundAmount, TaxAmount int64
	CreateTime              time.Time
}

func (TaxRefundEntity) TableName() string { return "order_tax_refunds" }
func (m *OrderModel) TaxRefundTotalsTx(ctx context.Context, tx *gorm.DB, project string, id uint64) (refund, tax int64, err error) {
	var row struct{ RefundAmount, TaxAmount int64 }
	err = tx.WithContext(ctx).Model(&TaxRefundEntity{}).Select("COALESCE(SUM(refund_amount),0) AS refund_amount,COALESCE(SUM(tax_amount),0) AS tax_amount").Where("project_id = ? AND order_id = ?", project, id).Scan(&row).Error
	return row.RefundAmount, row.TaxAmount, err
}
func (m *OrderModel) CreateTaxRefundTx(ctx context.Context, tx *gorm.DB, row *TaxRefundEntity) error {
	return tx.WithContext(ctx).Model(&TaxRefundEntity{}).Create(row).Error
}

func (m *OrderModel) ReturnTaxByNumberTx(ctx context.Context, tx *gorm.DB, project string, order uint64, number string) (tax int64, found bool, err error) {
	var rows []ReturnEntity
	err = tx.WithContext(ctx).Model(&ReturnEntity{}).Select("id,tax_refund_amount").Where("project_id = ? AND order_id = ? AND return_no = ?", project, order, number).Limit(1).Find(&rows).Error
	if len(rows) == 1 && rows[0].TaxRefundAmount >= 0 {
		return rows[0].TaxRefundAmount, true, err
	}
	return 0, false, err
}

func (m *OrderModel) TaxRefunded(ctx context.Context, project string, id uint64) (amount int64, err error) {
	err = rls.InProjectScope(ctx, m.db, project, func(tx *gorm.DB) error { _, amount, err = m.TaxRefundTotalsTx(ctx, tx, project, id); return err })
	return
}
