package productmodel

import (
	"context"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

// BundleItemEntity 是 product_bundle_items 的一行。
type BundleItemEntity struct {
	ID                string          `gorm:"column:id;primaryKey"`
	ProjectID         string          `gorm:"column:project_id;not null"`
	BundleProductID   string          `gorm:"column:bundle_product_id;not null"`
	ItemProductID     string          `gorm:"column:item_product_id;not null"`
	Sort              int             `gorm:"column:sort;not null"`
	MinQty            int             `gorm:"column:min_qty;not null"`
	MaxQty            *int            `gorm:"column:max_qty"`
	ExtraPriceCents   int64           `gorm:"column:extra_price_cents"`
	DefaultQty        int             `gorm:"column:default_qty;not null"`
	Optional          bool            `gorm:"column:optional;not null"`
	AllowedVariantIDs json.RawMessage `gorm:"column:allowed_variant_ids;type:jsonb;not null"`
	DefaultVariantID  *string         `gorm:"column:default_variant_id"`
	CreatedAt         time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt         time.Time       `gorm:"column:update_time;not null"`
}

func (BundleItemEntity) TableName() string { return "product_bundle_items" }

// ListBundleItems 列出套装明细（带条目商品名与类型）。
func (m *Model) ListBundleItems(ctx context.Context, projectID, bundleProductID string) (rows []*BundleItemEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BundleItemEntity{}).
			Where("project_id = ? AND bundle_product_id = ?", projectID, bundleProductID).
			Order("sort ASC, id ASC").Find(&rows).Error
	})
	return rows, err
}

// ReplaceBundleItemsTx 在一个事务里整体替换套装明细。先删后建。
func (m *Model) ReplaceBundleItemsTx(ctx context.Context, tx *gorm.DB, projectID, bundleProductID string, rows []*BundleItemEntity) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Model(&BundleItemEntity{}).
		Where("project_id = ? AND bundle_product_id = ?", projectID, bundleProductID).
		Delete(&BundleItemEntity{}).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

// ItemProductRefsTx 返回被套装引用的商品 id 是否指向套装（用于禁嵌套校验）。
func (m *Model) ProductTypesByNameTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var rows []struct {
		ID   string `gorm:"column:id"`
		Type string `gorm:"column:product_type"`
	}
	if err := tx.WithContext(ctx).Table("products").
		Select("id, product_type AS type").
		Where("project_id = ? AND id IN ?", projectID, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r.Type
	}
	return out, nil
}

// HasBundleReferencesTx 一次判断这批商品是否被任何套装作为明细引用（批量删除护栏）。
func (m *Model) HasBundleReferencesTx(ctx context.Context, tx *gorm.DB, projectID string, itemProductIDs []string) (bool, error) {
	if tx == nil || len(itemProductIDs) == 0 {
		return false, nil
	}
	var count int64
	err := tx.WithContext(ctx).Model(&BundleItemEntity{}).
		Where("project_id = ? AND item_product_id IN ?", projectID, itemProductIDs).
		Limit(1).Count(&count).Error
	return count > 0, err
}

// BundlesReferencingProductTx 返回引用了某商品作为明细的套装 id（删除护栏）。
func (m *Model) BundlesReferencingProductTx(ctx context.Context, tx *gorm.DB, projectID, itemProductID string) (ids []string, err error) {
	err = tx.WithContext(ctx).Model(&BundleItemEntity{}).
		Where("project_id = ? AND item_product_id = ?", projectID, itemProductID).
		Pluck("bundle_product_id", &ids).Error
	return ids, err
}
