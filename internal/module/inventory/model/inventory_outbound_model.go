package inventorymodel

import (
	"context"
	"errors"
	"time"

	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// OutboundOrderEntity 是 inventory_outbound_orders 的一行（仓库出库单）。
type OutboundOrderEntity struct {
	ReservationRef     string          `gorm:"column:reservation_ref"`
	ID                 string          `gorm:"column:id;primaryKey"`
	ProjectID          string          `gorm:"column:project_id;not null"`
	Code               string          `gorm:"column:code;not null"`
	SourceRef          string          `gorm:"column:source_ref;not null"`
	Status             string          `gorm:"column:status;not null"`
	ReceiverName       string          `gorm:"column:receiver_name;not null"`
	ReceiverPhone      string          `gorm:"column:receiver_phone;not null"`
	ReceiverCountry    string          `gorm:"column:receiver_country;not null"`
	ReceiverProvince   string          `gorm:"column:receiver_province;not null"`
	ReceiverCity       string          `gorm:"column:receiver_city;not null"`
	ReceiverDistrict   string          `gorm:"column:receiver_district;not null"`
	ReceiverAddress    string          `gorm:"column:receiver_address;not null"`
	ReceiverZip        string          `gorm:"column:receiver_zip;not null"`
	CarrierName        string          `gorm:"column:carrier_name;not null"`
	TrackingNo         string          `gorm:"column:tracking_no;not null"`
	ShippingCurrency   string          `gorm:"column:shipping_currency;not null"`
	ShippingCost       *float64        `gorm:"column:shipping_cost"`
	ShippingFXRate     *float64        `gorm:"column:shipping_fx_rate"`
	ShippingFXRateID   *int64          `gorm:"column:shipping_fx_rate_id"`
	ShippingBaseCost   *float64        `gorm:"column:shipping_base_cost"`
	VoucherAttachments json.RawMessage `gorm:"column:voucher_attachment_ids;type:jsonb;not null"`
	Weight             *float64        `gorm:"column:weight"`
	Remark             string          `gorm:"column:remark;not null"`
	OperatorID         string          `gorm:"column:operator_id;not null"`
	OperatorName       string          `gorm:"column:operator_name;not null"`
	FrozenAt           *time.Time      `gorm:"column:frozen_at"`
	CreateTime         time.Time       `gorm:"column:create_time;not null"`
	UpdateTime         time.Time       `gorm:"column:update_time;not null"`
}

func (OutboundOrderEntity) TableName() string { return "inventory_outbound_orders" }

// OutboundItemEntity 是 inventory_outbound_order_items 的一行。
type OutboundItemEntity struct {
	ID               string    `gorm:"column:id;primaryKey"`
	ProjectID        string    `gorm:"column:project_id;not null"`
	OutboundOrderID  string    `gorm:"column:outbound_order_id;not null"`
	ProductName      string    `gorm:"column:product_name;not null"`
	VariantLabel     string    `gorm:"column:variant_label;not null"`
	SKUCode          string    `gorm:"column:sku_code;not null"`
	Quantity         int       `gorm:"column:quantity;not null"`
	ShippedQuantity  int       `gorm:"column:shipped_quantity;not null"`
	WarehouseID      *string   `gorm:"column:warehouse_id"`
	UnitCostSnapshot *float64  `gorm:"column:unit_cost_snapshot"`
	CreateTime       time.Time `gorm:"column:create_time;not null"`
}

func (OutboundItemEntity) TableName() string { return "inventory_outbound_order_items" }

// CreateOutboundTx 在事务内建出库单与明细。
func (m *Model) CreateOutboundTx(ctx context.Context, tx *gorm.DB, e *OutboundOrderEntity, items []*OutboundItemEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Create(e).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&items).Error
}

// LockOutboundTx 行锁读出库单。
func (m *Model) LockOutboundTx(ctx context.Context, tx *gorm.DB, projectID, id string) (*OutboundOrderEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	e := &OutboundOrderEntity{}
	err := tx.WithContext(ctx).Model(&OutboundOrderEntity{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	return e, err
}

// ListOutboundItemsTx 列出出库单明细。
func (m *Model) ListOutboundItemsTx(ctx context.Context, tx *gorm.DB, projectID, outboundID string) ([]*OutboundItemEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*OutboundItemEntity, 0, 4)
	err := tx.WithContext(ctx).Model(&OutboundItemEntity{}).
		Where("project_id = ? AND outbound_order_id = ?", projectID, outboundID).
		Order("create_time ASC, id ASC").Find(&out).Error
	return out, err
}

// UpdateOutboundTx 更新出库单（冻结前）。
func (m *Model) UpdateOutboundTx(ctx context.Context, tx *gorm.DB, e *OutboundOrderEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&OutboundOrderEntity{}).Where("id = ?", e.ID).Save(e).Error
}

// UpdateOutboundItemShipTx 回写实发数量与成本快照。
func (m *Model) UpdateOutboundItemShipTx(ctx context.Context, tx *gorm.DB, projectID, itemID, warehouseID string,
	shipped int, unitCost *float64, at time.Time) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&OutboundItemEntity{}).Where("id = ?", itemID).
		Updates(map[string]any{
			"shipped_quantity": shipped, "warehouse_id": warehouseID,
			"unit_cost_snapshot": unitCost,
		}).Error
}

// ListOutboundRows 列出出库单（列表页）。
// OutboundRowFilter 是出库单 / 退货入库单列表的筛选口径。
type OutboundRowFilter struct {
	ProjectID string
	Status    string
	Keyword   string
	// WarehouseID 按「明细行实际落仓」过滤：单据本身不带仓，仓是发包/验收时才定的。
	WarehouseID string
}

func outboundRowsQuery(tx *gorm.DB, f OutboundRowFilter) *gorm.DB {
	projectID, status, keyword := f.ProjectID, f.Status, f.Keyword
	q := tx.Model(&OutboundOrderEntity{}).Where("project_id = ?", projectID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("(code ILIKE ? OR source_ref ILIKE ? OR tracking_no ILIKE ? OR receiver_name ILIKE ?)",
			like, like, like, like)
	}
	if f.WarehouseID != "" {
		q = q.Where("EXISTS (SELECT 1 FROM inventory_outbound_order_items i WHERE i.outbound_order_id = inventory_outbound_orders.id AND i.warehouse_id = ?)", f.WarehouseID)
	}
	return q
}
func (m *Model) CountOutboundRows(ctx context.Context, f OutboundRowFilter) (total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error { return outboundRowsQuery(tx.WithContext(ctx), f).Count(&total).Error })
	return
}
func (m *Model) ListOutboundRows(ctx context.Context, f OutboundRowFilter, limit, offset int) (
	list []*OutboundOrderEntity, err error) {

	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := outboundRowsQuery(tx.WithContext(ctx), f)
		return q.Order("create_time DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error
	})
	return
}

// OutboundSourceRefExistsTx 判断事务内出库单引用号是否已使用。
func (m *Model) OutboundSourceRefExistsTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string) (bool, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return false, err
	}
	var n int64
	err := tx.WithContext(ctx).Model(&OutboundOrderEntity{}).
		Where("project_id = ? AND source_ref = ?", projectID, sourceRef).Count(&n).Error
	return n > 0, err
}

// FindOutboundByID 按 ID 读出库单（发包后回调通知订单用）。
func (m *Model) FindOutboundByID(ctx context.Context, projectID, id string) (*OutboundOrderEntity, error) {
	e := &OutboundOrderEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OutboundOrderEntity{}).
			Where("project_id = ? AND id = ?", projectID, id).First(e).Error
	})
	return e, err
}

// FindOutboundBySourceRef 按引用号读已建出库单（订单回读成本 / 运单用）。
func (m *Model) FindOutboundBySourceRef(ctx context.Context, projectID, sourceRef string) (out *OutboundOrderEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		out, err = m.FindOutboundBySourceRefTx(ctx, tx, projectID, sourceRef, false)
		return err
	})
	return out, err
}

// FindOutboundBySourceRefTx 按引用号读仓库单据，可为撤销操作锁定记录。
func (m *Model) FindOutboundBySourceRefTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string, lock bool) (*OutboundOrderEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var row OutboundOrderEntity
	q := tx.WithContext(ctx).Where("project_id = ? AND source_ref = ?", projectID, sourceRef)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Order("create_time ASC, id ASC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}

// FindOutboundsBySourceRefsTx 在调用方事务内一次读取多条引用号对应的出库单主行（消除循环 N+1）。
func (m *Model) FindOutboundsBySourceRefsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) ([]*OutboundOrderEntity, error) {
	if len(sourceRefs) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var rows []*OutboundOrderEntity
	err := tx.WithContext(ctx).
		Where("project_id = ? AND source_ref IN ?", projectID, sourceRefs).
		Order("create_time ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListOutboundItemsByOrderIDsTx 在调用方事务内一次读取多张出库单的所有明细行。
func (m *Model) ListOutboundItemsByOrderIDsTx(ctx context.Context, tx *gorm.DB, projectID string, orderIDs []string) ([]*OutboundItemEntity, error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var rows []*OutboundItemEntity
	err := tx.WithContext(ctx).
		Where("project_id = ? AND outbound_order_id IN ?", projectID, orderIDs).
		Find(&rows).Error
	return rows, err
}
