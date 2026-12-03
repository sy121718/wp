package inventorymodel

import (
	"context"
	"errors"
	"time"

	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// OutboundOrderEntity 是 inventory_outbound_orders 的一行（仓库出库单）。
type OutboundOrderEntity struct {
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

// ReturnInboundEntity 是 inventory_return_inbounds 的一行（退货入库单）。
type ReturnInboundEntity struct {
	ID                 string          `gorm:"column:id;primaryKey"`
	ProjectID          string          `gorm:"column:project_id;not null"`
	Code               string          `gorm:"column:code;not null"`
	SourceRef          string          `gorm:"column:source_ref;not null"`
	Status             string          `gorm:"column:status;not null"`
	VoucherAttachments json.RawMessage `gorm:"column:voucher_attachment_ids;type:jsonb;not null"`
	Remark             string          `gorm:"column:remark;not null"`
	OperatorID         string          `gorm:"column:operator_id;not null"`
	OperatorName       string          `gorm:"column:operator_name;not null"`
	FrozenAt           *time.Time      `gorm:"column:frozen_at"`
	CreateTime         time.Time       `gorm:"column:create_time;not null"`
	UpdateTime         time.Time       `gorm:"column:update_time;not null"`
}

func (ReturnInboundEntity) TableName() string { return "inventory_return_inbounds" }

// ReturnInboundItemEntity 是 inventory_return_inbound_items 的一行。
type ReturnInboundItemEntity struct {
	ID               string    `gorm:"column:id;primaryKey"`
	ProjectID        string    `gorm:"column:project_id;not null"`
	ReturnInboundID  string    `gorm:"column:return_inbound_id;not null"`
	SKUCode          string    `gorm:"column:sku_code;not null"`
	Quantity         int       `gorm:"column:quantity;not null"`
	Disposition      string    `gorm:"column:disposition;not null"`
	WarehouseID      *string   `gorm:"column:warehouse_id"`
	UnitCostSnapshot *float64  `gorm:"column:unit_cost_snapshot"`
	CreateTime       time.Time `gorm:"column:create_time;not null"`
}

func (ReturnInboundItemEntity) TableName() string { return "inventory_return_inbound_items" }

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
	err := tx.WithContext(ctx).Model(&OutboundOrderEntity{}).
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
func (m *Model) ListOutboundRows(ctx context.Context, projectID, status, keyword string, limit, offset int) (
	list []*OutboundOrderEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&OutboundOrderEntity{}).Where("project_id = ?", projectID)
		if status != "" {
			q = q.Where("status = ?", status)
		}
		if keyword != "" {
			like := "%" + keyword + "%"
			q = q.Where("(code ILIKE ? OR source_ref ILIKE ? OR tracking_no ILIKE ? OR receiver_name ILIKE ?)",
				like, like, like, like)
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		return q.Order("create_time DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error
	})
	return list, total, err
}

// SourceRefExists 判断引用号是否已被出库单占用（幂等）。
func (m *Model) OutboundSourceRefExists(ctx context.Context, projectID, sourceRef string) (bool, error) {
	var n int64
	if sourceRef == "" {
		return false, nil
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OutboundOrderEntity{}).
			Where("project_id = ? AND source_ref = ?", projectID, sourceRef).Count(&n).Error
	})
	return n > 0, err
}

// CreateReturnInboundTx 建退货入库单与明细。
func (m *Model) CreateReturnInboundTx(ctx context.Context, tx *gorm.DB, e *ReturnInboundEntity,
	items []*ReturnInboundItemEntity) error {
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

// LockReturnInboundTx 行锁读退货入库单。
func (m *Model) LockReturnInboundTx(ctx context.Context, tx *gorm.DB, projectID, id string) (*ReturnInboundEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	e := &ReturnInboundEntity{}
	err := tx.WithContext(ctx).Model(&ReturnInboundEntity{}).
		Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	return e, err
}

// ListReturnInboundItemsTx 列出退货入库明细。
func (m *Model) ListReturnInboundItemsTx(ctx context.Context, tx *gorm.DB, projectID, inboundID string) (
	[]*ReturnInboundItemEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*ReturnInboundItemEntity, 0, 4)
	err := tx.WithContext(ctx).Model(&ReturnInboundItemEntity{}).
		Where("project_id = ? AND return_inbound_id = ?", projectID, inboundID).
		Order("create_time ASC, id ASC").Find(&out).Error
	return out, err
}

// UpdateReturnInboundTx 更新退货入库单（冻结前）。
func (m *Model) UpdateReturnInboundTx(ctx context.Context, tx *gorm.DB, e *ReturnInboundEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&ReturnInboundEntity{}).Where("id = ?", e.ID).Save(e).Error
}

// UpdateReturnInboundItemTx 回写退货入库明细处置。
func (m *Model) UpdateReturnInboundItemTx(ctx context.Context, tx *gorm.DB, projectID, itemID, disposition string,
	warehouseID *string, unitCost *float64) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&ReturnInboundItemEntity{}).Where("id = ?", itemID).
		Updates(map[string]any{
			"disposition": disposition, "warehouse_id": warehouseID, "unit_cost_snapshot": unitCost,
		}).Error
}

// ListReturnInboundRows 列出退货入库单。
func (m *Model) ListReturnInboundRows(ctx context.Context, projectID, status, keyword string, limit, offset int) (
	list []*ReturnInboundEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&ReturnInboundEntity{}).Where("project_id = ?", projectID)
		if status != "" {
			q = q.Where("status = ?", status)
		}
		if keyword != "" {
			like := "%" + keyword + "%"
			q = q.Where("(code ILIKE ? OR source_ref ILIKE ?)", like, like)
		}
		if cerr := q.Count(&total).Error; cerr != nil {
			return cerr
		}
		return q.Order("create_time DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error
	})
	return list, total, err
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

// FindReturnInboundBySourceRef 按引用号读退货入库单（订单回读良品回库成本用）。
func (m *Model) FindReturnInboundBySourceRef(ctx context.Context, projectID, sourceRef string) (*ReturnInboundEntity, error) {
	e := &ReturnInboundEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ReturnInboundEntity{}).
			Where("project_id = ? AND source_ref = ?", projectID, sourceRef).
			Order("create_time ASC, id ASC").First(e).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return e, err
}

// FindOutboundBySourceRef 按引用号读已建出库单（订单回读成本 / 运单用）。
func (m *Model) FindOutboundBySourceRef(ctx context.Context, projectID, sourceRef string) (*OutboundOrderEntity, error) {
	e := &OutboundOrderEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&OutboundOrderEntity{}).
			Where("project_id = ? AND source_ref = ?", projectID, sourceRef).
			Order("create_time ASC, id ASC").First(e).Error
	})
	return e, err
}
