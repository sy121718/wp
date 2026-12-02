package purchasemodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// BillEntity 是 inventory_purchase_bills 的一行（记账即冻结）。
type BillEntity struct {
	ID            string     `gorm:"column:id;primaryKey"`
	ProjectID     string     `gorm:"column:project_id;not null"`
	BillNo        string     `gorm:"column:bill_no;not null"`
	SourceID      string     `gorm:"column:source_id;not null"`
	Currency      string     `gorm:"column:currency;not null"`
	Amount        float64    `gorm:"column:amount;not null"`
	FXRate        *float64   `gorm:"column:fx_rate"`
	FXRateID      *int64     `gorm:"column:fx_rate_id"`
	BaseAmount    float64    `gorm:"column:base_amount;not null"`
	BookedAt      time.Time  `gorm:"column:booked_at;not null"`
	DueAt         *time.Time `gorm:"column:due_at"`
	OrderIDs      string     `gorm:"column:order_ids;not null"`
	AttachmentIDs string     `gorm:"column:attachment_ids;not null"`
	ReversalOf    *string    `gorm:"column:reversal_of"`
	IsReversal    bool       `gorm:"column:is_reversal;not null"`
	Remark        string     `gorm:"column:remark;not null"`
	OperatorID    string     `gorm:"column:operator_id;not null"`
	OperatorName  string     `gorm:"column:operator_name;not null"`
	FrozenAt      *time.Time `gorm:"column:frozen_at"`
	CreateTime    time.Time  `gorm:"column:create_time;not null"`
}

func (BillEntity) TableName() string { return "inventory_purchase_bills" }

// PaymentEntity 是 inventory_purchase_payments 的一行（记账即冻结）。
type PaymentEntity struct {
	ID            string     `gorm:"column:id;primaryKey"`
	ProjectID     string     `gorm:"column:project_id;not null"`
	PaymentNo     string     `gorm:"column:payment_no;not null"`
	SourceID      string     `gorm:"column:source_id;not null"`
	BillID        *string    `gorm:"column:bill_id"`
	OrderIDs      string     `gorm:"column:order_ids;not null"`
	Currency      string     `gorm:"column:currency;not null"`
	Amount        float64    `gorm:"column:amount;not null"`
	FXRate        *float64   `gorm:"column:fx_rate"`
	FXRateID      *int64     `gorm:"column:fx_rate_id"`
	BaseAmount    float64    `gorm:"column:base_amount;not null"`
	FXDiffBase    float64    `gorm:"column:fx_diff_base;not null"`
	Method        string     `gorm:"column:method;not null"`
	PaidAt        time.Time  `gorm:"column:paid_at;not null"`
	AttachmentIDs string     `gorm:"column:attachment_ids;not null"`
	ReversalOf    *string    `gorm:"column:reversal_of"`
	IsReversal    bool       `gorm:"column:is_reversal;not null"`
	Remark        string     `gorm:"column:remark;not null"`
	OperatorID    string     `gorm:"column:operator_id;not null"`
	OperatorName  string     `gorm:"column:operator_name;not null"`
	FrozenAt      *time.Time `gorm:"column:frozen_at"`
	CreateTime    time.Time  `gorm:"column:create_time;not null"`
}

func (PaymentEntity) TableName() string { return "inventory_purchase_payments" }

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

func (m *Model) InsertBillTx(ctx context.Context, tx *gorm.DB, e *BillEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListBills(ctx context.Context, projectID string, limit, offset int) ([]*BillEntity, error) {
	out := make([]*BillEntity, 0, limit)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).
			Where("project_id = ?", projectID).Order("booked_at DESC").Limit(limit).Offset(offset).Find(&out).Error
	})
	return out, err
}

func (m *Model) InsertPaymentTx(ctx context.Context, tx *gorm.DB, e *PaymentEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) ListPayments(ctx context.Context, projectID string, limit, offset int) ([]*PaymentEntity, error) {
	out := make([]*PaymentEntity, 0, limit)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PaymentEntity{}).
			Where("project_id = ?", projectID).Order("paid_at DESC").Limit(limit).Offset(offset).Find(&out).Error
	})
	return out, err
}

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

func (m *Model) GetBill(ctx context.Context, id, projectID string) (*BillEntity, error) {
	e := &BillEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&BillEntity{}).Where("id = ?", id).First(e).Error
	})
	return e, err
}

// InTransitRow 是某 SKU 的采购在途量（订购未到）。
type InTransitRow struct {
	SKUCode string `gorm:"column:sku_code"`
	Pending int    `gorm:"column:pending"`
}

func (m *Model) ListInTransitBySKU(ctx context.Context, projectID string, skuCodes []string) ([]InTransitRow, error) {
	if len(skuCodes) == 0 {
		return nil, nil
	}
	codes := make([]string, 0, len(skuCodes))
	for _, c := range skuCodes {
		codes = append(codes, strings.ToUpper(c))
	}
	var out []InTransitRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_purchase_order_lines AS l").
			Select("l.sku_code, SUM(l.quantity - l.received_quantity) AS pending").
			Joins("JOIN inventory_purchase_orders AS o ON o.id = l.order_id").
			Where("l.project_id = ? AND o.status IN ('ordered','partial') AND l.quantity > l.received_quantity", projectID).
			Where("upper(l.sku_code) IN ?", codes).
			Group("l.sku_code").Scan(&out).Error
	})
	return out, err
}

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

func (m *Model) InsertPurchaseReturnItemsTx(ctx context.Context, tx *gorm.DB, rows []*PurchaseReturnItemEntity) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

// ListOrdersInRange 列出区间内创建的采购单（采购概览用）。
func (m *Model) ListOrdersInRange(ctx context.Context, projectID string, from, to time.Time) (
	[]*PurchaseOrderEntity, error) {
	out := make([]*PurchaseOrderEntity, 0, 64)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
			Where("project_id = ? AND create_time >= ? AND create_time < ?", projectID, from, to).
			Find(&out).Error
	})
	return out, err
}

// SourceNames 返回供应商 id → 名称。
func (m *Model) SourceNames(ctx context.Context, projectID string) (map[string]string, error) {
	var rows []struct {
		ID   string `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_sources").
			Select("id, name").Where("project_id = ?", projectID).Scan(&rows).Error
	})
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, err
}

// SKUPriceRow 是某 SKU 的近期采购价波动。
type SKUPriceRow struct {
	SKUCode   string  `gorm:"column:sku_code"`
	MinPrice  float64 `gorm:"column:min_price"`
	MaxPrice  float64 `gorm:"column:max_price"`
	LastPrice float64 `gorm:"column:last_price"`
}

func (m *Model) SKUPriceSpread(ctx context.Context, projectID string, from, to time.Time) ([]SKUPriceRow, error) {
	var out []SKUPriceRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_purchase_order_lines AS l").
			Select(`upper(l.sku_code) AS sku_code, MIN(l.unit_price) AS min_price,
				MAX(l.unit_price) AS max_price,
				(ARRAY_AGG(l.unit_price ORDER BY l.create_time DESC))[1] AS last_price`).
			Joins("JOIN inventory_purchase_orders AS o ON o.id = l.order_id").
			Where("l.project_id = ? AND o.create_time >= ? AND o.create_time < ?", projectID, from, to).
			Group("upper(l.sku_code)").Order("sku_code ASC").Limit(20).Scan(&out).Error
	})
	return out, err
}
