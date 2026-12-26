package inventorymodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

type ReasonEntity struct {
	ID        int64   `gorm:"column:id;primaryKey"`
	ProjectID *string `gorm:"column:project_id"`
	Code      string  `gorm:"column:code;not null"`

	Name       string    `gorm:"column:name;not null"`
	Direction  string    `gorm:"column:direction;not null"`
	IsBuiltin  bool      `gorm:"column:is_builtin;not null"`
	Status     string    `gorm:"column:status;not null"`
	Sort       int       `gorm:"column:sort;not null"`
	CreateTime time.Time `gorm:"column:create_time;not null"`
	UpdatedAt  time.Time `gorm:"column:update_time;not null"`
}

func (ReasonEntity) TableName() string { return "inventory_change_reasons" }

type MovementEntity struct {
	ID          string `gorm:"column:id;primaryKey"`
	ProjectID   string `gorm:"column:project_id;not null"`
	WarehouseID string `gorm:"column:warehouse_id;not null"`

	ProductID       *string `gorm:"column:product_id"`
	VariantID       *string `gorm:"column:variant_id"`
	SKUCode         string  `gorm:"column:sku_code;not null"`
	Direction       string  `gorm:"column:direction;not null"`
	Quantity        int     `gorm:"column:quantity;not null"`
	Delta           int     `gorm:"column:delta;not null"`
	QuantityBefore  int     `gorm:"column:quantity_before;not null"`
	QuantityAfter   int     `gorm:"column:quantity_after;not null"`
	ReasonID        *int64  `gorm:"column:reason_id"`
	ReasonCode      string  `gorm:"column:reason_code;not null"`
	ParentVariantID *string `gorm:"column:parent_variant_id"`

	StockID *string `gorm:"column:stock_id"`

	StockName     string `gorm:"column:stock_name;not null"`
	StockImageURL string `gorm:"column:stock_image_url;not null"`
	SourceType    string `gorm:"column:source_type;not null"`
	SourceRef     string `gorm:"column:source_ref;not null"`
	Remark        string `gorm:"column:remark;not null"`
	OperatorID    string `gorm:"column:operator_id;not null"`

	// OperatorName 是操作人姓名快照；AttachmentIDs 是本次变动凭证（媒体库附件 id）。
	OperatorName  string          `gorm:"column:operator_name;not null"`
	AttachmentIDs json.RawMessage `gorm:"column:attachment_ids;type:jsonb;not null"`

	UnitCost  *float64  `gorm:"column:unit_cost"`
	TotalCost *float64  `gorm:"column:total_cost"`
	BatchID   string    `gorm:"column:batch_id;not null"`
	CreatedAt time.Time `gorm:"column:create_time;not null"`
}

func (MovementEntity) TableName() string { return "inventory_stock_movements" }

type MovementRow struct {
	ID            string `gorm:"column:id"`
	ProjectID     string `gorm:"column:project_id"`
	WarehouseID   string `gorm:"column:warehouse_id"`
	WarehouseCode string `gorm:"column:warehouse_code"`
	WarehouseName string `gorm:"column:warehouse_name"`

	ProductID       *string `gorm:"column:product_id"`
	VariantID       *string `gorm:"column:variant_id"`
	SKUCode         string  `gorm:"column:sku_code"`
	Direction       string  `gorm:"column:direction"`
	Quantity        int     `gorm:"column:quantity"`
	Delta           int     `gorm:"column:delta"`
	QuantityBefore  int     `gorm:"column:quantity_before"`
	QuantityAfter   int     `gorm:"column:quantity_after"`
	ReasonID        *int64  `gorm:"column:reason_id"`
	ReasonCode      string  `gorm:"column:reason_code"`
	ReasonName      string  `gorm:"column:reason_name"`
	ParentVariantID *string `gorm:"column:parent_variant_id"`

	StockID *string `gorm:"column:stock_id"`

	StockName     string `gorm:"column:stock_name"`
	StockImageURL string `gorm:"column:stock_image_url"`
	SourceType    string `gorm:"column:source_type"`
	SourceRef     string `gorm:"column:source_ref"`
	Remark        string `gorm:"column:remark"`
	OperatorID    string `gorm:"column:operator_id"`
	OperatorName  string `gorm:"column:operator_name"`

	AttachmentIDs json.RawMessage `gorm:"column:attachment_ids"`

	UnitCost  *float64  `gorm:"column:unit_cost"`
	BatchID   string    `gorm:"column:batch_id"`
	CreatedAt time.Time `gorm:"column:create_time"`
}

type MovementFilter struct {
	ProjectID    string
	WarehouseID  string
	WarehouseIDs []string
	ProductID    string
	VariantID    string
	SKUCode      string
	Direction    string
	ReasonCode   string
	ReasonCodes  []string
	SourceType   string
	SourceRef    string
	BatchID      string

	StockID string

	TimeFrom *time.Time
	TimeTo   *time.Time
}

type ReasonFilter struct {
	ProjectID       string
	Direction       string
	Keyword         string
	IncludeDisabled bool
}

func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return m.db.WithContext(ctx).Transaction(fn)
}

func (m *Model) ListStocksByVariantsTx(ctx context.Context, tx *gorm.DB, variantIDs []string, projectID string) (list []*StockEntity, err error) {
	// 空串不是合法 uuid：过滤掉，否则 variant_id IN ('') 会直接报类型错误。
	ids := make([]string, 0, len(variantIDs))
	for _, id := range variantIDs {
		if v := strings.TrimSpace(id); v != "" {
			ids = append(ids, v)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	variantIDs = ids
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	err = tx.WithContext(ctx).Model(&StockEntity{}).Where("variant_id IN ?", variantIDs).Find(&list).Error
	return list, err
}

func (m *Model) EnsureStocksTx(ctx context.Context, tx *gorm.DB, rows []*StockEntity) (err error) {
	if len(rows) == 0 {
		return nil
	}

	if serr := rls.ScopeTx(tx, rows[0].ProjectID); serr != nil {
		return serr
	}

	for _, row := range rows {
		normalizeStockTracking(row)
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "warehouse_id"}, {Name: "sku_code"}},
		DoNothing: true,
	}).Create(&rows).Error
}

func (m *Model) LockStockBySKUTx(ctx context.Context, tx *gorm.DB, projectID, warehouseID, skuCode string) (e *StockEntity, err error) {
	e = &StockEntity{}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	err = tx.WithContext(ctx).Model(&StockEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("project_id = ? AND warehouse_id = ? AND upper(sku_code) = ?", projectID, warehouseID, strings.ToUpper(strings.TrimSpace(skuCode))).First(e).Error
	return e, err
}

func (m *Model) UpdateStockQuantityAndTrackingTx(ctx context.Context, tx *gorm.DB, id string, quantity int, track bool, at time.Time) (err error) {
	return tx.WithContext(ctx).Model(&StockEntity{}).Where("id = ?", id).
		Updates(map[string]any{"quantity": quantity, "track_quantity": track, "update_time": at}).Error
}

func (m *Model) UpdateStockCostTx(ctx context.Context, tx *gorm.DB, id string, cost float64, at time.Time) (err error) {
	return tx.WithContext(ctx).Model(&StockEntity{}).Where("id = ?", id).
		Updates(map[string]any{"cost_price": cost, "update_time": at}).Error
}

func (m *Model) CreateMovementsTx(ctx context.Context, tx *gorm.DB, rows []*MovementEntity) (err error) {
	if len(rows) == 0 {
		return nil
	}

	if serr := rls.ScopeTx(tx, rows[0].ProjectID); serr != nil {
		return serr
	}
	// attachment_ids 是 jsonb not null default '[]'：Go 零值是 nil，GORM 会写成 NULL
	// 覆盖掉 DEFAULT（23502）。批量插入前统一补成空数组。
	for _, row := range rows {
		if row != nil && len(row.AttachmentIDs) == 0 {
			row.AttachmentIDs = json.RawMessage("[]")
		}
	}
	return tx.WithContext(ctx).CreateInBatches(&rows, 100).Error
}

func movementRowsQuery(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.WithContext(ctx).Table("inventory_stock_movements AS mv").
		Select("mv.id, mv.project_id, mv.warehouse_id, mv.product_id, mv.variant_id, mv.sku_code, " +
			"mv.stock_id, mv.stock_name, mv.stock_image_url, " +
			"mv.direction, mv.quantity, mv.delta, mv.quantity_before, mv.quantity_after, " +
			"mv.reason_id, mv.reason_code, mv.parent_variant_id, mv.source_type, mv.source_ref, " +
			"mv.remark, mv.operator_id, mv.operator_name, mv.unit_cost, mv.batch_id, mv.create_time, " +
			"mv.attachment_ids, " +
			"w.code AS warehouse_code, w.name AS warehouse_name, " +
			"COALESCE(r.name, '') AS reason_name").
		Joins("JOIN inventory_warehouses AS w ON w.id = mv.warehouse_id").
		Joins("LEFT JOIN inventory_change_reasons AS r ON r.id = mv.reason_id")
}

func (m *Model) ListMovementRows(ctx context.Context, f MovementFilter, limit, offset int) (list []*MovementRow, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return m.scanMovementRows(ctx, movementRowsQuery(ctx, tx), f, limit, offset, &list)
	})
	return list, err
}

func applyMovementFilter(q *gorm.DB, f MovementFilter) *gorm.DB {
	if f.ProjectID != "" {
		q = q.Where("mv.project_id = ?", f.ProjectID)
	}
	if whs := utils.MergeTrimmed(f.WarehouseID, f.WarehouseIDs); len(whs) == 1 {
		q = q.Where("mv.warehouse_id = ?", whs[0])
	} else if len(whs) > 1 {
		q = q.Where("mv.warehouse_id IN ?", whs)
	}
	if f.ProductID != "" {
		q = q.Where("mv.product_id = ?", f.ProductID)
	}
	if f.VariantID != "" {
		q = q.Where("mv.variant_id = ?", f.VariantID)
	}
	if f.SKUCode != "" {
		q = q.Where("mv.sku_code = ?", f.SKUCode)
	}
	if f.Direction != "" {
		q = q.Where("mv.direction = ?", f.Direction)
	}
	if reasons := utils.MergeTrimmed(f.ReasonCode, f.ReasonCodes); len(reasons) == 1 {
		q = q.Where("mv.reason_code = ?", reasons[0])
	} else if len(reasons) > 1 {
		q = q.Where("mv.reason_code IN ?", reasons)
	}
	if f.SourceType != "" {
		q = q.Where("mv.source_type = ?", f.SourceType)
	}
	if f.SourceRef != "" {
		q = q.Where("mv.source_ref = ?", f.SourceRef)
	}
	if f.BatchID != "" {
		q = q.Where("mv.batch_id = ?", f.BatchID)
	}
	if f.StockID != "" {
		q = q.Where("mv.stock_id = ?", f.StockID)
	}

	if f.TimeFrom != nil {
		q = q.Where("mv.create_time >= ?", *f.TimeFrom)
	}
	if f.TimeTo != nil {
		q = q.Where("mv.create_time <= ?", *f.TimeTo)
	}
	return q
}

func (m *Model) scanMovementRows(ctx context.Context, q *gorm.DB, f MovementFilter,
	limit, offset int, list *[]*MovementRow) error {
	q = applyMovementFilter(q, f).Order("mv.create_time DESC, mv.id DESC")
	if limit > 0 {
		q = q.Limit(limit).Offset(offset)
	}
	return q.Scan(list).Error
}

func (m *Model) CountMovements(ctx context.Context, f MovementFilter) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return applyMovementFilter(movementRowsQuery(ctx, tx), f).Count(&n).Error
	})
	return n, err
}

func (m *Model) reasonDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&ReasonEntity{})
}

func (m *Model) ListReasons(ctx context.Context, f ReasonFilter) (list []*ReasonEntity, err error) {
	pid := strings.TrimSpace(f.ProjectID)
	build := func(q *gorm.DB) *gorm.DB {
		if pid != "" {
			q = q.Where("project_id = ? OR project_id IS NULL", pid)
		} else {
			q = q.Where("project_id IS NULL")
		}
		if f.Direction != "" {
			q = q.Where("direction = ?", f.Direction)
		}
		if kw := strings.TrimSpace(f.Keyword); kw != "" {
			q = q.Where("code ILIKE ? OR name ILIKE ?", "%"+kw+"%", "%"+kw+"%")
		}
		if !f.IncludeDisabled {
			q = q.Where("status = 'active'")
		}
		return q.Order("is_builtin DESC, direction ASC, sort ASC, code ASC")
	}
	if pid == "" {
		return list, build(m.reasonDB(ctx)).Find(&list).Error
	}
	err = rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return build(tx.WithContext(ctx).Model(&ReasonEntity{})).Find(&list).Error
	})
	return list, err
}

func (m *Model) GetReason(ctx context.Context, id int64, projectID string) (e *ReasonEntity, err error) {
	e = &ReasonEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&ReasonEntity{}).Where("id = ? AND (project_id = ? OR project_id IS NULL)", id, projectID).First(e).Error
	})
	return e, err
}

// GetReasonTx 在调用方的事务里按 id + 工程取一条变动原因。
func (m *Model) GetReasonTx(ctx context.Context, tx *gorm.DB, id int64, projectID string) (e *ReasonEntity, err error) {
	e = &ReasonEntity{}
	err = tx.WithContext(ctx).Model(&ReasonEntity{}).
		Where("id = ? AND project_id = ?", id, projectID).Clauses(clause.Locking{Strength: "UPDATE"}).First(e).Error
	return e, err
}

// LockReasonsTx 同时读取共享行和工程行，按批量删除相同顺序加锁。
func (m *Model) LockReasonsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []int64) ([]ReasonEntity, error) {
	var rows []ReasonEntity
	err := tx.WithContext(ctx).Model(&ReasonEntity{}).Select("id, project_id, code, is_builtin, status").
		Where("(project_id = ? OR project_id IS NULL) AND id IN ?", projectID, ids).
		Order("id::text").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}

func (m *Model) UpdateReasonStatusesTx(ctx context.Context, tx *gorm.DB, projectID string, ids []int64, status string, at time.Time) (int64, error) {
	res := tx.WithContext(ctx).Model(&ReasonEntity{}).Where("project_id = ? AND NOT is_builtin AND id IN ?", projectID, ids).
		Updates(map[string]any{"status": status, "update_time": at})
	return res.RowsAffected, res.Error
}

func (m *Model) FindReasonByCode(ctx context.Context, projectID, code string) (e *ReasonEntity, err error) {
	e = &ReasonEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&ReasonEntity{}).
			Where("lower(code) = lower(?) AND status = 'active'", code).
			Where("project_id = ? OR project_id IS NULL", projectID)
		return q.Order("project_id NULLS LAST, is_builtin ASC").First(e).Error
	})
	return e, err
}

func (m *Model) ReasonCodeExists(ctx context.Context, projectID, code string, excludeID int64) (exists bool, err error) {
	pid := strings.TrimSpace(projectID)
	build := func(q *gorm.DB) *gorm.DB {
		q = q.Where("lower(code) = lower(?)", code)
		if pid != "" {
			q = q.Where("project_id = ? OR project_id IS NULL", pid)
		} else {
			q = q.Where("project_id IS NULL")
		}
		if excludeID != 0 {
			q = q.Where("id <> ?", excludeID)
		}
		return q
	}
	count := func(q *gorm.DB) error {
		var n int64
		if cerr := build(q).Count(&n).Error; cerr != nil {
			return cerr
		}
		exists = n > 0
		return nil
	}
	if pid == "" {
		return exists, count(m.reasonDB(ctx))
	}
	err = rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		return count(tx.WithContext(ctx).Model(&ReasonEntity{}))
	})
	return exists, err
}

func (m *Model) CreateReason(ctx context.Context, e *ReasonEntity) (err error) {

	if e.ProjectID == nil || strings.TrimSpace(*e.ProjectID) == "" {
		return m.reasonDB(ctx).Create(e).Error
	}
	return rls.InProjectScope(ctx, m.db, *e.ProjectID, func(tx *gorm.DB) error {
		return tx.Model(&ReasonEntity{}).Create(e).Error
	})
}

// CountMovementsByReasonTx 数一条变动原因被多少条库存流水引用（删除前的守卫）。
func (m *Model) CountMovementsByReasonTx(ctx context.Context, tx *gorm.DB, projectID string, reasonID int64) (total int64, err error) {
	err = tx.WithContext(ctx).Model(&MovementEntity{}).
		Where("reason_id = ?", reasonID).
		Count(&total).Error
	return total, err
}

// DeleteReasonTx 在调用方事务里删除一条变动原因（内置与已被引用的由 service 先拦）。
func (m *Model) DeleteReasonTx(ctx context.Context, tx *gorm.DB, id int64, projectID string) error {
	res := tx.WithContext(ctx).Where("id = ? AND project_id = ?", id, projectID).Delete(&ReasonEntity{})
	if res.Error == nil && res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

func (m *Model) UpdateReason(ctx context.Context, e *ReasonEntity, updateStatus, updateSort bool) (err error) {
	if e.ProjectID == nil || strings.TrimSpace(*e.ProjectID) == "" {
		return gorm.ErrRecordNotFound
	}
	return rls.InProjectScope(ctx, m.db, *e.ProjectID, func(tx *gorm.DB) error {
		fields := map[string]any{"update_time": e.UpdatedAt}
		if updateStatus {
			fields["status"] = e.Status
		}
		if updateSort {
			fields["sort"] = e.Sort
		}
		res := tx.WithContext(ctx).Model(e).
			Where("id = ? AND project_id = ? AND NOT is_builtin", e.ID, *e.ProjectID).
			Clauses(clause.Returning{}).Updates(fields)
		if res.Error == nil && res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return res.Error
	})
}

func (m *Model) VariantHasStockMovement(ctx context.Context, projectID, variantID string) (exists bool, err error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(variantID) == "" {
		return false, nil
	}
	var count int64
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_stock_movements").
			Where("variant_id = ?", variantID).
			Limit(1).Count(&count).Error
	})
	return count > 0, err
}

// MovementTotalsRow 是流水筛选结果的合计（按方向分列的件数绝对值 + 条数）。
type MovementTotalsRow struct {
	InQty     int64 `gorm:"column:in_qty"`
	OutQty    int64 `gorm:"column:out_qty"`
	AdjustQty int64 `gorm:"column:adjust_qty"`
	RowCount  int64 `gorm:"column:row_count"`
}

// MovementTotals 按同一组过滤条件汇总入库 / 出库 / 调整件数与条数。
func (m *Model) MovementTotals(ctx context.Context, f MovementFilter) (row MovementTotalsRow, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Table("inventory_stock_movements AS mv")
		q = applyMovementFilter(q, f)
		return q.Select("COALESCE(SUM(ABS(mv.delta)) FILTER (WHERE mv.direction = 'in'), 0) AS in_qty, " +
			"COALESCE(SUM(ABS(mv.delta)) FILTER (WHERE mv.direction = 'out'), 0) AS out_qty, " +
			"COALESCE(SUM(ABS(mv.delta)) FILTER (WHERE mv.direction NOT IN ('in', 'out')), 0) AS adjust_qty, " +
			"COUNT(*) AS row_count").Scan(&row).Error
	})
	return row, err
}
