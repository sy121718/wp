package purchasemodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// PurchaseReturnEntity 是 inventory_purchase_returns 的一行（完成后冻结）。
type PurchaseReturnEntity struct {
	ID            string     `gorm:"column:id;primaryKey"`
	ProjectID     string     `gorm:"column:project_id;not null"`
	ReturnNo      string     `gorm:"column:return_no;not null"`
	SourceID      string     `gorm:"column:source_id;not null"`
	OrderID       *string    `gorm:"column:order_id"`
	WarehouseID   string     `gorm:"column:warehouse_id;not null"`
	Currency      string     `gorm:"column:currency;not null"`
	FXRate        *float64   `gorm:"column:fx_rate"`
	FXRateID      *int64     `gorm:"column:fx_rate_id"`
	BaseTotal     float64    `gorm:"column:base_total;not null"`
	Reason        string     `gorm:"column:reason;not null"`
	AttachmentIDs string     `gorm:"column:attachment_ids;not null"`
	OperatorID    string     `gorm:"column:operator_id;not null"`
	OperatorName  string     `gorm:"column:operator_name;not null"`
	FrozenAt      *time.Time `gorm:"column:frozen_at"`
	CreateTime    time.Time  `gorm:"column:create_time;not null"`
}

func (PurchaseReturnEntity) TableName() string { return "inventory_purchase_returns" }

type PurchaseReturnItemEntity struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ReturnID      string    `gorm:"column:return_id;not null"`
	ProjectID     string    `gorm:"column:project_id;not null"`
	ReceiptItemID *string   `gorm:"column:receipt_item_id"`
	SKUCode       string    `gorm:"column:sku_code;not null"`
	Quantity      int       `gorm:"column:quantity;not null"`
	UnitCost      *float64  `gorm:"column:unit_cost"`
	BaseAmount    float64   `gorm:"column:base_amount;not null"`
	CreateTime    time.Time `gorm:"column:create_time;not null"`
}

func (PurchaseReturnItemEntity) TableName() string { return "inventory_purchase_return_items" }

func (m *Model) InsertPurchaseReturnTx(ctx context.Context, tx *gorm.DB, e *PurchaseReturnEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

// ListReturnsByOrder 列出某采购单的退货单（详情页「附件与退货」页签用）。
func (m *Model) ListReturnsByOrder(ctx context.Context, projectID, orderID string) (
	list []*PurchaseReturnEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseReturnEntity{}).
			Where("project_id = ? AND order_id = ?", projectID, orderID).
			Order("create_time DESC, id DESC").Find(&list).Error
	})
	return list, err
}

func (m *Model) InsertPurchaseReturnItemsTx(ctx context.Context, tx *gorm.DB, rows []*PurchaseReturnItemEntity) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&rows).Error
}
