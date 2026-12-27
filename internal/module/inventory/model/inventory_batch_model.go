package inventorymodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// BatchEntity 是 inventory_batches 的一行（仓库入库批次）。
type BatchEntity struct {
	ID                string    `gorm:"column:id;primaryKey"`
	ProjectID         string    `gorm:"column:project_id;not null"`
	WarehouseID       string    `gorm:"column:warehouse_id;not null"`
	StockID           string    `gorm:"column:stock_id;not null"`
	SKUCode           string    `gorm:"column:sku_code;not null"`
	BatchNo           string    `gorm:"column:batch_no;not null"`
	SourceType        string    `gorm:"column:source_type;not null"`
	SourceRef         string    `gorm:"column:source_ref;not null"`
	ReceivedAt        time.Time `gorm:"column:received_at;not null"`
	InitialQuantity   int       `gorm:"column:initial_quantity;not null"`
	RemainingQuantity int       `gorm:"column:remaining_quantity;not null"`
	Currency          string    `gorm:"column:currency;not null"`
	FXRate            *float64  `gorm:"column:fx_rate"`
	UnitCost          float64   `gorm:"column:unit_cost;not null"`
	UnitFreight       float64   `gorm:"column:unit_freight;not null"`
	BaseUnitCost      float64   `gorm:"column:base_unit_cost;not null"`
	Status            string    `gorm:"column:status;not null"`
	Remark            string    `gorm:"column:remark;not null"`
	OperatorID        string    `gorm:"column:operator_id;not null"`
	OperatorName      string    `gorm:"column:operator_name;not null"`
	CreateTime        time.Time `gorm:"column:create_time;not null"`
	UpdateTime        time.Time `gorm:"column:update_time;not null"`
}

func (BatchEntity) TableName() string { return "inventory_batches" }

// BatchAllocationEntity 是 inventory_batch_allocations 的一行（批次出入库与成本追溯流水）。
type BatchAllocationEntity struct {
	ID            string    `gorm:"column:id;primaryKey"`
	ProjectID     string    `gorm:"column:project_id;not null"`
	BatchID       string    `gorm:"column:batch_id;not null"`
	WarehouseID   string    `gorm:"column:warehouse_id;not null"`
	SKUCode       string    `gorm:"column:sku_code;not null"`
	ActionType    string    `gorm:"column:action_type;not null"`
	RefType       string    `gorm:"column:ref_type;not null"`
	RefID         string    `gorm:"column:ref_id;not null"`
	RefItemID     string    `gorm:"column:ref_item_id;not null"`
	Quantity      int       `gorm:"column:quantity;not null"`
	UnitCost      float64   `gorm:"column:unit_cost;not null"`
	BaseUnitCost  float64   `gorm:"column:base_unit_cost;not null"`
	TotalBaseCost float64   `gorm:"column:total_base_cost;not null"`
	Remark        string    `gorm:"column:remark;not null"`
	OperatorID    string    `gorm:"column:operator_id;not null"`
	OperatorName  string    `gorm:"column:operator_name;not null"`
	CreateTime    time.Time `gorm:"column:create_time;not null"`
}

func (BatchAllocationEntity) TableName() string { return "inventory_batch_allocations" }

// CostAdjustmentEntity 是 inventory_cost_adjustments 的一行（不可变发货冲销/显式成本调整/对账修复单）。
type CostAdjustmentEntity struct {
	ID            string          `gorm:"column:id;primaryKey"`
	ProjectID     string          `gorm:"column:project_id;not null"`
	AdjustmentNo  string          `gorm:"column:adjustment_no;not null"`
	AdjustType    string          `gorm:"column:adjust_type;not null"`
	RefType       string          `gorm:"column:ref_type;not null"`
	RefID         string          `gorm:"column:ref_id;not null"`
	WarehouseID   *string         `gorm:"column:warehouse_id"`
	SKUCode       string          `gorm:"column:sku_code;not null"`
	BatchID       *string         `gorm:"column:batch_id"`
	QuantityDelta int             `gorm:"column:quantity_delta;not null"`
	CostDelta     float64         `gorm:"column:cost_delta;not null"`
	Currency      string          `gorm:"column:currency;not null"`
	Reason        string          `gorm:"column:reason;not null"`
	AttachmentIDs json.RawMessage `gorm:"column:attachment_ids;type:jsonb;not null"`
	OperatorID    string          `gorm:"column:operator_id;not null"`
	OperatorName  string          `gorm:"column:operator_name;not null"`
	CreateTime    time.Time       `gorm:"column:create_time;not null"`
}

func (CostAdjustmentEntity) TableName() string { return "inventory_cost_adjustments" }

// BatchWithWarehouseRow 是联查仓库名的批次视图行。
type BatchWithWarehouseRow struct {
	ID                string    `gorm:"column:id"`
	ProjectID         string    `gorm:"column:project_id"`
	WarehouseID       string    `gorm:"column:warehouse_id"`
	WarehouseName     string    `gorm:"column:warehouse_name"`
	StockID           string    `gorm:"column:stock_id"`
	SKUCode           string    `gorm:"column:sku_code"`
	BatchNo           string    `gorm:"column:batch_no"`
	SourceType        string    `gorm:"column:source_type"`
	SourceRef         string    `gorm:"column:source_ref"`
	ReceivedAt        time.Time `gorm:"column:received_at"`
	InitialQuantity   int       `gorm:"column:initial_quantity"`
	RemainingQuantity int       `gorm:"column:remaining_quantity"`
	Currency          string    `gorm:"column:currency"`
	UnitCost          float64   `gorm:"column:unit_cost"`
	UnitFreight       float64   `gorm:"column:unit_freight"`
	BaseUnitCost      float64   `gorm:"column:base_unit_cost"`
	Status            string    `gorm:"column:status"`
	Remark            string    `gorm:"column:remark"`
	CreateTime        time.Time `gorm:"column:create_time"`
}

// BatchAllocationWithNoRow 是联查批次号与仓库名的追溯流水行。
type BatchAllocationWithNoRow struct {
	ID            string    `gorm:"column:id"`
	BatchID       string    `gorm:"column:batch_id"`
	BatchNo       string    `gorm:"column:batch_no"`
	WarehouseID   string    `gorm:"column:warehouse_id"`
	WarehouseName string    `gorm:"column:warehouse_name"`
	SKUCode       string    `gorm:"column:sku_code"`
	ActionType    string    `gorm:"column:action_type"`
	RefType       string    `gorm:"column:ref_type"`
	RefID         string    `gorm:"column:ref_id"`
	RefItemID     string    `gorm:"column:ref_item_id"`
	Quantity      int       `gorm:"column:quantity"`
	UnitCost      float64   `gorm:"column:unit_cost"`
	BaseUnitCost  float64   `gorm:"column:base_unit_cost"`
	TotalBaseCost float64   `gorm:"column:total_base_cost"`
	Remark        string    `gorm:"column:remark"`
	OperatorName  string    `gorm:"column:operator_name"`
	CreateTime    time.Time `gorm:"column:create_time"`
}

// BatchReconcileRow 是仓库在库 vs 批次余量合计的对账差异行。
type BatchReconcileRow struct {
	StockID        string   `gorm:"column:stock_id"`
	WarehouseID    string   `gorm:"column:warehouse_id"`
	WarehouseName  string   `gorm:"column:warehouse_name"`
	SKUCode        string   `gorm:"column:sku_code"`
	StockQuantity  int      `gorm:"column:stock_quantity"`
	BatchRemaining int      `gorm:"column:batch_remaining"`
	StockUnitCost  *float64 `gorm:"column:stock_unit_cost"`
}

// CreateBatchTx 在调用方事务内写入一条入库批次。
func (m *Model) CreateBatchTx(ctx context.Context, tx *gorm.DB, e *BatchEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(e).Error
}

// CreateBatchAllocationsTx 在调用方事务内批量写入批次追溯流水。
func (m *Model) CreateBatchAllocationsTx(ctx context.Context, tx *gorm.DB, rows []*BatchAllocationEntity) error {
	if len(rows) == 0 {
		return nil
	}
	if err := rls.ScopeTx(tx, rows[0].ProjectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).CreateInBatches(&rows, 100).Error
}

// LockActiveBatchesFIFOTx 在事务内按 FIFO 顺序（received_at ASC, create_time ASC, id ASC）行锁某仓某 SKU 的可用批次。
func (m *Model) LockActiveBatchesFIFOTx(ctx context.Context, tx *gorm.DB, projectID, warehouseID, skuCode string) ([]*BatchEntity, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*BatchEntity, 0, 8)
	err := tx.WithContext(ctx).Model(&BatchEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id = ? AND warehouse_id = ? AND upper(sku_code) = ? AND remaining_quantity > 0 AND status = 'active'",
			projectID, warehouseID, strings.ToUpper(strings.TrimSpace(skuCode))).
		Order("received_at ASC, create_time ASC, id ASC").
		Find(&out).Error
	return out, err
}

// LockBatchesByIDsTx 在事务内按主键升序行锁一组批次（规范锁序防死锁）。
func (m *Model) LockBatchesByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) ([]*BatchEntity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	out := make([]*BatchEntity, 0, len(ids))
	err := tx.WithContext(ctx).Model(&BatchEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id = ? AND id IN ?", projectID, ids).
		Order("id ASC").
		Find(&out).Error
	return out, err
}

// UpdateBatchRemainingTx 在事务内更新批次余量与状态。
func (m *Model) UpdateBatchRemainingTx(ctx context.Context, tx *gorm.DB, projectID, batchID string,
	remaining int, status string, at time.Time) error {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&BatchEntity{}).
		Where("project_id = ? AND id = ?", projectID, batchID).
		Updates(map[string]any{
			"remaining_quantity": remaining,
			"status":             status,
			"update_time":        at,
		}).Error
}

func batchWithWarehouseQuery(ctx context.Context, tx *gorm.DB) *gorm.DB {
	return tx.WithContext(ctx).Table("inventory_batches AS b").
		Select("b.id, b.project_id, b.warehouse_id, COALESCE(w.name, '') AS warehouse_name, " +
			"b.stock_id, b.sku_code, b.batch_no, b.source_type, b.source_ref, b.received_at, " +
			"b.initial_quantity, b.remaining_quantity, b.currency, b.unit_cost, b.unit_freight, " +
			"b.base_unit_cost, b.status, b.remark, b.create_time").
		Joins("LEFT JOIN inventory_warehouses AS w ON w.id = b.warehouse_id")
}

// ListActiveBatchesBySKU 按 FIFO 顺序查询某仓某 SKU 的可用批次。
func (m *Model) ListActiveBatchesBySKU(ctx context.Context, projectID, warehouseID, skuCode string) ([]*BatchWithWarehouseRow, error) {
	var out []*BatchWithWarehouseRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return batchWithWarehouseQuery(ctx, tx).
			Where("b.project_id = ? AND b.warehouse_id = ? AND upper(b.sku_code) = ? AND b.remaining_quantity > 0 AND b.status = 'active'",
				projectID, warehouseID, strings.ToUpper(strings.TrimSpace(skuCode))).
			Order("b.received_at ASC, b.create_time ASC, b.id ASC").
			Scan(&out).Error
	})
	return out, err
}

// ListBatchesByStockID 查询单个仓库 SKU 的全部批次（最新入库优先）。
func (m *Model) ListBatchesByStockID(ctx context.Context, projectID, stockID string) ([]*BatchWithWarehouseRow, error) {
	var out []*BatchWithWarehouseRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return batchWithWarehouseQuery(ctx, tx).
			Where("b.project_id = ? AND b.stock_id = ?", projectID, stockID).
			Order("b.received_at DESC, b.create_time DESC, b.id DESC").
			Scan(&out).Error
	})
	return out, err
}

// ListBatchesByStockIDs 一次性批量查询一组 stock_id 的全部批次（SKU 列表页批次列，零 N+1）。
func (m *Model) ListBatchesByStockIDs(ctx context.Context, projectID string, stockIDs []string) ([]*BatchWithWarehouseRow, error) {
	if len(stockIDs) == 0 {
		return nil, nil
	}
	var out []*BatchWithWarehouseRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return batchWithWarehouseQuery(ctx, tx).
			Where("b.project_id = ? AND b.stock_id IN ?", projectID, stockIDs).
			Order("b.stock_id ASC, b.received_at DESC, b.create_time DESC, b.id DESC").
			Scan(&out).Error
	})
	return out, err
}

func batchAllocWithNoQuery(ctx context.Context, tx *gorm.DB) *gorm.DB {
	return tx.WithContext(ctx).Table("inventory_batch_allocations AS a").
		Select("a.id, a.batch_id, COALESCE(b.batch_no, '') AS batch_no, a.warehouse_id, " +
			"COALESCE(w.name, '') AS warehouse_name, a.sku_code, a.action_type, a.ref_type, " +
			"a.ref_id, a.ref_item_id, a.quantity, a.unit_cost, a.base_unit_cost, " +
			"a.total_base_cost, a.remark, a.operator_name, a.create_time").
		Joins("LEFT JOIN inventory_batches AS b ON b.id = a.batch_id").
		Joins("LEFT JOIN inventory_warehouses AS w ON w.id = a.warehouse_id")
}

// ListBatchAllocationsByBatchIDs 查询指定批次集合的最近追溯流水。
func (m *Model) ListBatchAllocationsByBatchIDs(ctx context.Context, projectID string, batchIDs []string, limit int) ([]*BatchAllocationWithNoRow, error) {
	if len(batchIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	var out []*BatchAllocationWithNoRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return batchAllocWithNoQuery(ctx, tx).
			Where("a.project_id = ? AND a.batch_id IN ?", projectID, batchIDs).
			Order("a.create_time DESC, a.id DESC").
			Limit(limit).
			Scan(&out).Error
	})
	return out, err
}

// ListBatchAllocationsByRefTx 在事务内按关联单据查批次追溯流水。
func (m *Model) ListBatchAllocationsByRefTx(ctx context.Context, tx *gorm.DB, projectID, refType, refID string, actionTypes []string) ([]*BatchAllocationWithNoRow, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	q := batchAllocWithNoQuery(ctx, tx).Where("a.project_id = ? AND a.ref_id = ?", projectID, refID)
	if strings.TrimSpace(refType) != "" {
		q = q.Where("a.ref_type = ?", strings.TrimSpace(refType))
	}
	if len(actionTypes) > 0 {
		q = q.Where("a.action_type IN ?", actionTypes)
	}
	var out []*BatchAllocationWithNoRow
	err := q.Order("a.create_time ASC, a.id ASC").Scan(&out).Error
	return out, err
}

// ListBatchAllocationsByRef 按关联单据查批次追溯流水（只读视图用）。
func (m *Model) ListBatchAllocationsByRef(ctx context.Context, projectID, refType, refID string, actionTypes []string) ([]*BatchAllocationWithNoRow, error) {
	var out []*BatchAllocationWithNoRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var lerr error
		out, lerr = m.ListBatchAllocationsByRefTx(ctx, tx, projectID, refType, refID, actionTypes)
		return lerr
	})
	return out, err
}

// FindOutboundAllocationsBySourceRefTx 在事务内根据原出库单 ID、单号或订单引用号查找某 SKU 的原出库批次消耗记录。
func (m *Model) FindOutboundAllocationsBySourceRefTx(ctx context.Context, tx *gorm.DB, projectID, sourceRef, skuCode string) ([]*BatchAllocationWithNoRow, error) {
	if strings.TrimSpace(sourceRef) == "" {
		return nil, nil
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	ref := strings.TrimSpace(sourceRef)
	upperSKU := strings.ToUpper(strings.TrimSpace(skuCode))

	var out []*BatchAllocationWithNoRow
	err := batchAllocWithNoQuery(ctx, tx).
		Where("a.project_id = ? AND a.action_type = 'outbound' AND upper(a.sku_code) = ?", projectID, upperSKU).
		Where("(a.ref_id = ? OR a.ref_id IN (SELECT o.id::text FROM inventory_outbound_orders AS o WHERE o.project_id = ? AND (o.source_ref = ? OR o.code = ?)))",
			ref, projectID, ref, ref).
		Order("b.received_at ASC, a.create_time ASC, a.id ASC").
		Scan(&out).Error
	return out, err
}

// CreateCostAdjustmentTx 在事务内写入不可变成本调整/冲销/平账单。
func (m *Model) CreateCostAdjustmentTx(ctx context.Context, tx *gorm.DB, e *CostAdjustmentEntity) error {
	if err := rls.ScopeTx(tx, e.ProjectID); err != nil {
		return err
	}
	if len(e.AttachmentIDs) == 0 {
		e.AttachmentIDs = json.RawMessage("[]")
	}
	return tx.WithContext(ctx).Create(e).Error
}

// HasCostAdjustmentTx 判断指定类型和关联单据的成本调整/冲销单是否已存在（防重复冲销）。
func (m *Model) HasCostAdjustmentTx(ctx context.Context, tx *gorm.DB, projectID, adjustType, refID string) (bool, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return false, err
	}
	var n int64
	err := tx.WithContext(ctx).Model(&CostAdjustmentEntity{}).
		Where("project_id = ? AND adjust_type = ? AND ref_id = ?", projectID, adjustType, refID).
		Count(&n).Error
	return n > 0, err
}

// ListCostAdjustmentsByRef 按关联单据列出全部成本调整/发货冲销记录。
func (m *Model) ListCostAdjustmentsByRef(ctx context.Context, projectID, refType, refID string) ([]*CostAdjustmentEntity, error) {
	var out []*CostAdjustmentEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&CostAdjustmentEntity{}).
			Where("project_id = ? AND ref_id = ?", projectID, refID)
		if strings.TrimSpace(refType) != "" {
			q = q.Where("ref_type = ?", strings.TrimSpace(refType))
		}
		return q.Order("create_time DESC, id DESC").Find(&out).Error
	})
	return out, err
}

// ReconcileBatchStocksTx 在事务内以行级共享锁比对每个跟踪数量库存行的在库量与活跃批次余量合计。
func (m *Model) ReconcileBatchStocksTx(ctx context.Context, tx *gorm.DB, projectID string) ([]*BatchReconcileRow, error) {
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return nil, err
	}
	// 先对本工程跟踪库存行按固定顺序加共享锁，避免与并发出入库事务交叉读出瞬态不一致。
	var lockIDs []string
	if err := tx.WithContext(ctx).Table("inventory_stocks").
		Select("id").
		Where("project_id = ? AND track_quantity = true", projectID).
		Order("warehouse_id ASC, sku_code ASC, id ASC").
		Clauses(clause.Locking{Strength: "SHARE"}).
		Pluck("id", &lockIDs).Error; err != nil {
		return nil, err
	}
	if len(lockIDs) == 0 {
		return []*BatchReconcileRow{}, nil
	}

	var out []*BatchReconcileRow
	err := tx.WithContext(ctx).Table("inventory_stocks AS s").
		Select("s.id AS stock_id, s.warehouse_id, COALESCE(w.name, '') AS warehouse_name, "+
			"s.sku_code, s.quantity AS stock_quantity, COALESCE(b.batch_remaining, 0) AS batch_remaining, "+
			"s.cost_price AS stock_unit_cost").
		Joins("JOIN inventory_warehouses AS w ON w.id = s.warehouse_id").
		Joins("LEFT JOIN (SELECT stock_id, SUM(remaining_quantity) AS batch_remaining "+
			"FROM inventory_batches WHERE project_id = ? AND status = 'active' GROUP BY stock_id) AS b ON b.stock_id = s.id", projectID).
		Where("s.project_id = ? AND s.track_quantity = true AND s.quantity <> COALESCE(b.batch_remaining, 0)", projectID).
		Order("w.name ASC, s.sku_code ASC, s.id ASC").
		Scan(&out).Error
	return out, err
}
