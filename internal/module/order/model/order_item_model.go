package model

import (
	"context"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
)

type OrderItemEntity struct {
	ID           uint64 `gorm:"column:id;primaryKey"`
	OrderID      uint64 `gorm:"column:order_id"`
	ProductID    string `gorm:"column:product_id"`
	VariantID    string `gorm:"column:variant_id"`
	ProductName  string `gorm:"column:product_name"`
	VariantLabel string `gorm:"column:variant_label"`
	SKU          string `gorm:"column:sku"`
	UnitPrice    int64  `gorm:"column:unit_price"`
	Quantity     int    `gorm:"column:quantity"`
	LineSubtotal int64  `gorm:"column:line_subtotal"`
	LineDiscount int64  `gorm:"column:line_discount"`
	LineTax      int64  `gorm:"column:line_tax"`
	LineTotal    int64  `gorm:"column:line_total"`

	CategorySnapshot json.RawMessage `gorm:"column:category_snapshot;type:jsonb;not null"`
	BrandSnapshot    string          `gorm:"column:brand_snapshot;not null"`
	ImageURL         string          `gorm:"column:image_url;not null"`
	ParentItemID     *uint64         `gorm:"column:parent_item_id"`
	IsBundle         bool            `gorm:"column:is_bundle;not null"`
	SKULines         json.RawMessage `gorm:"column:sku_lines;type:jsonb;not null"`

	CreateTime time.Time `gorm:"column:create_time"`
}

func (OrderItemEntity) TableName() string { return "order_items" }

// BeforeCreate 补齐快照类 NOT NULL 默认值（调用方没填时给空快照）。
func (e *OrderItemEntity) BeforeCreate(tx *gorm.DB) error {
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
	return m.db.WithContext(ctx).Transaction(fn)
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
