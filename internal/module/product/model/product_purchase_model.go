package productmodel

import (
	"context"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type PurchaseRuleEntity struct {
	ID              string          `gorm:"column:id;primaryKey"`
	ProjectID       string          `gorm:"column:project_id"`
	ProductID       string          `gorm:"column:product_id"`
	VariantID       *string         `gorm:"column:variant_id"`
	MinimumQuantity int             `gorm:"column:minimum_quantity"`
	Kind            string          `gorm:"column:kind"`
	Tiers           json.RawMessage `gorm:"column:tiers"`
	CreateTime      time.Time       `gorm:"column:create_time"`
	UpdateTime      time.Time       `gorm:"column:update_time"`
}

func (PurchaseRuleEntity) TableName() string { return "product_purchase_rules" }

type PurchaseReads struct {
	Pricing bool
	Bundles bool
}

// PurchaseDataTx 批量锁读本次父/子变体、商品、选择条目与规则；规则编辑也锁商品以覆盖无规则行的插入竞争。
func (m *Model) PurchaseDataTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string, reads PurchaseReads) (variants []*PurchaseVariantRow, products []*ProductEntity, items []*BundleItemEntity, rules []*PurchaseRuleEntity, err error) {
	if len(ids) == 0 {
		return
	}
	err = tx.WithContext(ctx).Table("product_variants AS v").Select("v.id,v.product_id,v.sku_code,v.price::text AS price_text,v.option_values,v.enabled,v.sku_lines,v.stock_limit,v.image").Joins("JOIN products AS p ON p.id=v.product_id").Where("p.project_id=? AND v.id IN ?", projectID, ids).Order("p.id,v.id").Clauses(clause.Locking{Strength: "SHARE"}).Find(&variants).Error
	if err != nil {
		return
	}
	productIDs := make([]string, 0, len(variants))
	for _, v := range variants {
		productIDs = append(productIDs, v.ProductID)
	}
	if len(productIDs) == 0 {
		return
	}
	if err = productRows(ctx, tx).Where("project_id=? AND id IN ?", projectID, productIDs).Order("id").Clauses(clause.Locking{Strength: "SHARE"}).Find(&products).Error; err != nil {
		return
	}
	if reads.Bundles {
		if err = tx.WithContext(ctx).Where("project_id=? AND bundle_product_id IN ?", projectID, productIDs).Order("bundle_product_id,sort,id").Clauses(clause.Locking{Strength: "SHARE"}).Find(&items).Error; err != nil {
			return
		}
	}
	if !reads.Pricing {
		return
	}
	err = tx.WithContext(ctx).Where("project_id=? AND product_id IN ?", projectID, productIDs).Order("product_id,id").Clauses(clause.Locking{Strength: "SHARE"}).Find(&rules).Error
	return
}
func (m *Model) PurchaseRulesTx(ctx context.Context, tx *gorm.DB, projectID, productID string) (rows []*PurchaseRuleEntity, err error) {
	err = tx.WithContext(ctx).Where("project_id=? AND product_id=?", projectID, productID).Order("variant_id NULLS FIRST").Find(&rows).Error
	return
}
func (m *Model) SavePurchaseRuleTx(ctx context.Context, tx *gorm.DB, row *PurchaseRuleEntity) error {
	return tx.WithContext(ctx).Save(row).Error
}
func (m *Model) DeletePurchaseRuleTx(ctx context.Context, tx *gorm.DB, projectID, id string) error {
	return tx.WithContext(ctx).Where("project_id=? AND id=?", projectID, id).Delete(&PurchaseRuleEntity{}).Error
}

// PurchaseVariantRow 保留 numeric 的十进制原文，交易报价不经 float64。
type PurchaseVariantRow struct {
	ID           string          `gorm:"column:id"`
	ProductID    string          `gorm:"column:product_id"`
	SKUCode      string          `gorm:"column:sku_code"`
	PriceText    string          `gorm:"column:price_text"`
	OptionValues json.RawMessage `gorm:"column:option_values"`
	Enabled      bool            `gorm:"column:enabled"`
	SKULines     json.RawMessage `gorm:"column:sku_lines"`
	StockLimit   *int            `gorm:"column:stock_limit"`
	Image        string          `gorm:"column:image"`
}

func (m *Model) PurchaseConfigurationTx(ctx context.Context, tx *gorm.DB, projectID, productID string, reads PurchaseReads) (variants []*PurchaseVariantRow, products []*ProductEntity, items []*BundleItemEntity, rules []*PurchaseRuleEntity, err error) {
	var parent ProductEntity
	if err = tx.WithContext(ctx).Select("id").Where("project_id=? AND id=?", projectID, productID).Clauses(clause.Locking{Strength: "SHARE"}).First(&parent).Error; err != nil {
		return
	}
	var configured []*BundleItemEntity
	if reads.Bundles {
		if err = tx.WithContext(ctx).Where("project_id=? AND bundle_product_id=?", projectID, productID).Order("sort,id").Find(&configured).Error; err != nil {
			return
		}
	}
	productIDs := []string{productID}
	for _, i := range configured {
		productIDs = append(productIDs, i.ItemProductID)
	}
	var ids []string
	if err = tx.WithContext(ctx).Table("product_variants AS v").Joins("JOIN products AS p ON p.id=v.product_id").Where("p.project_id=? AND v.product_id IN ?", projectID, productIDs).Order("v.sort,v.id").Pluck("v.id", &ids).Error; err != nil {
		return
	}
	return m.PurchaseDataTx(ctx, tx, projectID, ids, reads)
}

func (m *Model) UpdateBundleItemRuleTx(ctx context.Context, tx *gorm.DB, row *BundleItemEntity) error {
	return tx.WithContext(ctx).Model(&BundleItemEntity{}).Where("project_id=? AND bundle_product_id=? AND id=?", row.ProjectID, row.BundleProductID, row.ID).Updates(map[string]any{"min_qty": row.MinQty, "max_qty": row.MaxQty, "default_qty": row.DefaultQty, "optional": row.Optional, "extra_price_cents": row.ExtraPriceCents, "allowed_variant_ids": row.AllowedVariantIDs, "default_variant_id": row.DefaultVariantID, "update_time": row.UpdatedAt}).Error
}

// PurchasePriceTexts 只读交易基准价，保留数据库 numeric 的十进制原文。
func (m *Model) PurchasePriceTexts(ctx context.Context, projectID string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	var rows []PurchaseVariantRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("product_variants AS v").Select("v.id,v.price::text AS price_text").Joins("JOIN products AS p ON p.id=v.product_id").Where("p.project_id=? AND v.id IN ?", projectID, ids).Scan(&rows).Error
	})
	for _, row := range rows {
		out[row.ID] = row.PriceText
	}
	return out, err
}
