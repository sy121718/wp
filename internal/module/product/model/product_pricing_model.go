package productmodel

import (
	"context"
	json "go_wp/pkg/jsonx"
	"time"

	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

type PriceAdjustmentEntity struct {
	ID string `gorm:"column:id;primaryKey"`

	ProjectID string `gorm:"column:project_id;not null"`

	RuleType string `gorm:"column:rule_type;not null"`

	RuleParams json.RawMessage `gorm:"column:rule_params;type:jsonb;not null"`

	Rounding string `gorm:"column:rounding;not null"`

	Scope string `gorm:"column:scope;not null"`

	TargetID *string `gorm:"column:target_id"`

	Filter json.RawMessage `gorm:"column:filter;type:jsonb;not null"`

	VariantCount int    `gorm:"column:variant_count;not null"`
	ChangedCount int    `gorm:"column:changed_count;not null"`
	Note         string `gorm:"column:note;not null"`

	OperatorID string    `gorm:"column:operator_id;not null"`
	CreatedAt  time.Time `gorm:"column:create_time;not null"`
}

func (PriceAdjustmentEntity) TableName() string { return "product_price_adjustments" }

type PriceAdjustmentItemEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	AdjustmentID string    `gorm:"column:adjustment_id;not null"`
	ProductID    string    `gorm:"column:product_id;not null"`
	VariantID    string    `gorm:"column:variant_id;not null"`
	SKUCode      string    `gorm:"column:sku_code;not null"`
	OldPrice     float64   `gorm:"column:old_price;not null"`
	NewPrice     float64   `gorm:"column:new_price;not null"`
	CreatedAt    time.Time `gorm:"column:create_time;not null"`
}

func (PriceAdjustmentItemEntity) TableName() string { return "product_price_adjustment_items" }

type PricingFilter struct {
	ProjectID  string
	Status     string
	Keyword    string
	CategoryID string
	BrandID    string
	TagID      string
}

func (m *Model) CreateAdjustmentWithItemsTx(tx *gorm.DB, e *PriceAdjustmentEntity, items []*PriceAdjustmentItemEntity) (err error) {

	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	if err = tx.Create(e).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	return tx.CreateInBatches(items, 200).Error
}

func (m *Model) GetAdjustment(ctx context.Context, id, projectID string) (e *PriceAdjustmentEntity, err error) {
	e = &PriceAdjustmentEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PriceAdjustmentEntity{}).Where("id = ?", id).First(e).Error
	})
	return e, err
}

// ProductAdjustmentRow 是「某个商品的调价记录」一行：明细 + 所属调整单的规则与备注。
type ProductAdjustmentRow struct {
	AdjustmentID string    `gorm:"column:adjustment_id"`
	RuleType     string    `gorm:"column:rule_type"`
	Rounding     string    `gorm:"column:rounding"`
	Note         string    `gorm:"column:note"`
	OperatorID   string    `gorm:"column:operator_id"`
	CreatedAt    time.Time `gorm:"column:create_time"`
	SKUCode      string    `gorm:"column:sku_code"`
	OldPrice     float64   `gorm:"column:old_price"`
	NewPrice     float64   `gorm:"column:new_price"`
}

// ListProductAdjustmentItems 按商品查调价明细：明细表在本模块内，直接 JOIN 调整单取规则与备注，
// 避免先按工程捞全部调整单再本地过滤（大表会随调价历史线性变慢）。
func (m *Model) ListProductAdjustmentItems(ctx context.Context, projectID, productID string, limit int) (list []*ProductAdjustmentRow, err error) {
	if strings.TrimSpace(productID) == "" {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Table("product_price_adjustment_items AS i").
			Select("i.adjustment_id, a.rule_type, a.rounding, a.note, a.operator_id, a.create_time, i.sku_code, i.old_price, i.new_price").
			Joins("JOIN product_price_adjustments AS a ON a.id = i.adjustment_id").
			Where("a.project_id = ?", projectID).
			Where("i.product_id = ?", productID).
			Order("a.create_time DESC, i.sku_code ASC")
		if limit > 0 {
			q = q.Limit(limit)
		}
		return q.Find(&list).Error
	})
	return list, err
}

func (m *Model) ListAdjustments(ctx context.Context, projectID string, limit int) (list []*PriceAdjustmentEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&PriceAdjustmentEntity{}).
			Where("project_id = ?", projectID).
			Order("create_time DESC, id DESC")
		if limit > 0 {
			q = q.Limit(limit)
		}
		return q.Find(&list).Error
	})
	return list, err
}

func (m *Model) ListAdjustmentItems(ctx context.Context, adjustmentID, projectID string, limit int) (list []*PriceAdjustmentItemEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&PriceAdjustmentItemEntity{}).
			Where("adjustment_id = ?", adjustmentID).
			Order("create_time ASC, sku_code ASC, id ASC")
		if limit > 0 {
			q = q.Limit(limit)
		}
		return q.Find(&list).Error
	})
	return list, err
}

func (m *Model) ListAdjustmentItemsByAdjustmentIDs(ctx context.Context, adjustmentIDs []string, projectID string) (list []*PriceAdjustmentItemEntity, err error) {
	if len(adjustmentIDs) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		inProject := tx.WithContext(ctx).Model(&PriceAdjustmentEntity{}).
			Select("id").Where("project_id = ?", projectID).Where("id IN ?", adjustmentIDs)
		return tx.WithContext(ctx).Model(&PriceAdjustmentItemEntity{}).
			Where("adjustment_id IN (?)", inProject).
			Order("adjustment_id ASC, create_time ASC, sku_code ASC, id ASC").
			Find(&list).Error
	})
	return list, err
}

func (m *Model) ListProductsForPricing(ctx context.Context, f PricingFilter) (list []*ProductEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return m.listProductsForPricing(tx, ctx, f, &list)
	})
	return list, err
}

func (m *Model) listProductsForPricing(tx *gorm.DB, ctx context.Context, f PricingFilter, out *[]*ProductEntity) error {
	q := tx.WithContext(ctx).Model(&ProductEntity{}).
		Select("id, project_id, name, slug, status, sort, category_ids, brand_id, tag_ids, create_time")
	if f.ProjectID != "" {
		q = q.Where("project_id = ?", f.ProjectID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Keyword != "" {
		q = q.Where(`name ILIKE ? ESCAPE '\'`, literalKeywordPattern(f.Keyword))
	}
	if f.CategoryID != "" {
		probe, merr := json.Marshal([]string{f.CategoryID})
		if merr != nil {
			return merr
		}
		q = q.Where("category_ids @> ?::jsonb", string(probe))
	}
	if f.TagID != "" {
		probe, merr := json.Marshal([]string{f.TagID})
		if merr != nil {
			return merr
		}
		q = q.Where("tag_ids @> ?::jsonb", string(probe))
	}
	if f.BrandID != "" {
		q = q.Where("brand_id = ?", f.BrandID)
	}
	return q.Order("sort ASC, create_time ASC, id ASC").Find(out).Error
}

func (m *Model) HasVariantPricingHistoryTx(ctx context.Context, tx *gorm.DB, productID string, ids []string) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	var found []string
	err := tx.WithContext(ctx).Model(&PriceAdjustmentItemEntity{}).Where("product_id = ? AND variant_id IN ?", productID, ids).Limit(1).Pluck("id", &found).Error
	return len(found) > 0, err
}

// LockPriceProductsTx 以固定顺序锁住当前工程的目标商品。
func (m *Model) LockPriceProductsTx(ctx context.Context, tx *gorm.DB, project string, skus []string) (rows []*ProductEntity, err error) {
	err = productRows(ctx, tx).Where("project_id = ? AND sku_code IN ?", project, skus).Order("id ASC").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return
}

// UpdateSKUPricesTx 只写价格和修改时间，两张表均须完整命中。
func (m *Model) UpdateSKUPricesTx(ctx context.Context, tx *gorm.DB, project string, items []*PriceAdjustmentItemEntity, now time.Time) error {
	if len(items) == 0 {
		return nil
	}
	products, variants := make([]string, 0, len(items)), make([]string, 0, len(items))
	var productArgs, variantArgs []any
	for _, item := range items {
		products = append(products, item.ProductID)
		variants = append(variants, item.VariantID)
		productArgs = append(productArgs, item.ProductID, item.NewPrice)
		variantArgs = append(variantArgs, item.VariantID, item.NewPrice)
	}
	expr := "CASE id " + strings.Repeat("WHEN ?::uuid THEN ?::numeric ", len(items)) + "END"
	db := tx.WithContext(ctx)
	scope := func() *gorm.DB {
		return db.Model(&ProductEntity{}).Where("project_id = ? AND id IN ?", project, products)
	}
	res := scope().Updates(map[string]any{"default_price": gorm.Expr(expr, productArgs...), "update_time": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != int64(len(items)) {
		return gorm.ErrRecordNotFound
	}
	res = db.Model(&VariantEntity{}).Where("id IN ? AND product_id IN (?)", variants, scope().Select("id")).Updates(map[string]any{"price": gorm.Expr(expr, variantArgs...), "update_time": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != int64(len(items)) {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *Model) CreatePriceHistoryBatchTx(ctx context.Context, tx *gorm.DB, adjustments []*PriceAdjustmentEntity, items []*PriceAdjustmentItemEntity) error {
	if err := tx.WithContext(ctx).CreateInBatches(adjustments, 100).Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).CreateInBatches(items, 100).Error
}
