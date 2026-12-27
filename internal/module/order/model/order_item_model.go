package model

import (
	"context"
	"go_wp/pkg/database"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

type OrderItemEntity struct {
	TaxSnapshot        json.RawMessage `gorm:"column:tax_snapshot"`
	MembershipDiscount int64           `gorm:"column:membership_discount"`
	RuleDiscount       int64           `gorm:"column:rule_discount"`
	DiscountSnapshot   json.RawMessage `gorm:"column:discount_snapshot"`
	CouponDiscount     int64           `gorm:"column:coupon_discount"`
	CouponSnapshot     json.RawMessage `gorm:"column:coupon_snapshot"`
	PurchaseSnapshot   json.RawMessage `gorm:"column:purchase_snapshot"`
	ID                 uint64          `gorm:"column:id;primaryKey"`
	OrderID            uint64          `gorm:"column:order_id"`
	ProductID          string          `gorm:"column:product_id"`
	VariantID          string          `gorm:"column:variant_id"`
	ProductName        string          `gorm:"column:product_name"`
	VariantLabel       string          `gorm:"column:variant_label"`
	SKU                string          `gorm:"column:sku"`
	UnitPrice          int64           `gorm:"column:unit_price"`
	Quantity           int             `gorm:"column:quantity"`
	LineSubtotal       int64           `gorm:"column:line_subtotal"`
	LineDiscount       int64           `gorm:"column:line_discount"`
	LineTax            int64           `gorm:"column:line_tax"`
	LineTotal          int64           `gorm:"column:line_total"`

	CategorySnapshot   json.RawMessage `gorm:"column:category_snapshot;type:jsonb;not null"`
	BrandSnapshot      string          `gorm:"column:brand_snapshot;not null"`
	ImageURL           string          `gorm:"column:image_url;not null"`
	ParentItemID       *uint64         `gorm:"column:parent_item_id"`
	IsBundle           bool            `gorm:"column:is_bundle;not null"`
	SKULines           json.RawMessage `gorm:"column:sku_lines;type:jsonb;not null"`
	IsReship           bool            `gorm:"column:is_reship;not null;default:false"`
	ReshipSourceItemID *uint64         `gorm:"column:reship_source_item_id"`

	CreateTime time.Time `gorm:"column:create_time"`
}

func (OrderItemEntity) TableName() string { return "order_items" }

// BeforeCreate 补齐快照类 NOT NULL 默认值（调用方没填时给空快照）。
func (e *OrderItemEntity) BeforeCreate(tx *gorm.DB) error {
	if len(e.TaxSnapshot) == 0 {
		e.TaxSnapshot = json.RawMessage("{}")
	}
	if len(e.DiscountSnapshot) == 0 {
		e.DiscountSnapshot = json.RawMessage("{}")
	}
	if len(e.CouponSnapshot) == 0 {
		e.CouponSnapshot = json.RawMessage("{}")
	}
	if len(e.PurchaseSnapshot) == 0 {
		e.PurchaseSnapshot = json.RawMessage("{}")
	}
	if len(e.CategorySnapshot) == 0 {
		e.CategorySnapshot = json.RawMessage("[]")
	}
	if len(e.SKULines) == 0 {
		e.SKULines = json.RawMessage("[]")
	}
	return nil
}

type OrderItemModel struct{ db *gorm.DB }

func NewOrderItemModel(db *gorm.DB) *OrderItemModel { return &OrderItemModel{db: db} }

func (m *OrderItemModel) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&OrderItemEntity{})
}

func (m *OrderItemModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *OrderItemModel) CreateBatchTx(ctx context.Context, tx *gorm.DB, items []*OrderItemEntity) (err error) {
	if len(items) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Model(&OrderItemEntity{}).Create(&items).Error
}

func (m *OrderItemModel) CreateBatch(ctx context.Context, items []*OrderItemEntity) (err error) {
	if len(items) == 0 {
		return nil
	}
	return m.DB(ctx).Create(&items).Error
}

func (m *OrderItemModel) ListByOrderID(ctx context.Context, orderID uint64) (list []*OrderItemEntity, err error) {
	err = m.DB(ctx).Where("order_id = ?", orderID).Order("id ASC").Find(&list).Error
	return list, err
}

func (m *OrderItemModel) ListByOrderIDTx(ctx context.Context, tx *gorm.DB, orderID uint64) (list []*OrderItemEntity, err error) {
	err = tx.WithContext(ctx).Model(&OrderItemEntity{}).
		Where("order_id = ?", orderID).Order("id ASC").Find(&list).Error
	return list, err
}

// ListByOrderIDs 按订单 ID 列表批量读取订单行，供概览批量估算利润使用。
func (m *OrderItemModel) ListByOrderIDs(ctx context.Context, orderIDs []uint64) (list []*OrderItemEntity, err error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	err = m.DB(ctx).Where("order_id IN ?", orderIDs).Order("order_id ASC, id ASC").Find(&list).Error
	return list, err
}

// WorkbenchItemRow 是工作台所需的商品快照投影。
type WorkbenchItemRow struct {
	ParentItemID *uint64
	ID           uint64
	OrderID      uint64
	ProductName  string
	SKU          string
	Quantity     int
}

// WorkbenchItems 读取指定工程内订单的商品快照。
func (m *OrderItemModel) WorkbenchItems(ctx context.Context, projectID string, ids []uint64) ([]WorkbenchItemRow, error) {
	var rows []WorkbenchItemRow
	if len(ids) == 0 {
		return rows, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Table(OrderItemEntity{}.TableName()+" AS i").
			Joins("JOIN "+OrderEntity{}.TableName()+" AS o ON o.id = i.order_id").
			Where("o.project_id = ? AND i.order_id IN ?", projectID, ids).
			Select("i.id, i.order_id, i.product_name, i.sku, i.quantity, i.parent_item_id").Order("i.id").Scan(&rows).Error
	})
	return rows, err
}

// SKULine 是订单行冻结的 SKU 构成一项。
type SKULine struct {
	SKUCode string `json:"sku_code"`
	Qty     int    `json:"qty"`
}

// DecodeSKULines 解析订单行冻结的 SKU 构成。
func DecodeSKULines(raw json.RawMessage) []SKULine {
	if len(raw) == 0 {
		return nil
	}
	var out []SKULine
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	kept := out[:0]
	for _, l := range out {
		if l.SKUCode == "" || l.Qty < 1 {
			continue
		}
		kept = append(kept, l)
	}
	return kept
}

// EncodeSKULines 编码 SKU 构成。
func EncodeSKULines(lines []SKULine) json.RawMessage {
	if len(lines) == 0 {
		return json.RawMessage("[]")
	}
	b, err := json.Marshal(lines)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}

// UpdateFieldsTx 在事务内按需更新订单行字段（换品同步展示名用）。
func (m *OrderItemModel) UpdateFieldsTx(ctx context.Context, tx *gorm.DB, id uint64, fields map[string]any) error {
	return tx.WithContext(ctx).Model(&OrderItemEntity{}).Where("id = ?", id).Updates(fields).Error
}

// DeleteByIDsTx 在事务内按订单与行 ID 批量删除完全未出库的订单行。
func (m *OrderItemModel) DeleteByIDsTx(ctx context.Context, tx *gorm.DB, orderID uint64, ids []uint64) error {
	if orderID == 0 || len(ids) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Where("order_id = ? AND id IN ?", orderID, ids).Delete(&OrderItemEntity{}).Error
}

// SettledProductRank 按冻结订单的顶层商品快照汇总商品，不展开套装子件。
func (m *OrderItemModel) SettledProductRank(ctx context.Context, projectID, status string, from, to time.Time, limit int) ([]ProductSalesRow, error) {
	var rows []ProductSalesRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return settledOrders(tx, projectID, status, from, to).
			Joins("JOIN " + OrderItemEntity{}.TableName() + " AS i ON i.order_id = o.id").Where("i.parent_item_id IS NULL").
			Select("i.product_id, MAX(i.product_name) AS product_name, SUM(i.quantity) AS units, SUM(i.line_total) AS sales").
			Group("i.product_id").Order("sales DESC, i.product_id").Limit(limit).Scan(&rows).Error
	})
	return rows, err
}
