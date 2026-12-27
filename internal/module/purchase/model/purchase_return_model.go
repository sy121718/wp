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
	SourceBatchID *string   `gorm:"column:source_batch_id"`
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

// GetPurchaseReturn 按主键读取工程内的一张采购退货单。
func (m *Model) GetPurchaseReturn(ctx context.Context, projectID, returnID string) (*PurchaseReturnEntity, error) {
	e := &PurchaseReturnEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseReturnEntity{}).
			Where("project_id = ? AND id = ?", projectID, returnID).First(e).Error
	})
	return e, err
}

// ListPurchaseReturnItems 列出某张退货单的全部退货行明细。
func (m *Model) ListPurchaseReturnItems(ctx context.Context, projectID, returnID string) ([]*PurchaseReturnItemEntity, error) {
	var list []*PurchaseReturnItemEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseReturnItemEntity{}).
			Where("project_id = ? AND return_id = ?", projectID, returnID).
			Order("create_time ASC, id ASC").Find(&list).Error
	})
	return list, err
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

// ReturnReceiptLine 保留实际收货仓、原收货行、批次与每次收货的冻结成本。
type ReturnReceiptLine struct {
	ID           string   `gorm:"column:id"`
	WarehouseID  string   `gorm:"column:warehouse_id"`
	SKUCode      string   `gorm:"column:sku_code"`
	Quantity     int      `gorm:"column:quantity"`
	BaseUnitCost *float64 `gorm:"column:base_unit_cost"`
	BatchID      *string  `gorm:"column:batch_id"`
}

func (m *Model) ReturnReceiptLinesTx(ctx context.Context, tx *gorm.DB, projectID, orderID, status string) ([]ReturnReceiptLine, error) {
	var rows []ReturnReceiptLine
	err := tx.WithContext(ctx).Table("inventory_purchase_receipt_items AS i").
		Select("i.id, r.warehouse_id, i.sku_code, i.quantity, i.base_unit_cost, i.batch_id").
		Joins("JOIN inventory_purchase_receipts AS r ON r.id = i.receipt_id AND r.project_id = i.project_id").
		Where("r.order_id = ? AND r.project_id = ? AND r.status = ?", orderID, projectID, status).
		Order("i.create_time ASC, i.id ASC").Scan(&rows).Error
	return rows, err
}

type ReturnedQuantity struct {
	WarehouseID string
	SKUCode     string `gorm:"column:sku_code"`
	Quantity    int
}

func (m *Model) SumReturnedQtyByOrderTx(ctx context.Context, tx *gorm.DB, projectID, orderID string) ([]ReturnedQuantity, error) {
	var rows []ReturnedQuantity
	err := tx.WithContext(ctx).Table("inventory_purchase_return_items AS i").
		Select("r.warehouse_id, i.sku_code, SUM(i.quantity) AS quantity").
		Joins("JOIN inventory_purchase_returns AS r ON r.id = i.return_id AND r.project_id = i.project_id").
		Where("r.order_id = ? AND r.project_id = ?", orderID, projectID).
		Group("r.warehouse_id, i.sku_code").Scan(&rows).Error
	return rows, err
}

// ReturnCreditByOrder 按关联采购单汇总已冻结退货的主币种金额，供冲减应付余额与账龄。
func (m *Model) ReturnCreditByOrder(ctx context.Context, projectID string) (map[string]float64, error) {
	type creditRow struct {
		OrderID   string  `gorm:"column:order_id"`
		BaseTotal float64 `gorm:"column:base_total"`
	}
	var rows []creditRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_purchase_returns").
			Select("order_id::text AS order_id, COALESCE(SUM(base_total), 0) AS base_total").
			Where("project_id = ? AND order_id IS NOT NULL", projectID).
			Group("order_id").Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(rows))
	for _, r := range rows {
		if r.OrderID != "" && r.BaseTotal > 0 {
			out[r.OrderID] = r.BaseTotal
		}
	}
	return out, nil
}
