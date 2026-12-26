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
	err := tx.WithContext(ctx).Model(&ReturnInboundEntity{}).Clauses(clause.Locking{Strength: "UPDATE"}).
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
func returnInboundRowsQuery(tx *gorm.DB, f OutboundRowFilter) *gorm.DB {
	projectID, status, keyword := f.ProjectID, f.Status, f.Keyword
	q := tx.Model(&ReturnInboundEntity{}).Where("project_id = ?", projectID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("(code ILIKE ? OR source_ref ILIKE ?)", like, like)
	}
	if f.WarehouseID != "" {
		q = q.Where("EXISTS (SELECT 1 FROM inventory_return_inbound_items i WHERE i.return_inbound_id = inventory_return_inbounds.id AND i.warehouse_id = ?)", f.WarehouseID)
	}
	return q
}
func (m *Model) CountReturnInboundRows(ctx context.Context, f OutboundRowFilter) (total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error { return returnInboundRowsQuery(tx.WithContext(ctx), f).Count(&total).Error })
	return
}
func (m *Model) ListReturnInboundRows(ctx context.Context, f OutboundRowFilter, limit, offset int) (
	list []*ReturnInboundEntity, err error) {

	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := returnInboundRowsQuery(tx.WithContext(ctx), f)
		return q.Order("create_time DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error
	})
	return
}

// FindReturnInboundBySourceRef 按引用号读退货入库单（订单回读良品回库成本用）。
func (m *Model) FindReturnInboundBySourceRef(ctx context.Context, projectID, sourceRef string) (out *ReturnInboundEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		out, err = m.FindReturnInboundBySourceRefTx(ctx, tx, projectID, sourceRef, false)
		return err
	})
	return out, err
}

// FindReturnInboundBySourceRefTx 按引用号读仓库单据，可为撤销操作锁定记录。
func (m *Model) FindReturnInboundBySourceRefTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef string, lock bool) (*ReturnInboundEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	var row ReturnInboundEntity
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

// FindReturnInboundsBySourceRefsTx 按引用号批次一次回读退货入库单（按 create_time ASC, id ASC）。
func (m *Model) FindReturnInboundsBySourceRefsTx(ctx context.Context, tx *gorm.DB, projectID string, sourceRefs []string) ([]*ReturnInboundEntity, error) {
	if len(sourceRefs) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*ReturnInboundEntity, 0, len(sourceRefs))
	err := tx.WithContext(ctx).Model(&ReturnInboundEntity{}).
		Where("project_id = ? AND source_ref IN ?", projectID, sourceRefs).
		Order("create_time ASC, id ASC").Find(&out).Error
	return out, err
}

// ListReturnInboundItemsByInboundIDsTx 按退货入库单 id 批次一次列出明细。
func (m *Model) ListReturnInboundItemsByInboundIDsTx(ctx context.Context, tx *gorm.DB, projectID string, inboundIDs []string) ([]*ReturnInboundItemEntity, error) {
	if len(inboundIDs) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*ReturnInboundItemEntity, 0, len(inboundIDs)*2)
	err := tx.WithContext(ctx).Model(&ReturnInboundItemEntity{}).
		Where("project_id = ? AND return_inbound_id IN ?", projectID, inboundIDs).
		Order("create_time ASC, id ASC").Find(&out).Error
	return out, err
}
