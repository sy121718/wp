package productmodel

import (
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (m *Model) ListVariantsForUpdateTx(ctx context.Context, tx *gorm.DB, productID string) (rows []*VariantEntity, err error) {
	err = tx.WithContext(ctx).Where("product_id = ?", productID).Order("id ASC").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}

// ListVariantsByProductIDsForUpdateTx 一次锁读多个商品的变体（批量删除/改状态时避免逐商品查询）。
func (m *Model) ListVariantsByProductIDsForUpdateTx(ctx context.Context, tx *gorm.DB, productIDs []string) (rows []*VariantEntity, err error) {
	if tx == nil || len(productIDs) == 0 {
		return nil, nil
	}
	err = tx.WithContext(ctx).Where("product_id IN ?", productIDs).Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}

func (m *Model) ListAttributesByIDsForShareTx(ctx context.Context, tx *gorm.DB, ids []string, projectID string) (rows []*ProductAttributeEntity, err error) {
	if len(ids) == 0 {
		return []*ProductAttributeEntity{}, nil
	}
	err = tx.WithContext(ctx).Where("project_id = ? AND id IN ?", projectID, ids).Order("id ASC").Clauses(clause.Locking{Strength: "SHARE"}).Find(&rows).Error
	return rows, err
}
