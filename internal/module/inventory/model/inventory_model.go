package inventorymodel

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

type WarehouseEntity struct {
	ID        string `gorm:"column:id;primaryKey"`
	ProjectID string `gorm:"column:project_id;not null"`
	Code      string `gorm:"column:code;not null"`
	Name      string `gorm:"column:name;not null"`
	Type      string `gorm:"column:type;not null"`
	Status    string `gorm:"column:status;not null"`
	IsDefault bool   `gorm:"column:is_default;not null"`
	Sort      int    `gorm:"column:sort;not null"`

	DeductPriority int  `gorm:"column:deduct_priority;not null"`
	Sellable       bool `gorm:"column:sellable;not null"`

	Config    json.RawMessage `gorm:"column:config;type:jsonb;not null"`
	Metadata  json.RawMessage `gorm:"column:metadata;type:jsonb;not null"`
	CreatedAt time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt time.Time       `gorm:"column:update_time;not null"`
}

func (WarehouseEntity) TableName() string { return "inventory_warehouses" }

type StockEntity struct {
	ID          string `gorm:"column:id;primaryKey"`
	ProjectID   string `gorm:"column:project_id;not null"`
	WarehouseID string `gorm:"column:warehouse_id;not null"`

	ProductID *string `gorm:"column:product_id"`
	VariantID *string `gorm:"column:variant_id"`
	SKUCode   string  `gorm:"column:sku_code;not null"`

	ExternalSKU string `gorm:"column:external_sku;not null"`

	TrackQuantity bool `gorm:"column:track_quantity;not null"`
	Quantity      int  `gorm:"column:quantity;not null"`

	ReservedQuantity int `gorm:"column:reserved_quantity;not null"`

	// 成本是主币种移动加权平均；展示字段（名称/图片/条码/预警覆盖）在 inventory_skus 主档。
	CostPrice *float64 `gorm:"column:cost_price"`

	FreightPrice *float64 `gorm:"column:freight_price;not null;default:70"`

	Status string `gorm:"column:status;not null;default:active"`
	Remark string `gorm:"column:remark;not null"`

	Metadata  json.RawMessage `gorm:"column:metadata;type:jsonb;not null"`
	CreatedAt time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt time.Time       `gorm:"column:update_time;not null"`
}

func (StockEntity) TableName() string { return "inventory_stocks" }

type StockRow struct {
	ID            string `gorm:"column:id"`
	ProjectID     string `gorm:"column:project_id"`
	WarehouseID   string `gorm:"column:warehouse_id"`
	WarehouseCode string `gorm:"column:warehouse_code"`
	WarehouseName string `gorm:"column:warehouse_name"`
	ProductID     string `gorm:"column:product_id"`
	VariantID     string `gorm:"column:variant_id"`
	SKUCode       string `gorm:"column:sku_code"`
	ExternalSKU   string `gorm:"column:external_sku"`

	TrackQuantity bool `gorm:"column:track_quantity"`
	Quantity      int  `gorm:"column:quantity"`

	ReservedQuantity int      `gorm:"column:reserved_quantity"`
	CostPrice        *float64 `gorm:"column:cost_price"`

	Name         string    `gorm:"column:sku_name"`
	ImageURL     string    `gorm:"column:sku_image_url"`
	Barcode      string    `gorm:"column:sku_barcode"`
	FreightPrice *float64  `gorm:"column:freight_price"`
	Status       string    `gorm:"column:status"`
	Remark       string    `gorm:"column:remark"`
	CreatedAt    time.Time `gorm:"column:create_time"`
	UpdatedAt    time.Time `gorm:"column:update_time"`
}

type StockFilter struct {
	ProjectID   string
	WarehouseID string
	ProductID   string
	VariantID   string
	SKUCode     string

	// ProductIDs 按商品集合过滤（库存行自带 product_id 线索列）。
	ProductIDs []string
	// VariantIDs 按变体集合过滤（库存行自带 variant_id 线索列）。
	VariantIDs []string

	ExternalSKU string
}

func PtrString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func StringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) DB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&WarehouseEntity{})
}

func (m *Model) CreateWarehouse(ctx context.Context, e *WarehouseEntity, asDefault bool) (err error) {

	if !asDefault {
		return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
			return tx.Model(&WarehouseEntity{}).Create(e).Error
		})
	}
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		if err := tx.Model(&WarehouseEntity{}).
			Where("project_id = ? AND is_default", e.ProjectID).
			Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&WarehouseEntity{}).Create(e).Error
	})
}

func (m *Model) GetWarehouse(ctx context.Context, id, projectID string) (e *WarehouseEntity, err error) {
	e = &WarehouseEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&WarehouseEntity{}).Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	})
	return e, err
}

func (m *Model) GetDefaultWarehouse(ctx context.Context, projectID string) (e *WarehouseEntity, err error) {
	e = &WarehouseEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&WarehouseEntity{}).
			Where("project_id = ? AND is_default", projectID).First(e).Error
	})
	return e, err
}

func (m *Model) CodeExists(ctx context.Context, projectID, code, excludeID string) (exists bool, err error) {

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&WarehouseEntity{}).
			Where("project_id = ? AND upper(code) = upper(?)", projectID, code)
		if excludeID != "" {
			q = q.Where("id <> ?", excludeID)
		}
		var n int64
		if cerr := q.Count(&n).Error; cerr != nil {
			return cerr
		}
		exists = n > 0
		return nil
	})
	return exists, err
}

func (m *Model) ListWarehouses(ctx context.Context, projectID string) (list []*WarehouseEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&WarehouseEntity{}).
			Order("is_default DESC, sort ASC, code ASC").Find(&list).Error
	})
	return list, err
}

func (m *Model) UpdateWarehouse(ctx context.Context, e *WarehouseEntity) (err error) {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Model(&WarehouseEntity{}).Where("id = ?", e.ID).Save(e).Error
	})
}

// LockWarehouseTx 在调用方事务内读取仓库（工程作用域已由事务持有者设置）。
func (m *Model) LockWarehouseTx(ctx context.Context, tx *gorm.DB, id, projectID string) (*WarehouseEntity, error) {
	e := &WarehouseEntity{}
	if err := tx.WithContext(ctx).Model(&WarehouseEntity{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ?", id, projectID).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

// CountNonZeroStocksTx 在调用方事务内统计有库存的 SKU 行数。
func (m *Model) CountNonZeroStocksTx(ctx context.Context, tx *gorm.DB, warehouseID, projectID string) (int64, error) {
	var n int64
	err := tx.WithContext(ctx).Model(&StockEntity{}).
		Where("warehouse_id = ? AND quantity <> 0 AND project_id = ?", warehouseID, projectID).
		Count(&n).Error
	return n, err
}

// CountMovementsByWarehouseTx 在调用方事务内统计指定仓库的历史库存流水行数。
// 用于删仓前置校验，避免级联删除清零货行时触发 inventory_stock_movements 的 append-only 触发器报错。
func (m *Model) CountMovementsByWarehouseTx(ctx context.Context, tx *gorm.DB, warehouseID, projectID string) (int64, error) {
	var n int64
	err := tx.WithContext(ctx).Model(&MovementEntity{}).
		Where("warehouse_id = ? AND project_id = ?", warehouseID, projectID).
		Count(&n).Error
	return n, err
}

// DeleteWarehouseTx 在调用方事务内删除仓库。
func (m *Model) DeleteWarehouseTx(ctx context.Context, tx *gorm.DB, id string) error {
	return tx.WithContext(ctx).Model(&WarehouseEntity{}).Where("id = ?", id).Delete(&WarehouseEntity{}).Error
}

func (m *Model) DeleteWarehouse(ctx context.Context, id, projectID string) (err error) {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&WarehouseEntity{}).
			Where("id = ?", id).Delete(&WarehouseEntity{}).Error
	})
}

func (m *Model) GetStock(ctx context.Context, id, projectID string) (e *StockEntity, err error) {
	e = &StockEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).Where("id = ?", id).First(e).Error
	})
	return e, err
}

func (m *Model) GetStockByVariantWarehouse(ctx context.Context, variantID, warehouseID, projectID string) (e *StockEntity, err error) {
	// 空变体不是合法 uuid：直接视为未命中，让调用方按 SKU 继续定位。
	if strings.TrimSpace(variantID) == "" {
		return nil, gorm.ErrRecordNotFound
	}
	e = &StockEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).
			Where("variant_id = ? AND warehouse_id = ?", variantID, warehouseID).
			Order("sku_code ASC").First(e).Error
	})
	return e, err
}

func (m *Model) GetStockScopedTx(ctx context.Context, tx *gorm.DB, id, projectID string) (e *StockEntity, err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	e = &StockEntity{}
	if gerr := tx.WithContext(ctx).Model(&StockEntity{}).
		Where("id = ?", id).First(e).Error; gerr != nil {
		return nil, gerr
	}
	return e, nil
}

// StockPatch 是库存行的语义化补丁：nil 表示本次不改该列。
type StockPatch struct {
	ExternalSKU  *string
	Remark       *string
	Status       *string
	FreightPrice *float64
}

func (p StockPatch) columns() map[string]any {
	out := map[string]any{}
	if p.ExternalSKU != nil {
		out["external_sku"] = *p.ExternalSKU
	}
	if p.Remark != nil {
		out["remark"] = *p.Remark
	}
	if p.Status != nil {
		out["status"] = *p.Status
	}
	if p.FreightPrice != nil {
		out["freight_price"] = *p.FreightPrice
	}
	return out
}

func (m *Model) UpdateStockFieldsTx(ctx context.Context, tx *gorm.DB, id, projectID string, patch StockPatch) (err error) {
	fields := patch.columns()
	if len(fields) == 0 {
		return nil
	}
	fields["update_time"] = time.Now().UTC()
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return serr
	}
	res := tx.WithContext(ctx).Model(&StockEntity{}).Where("id = ? AND project_id = ?", id, projectID).Updates(fields)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {

		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *Model) GetStockByWarehouseSKU(ctx context.Context, warehouseID, skuCode, projectID string) (e *StockEntity, err error) {
	e = &StockEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).
			Where("warehouse_id = ? AND upper(sku_code) = ?", warehouseID, strings.ToUpper(strings.TrimSpace(skuCode))).First(e).Error
	})
	return e, err
}

func (m *Model) EnsureStock(ctx context.Context, e *StockEntity) (out *StockEntity, err error) {
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		var terr error
		out, terr = m.EnsureStockTx(ctx, tx, e)
		return terr
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (m *Model) EnsureStockTx(ctx context.Context, tx *gorm.DB, e *StockEntity) (out *StockEntity, err error) {
	if err = rls.ScopeTx(tx, e.ProjectID); err != nil {
		return nil, err
	}
	existing, gerr := m.GetStockByWarehouseSKUTx(ctx, tx, e.ProjectID, e.WarehouseID, e.SKUCode)
	if gerr == nil {

		return existing, nil
	}
	if !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, gerr
	}

	normalizeStockTracking(e)
	res := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "warehouse_id"}, {Name: "sku_code"}},
		DoNothing: true,
	}).Create(e)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return m.GetStockByWarehouseSKUTx(ctx, tx, e.ProjectID, e.WarehouseID, e.SKUCode)
	}
	return e, nil
}

func normalizeStockTracking(e *StockEntity) {
	if e != nil && !e.TrackQuantity && e.Quantity != 0 {
		e.TrackQuantity = true
	}
}

// GetStockByWarehouseSKUTx 在指定事务内按仓库与 SKU 读取库存行并校验 RLS 作用域。
func (m *Model) GetStockByWarehouseSKUTx(ctx context.Context, tx *gorm.DB, projectID, warehouseID, skuCode string) (e *StockEntity, err error) {
	e = &StockEntity{}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	err = tx.WithContext(ctx).Model(&StockEntity{}).
		Where("warehouse_id = ? AND upper(sku_code) = ?", warehouseID, strings.ToUpper(strings.TrimSpace(skuCode))).First(e).Error
	return e, err
}

// LockStockScopedTx 在事务内按主键锁读库存行（FOR UPDATE），供「读-改-写」绝对值覆盖使用。
func (m *Model) LockStockScopedTx(ctx context.Context, tx *gorm.DB, id, projectID string) (e *StockEntity, err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	e = &StockEntity{}
	if gerr := tx.WithContext(ctx).Model(&StockEntity{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ?", id, projectID).First(e).Error; gerr != nil {
		return nil, gerr
	}
	return e, nil
}

// LockStockByWarehouseSKUTx 在事务内按仓库与 SKU 锁读库存行（FOR UPDATE）。
func (m *Model) LockStockByWarehouseSKUTx(ctx context.Context, tx *gorm.DB, projectID, warehouseID, skuCode string) (e *StockEntity, err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	e = &StockEntity{}
	err = tx.WithContext(ctx).Model(&StockEntity{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("warehouse_id = ? AND upper(sku_code) = ?", warehouseID, strings.ToUpper(strings.TrimSpace(skuCode))).First(e).Error
	return e, err
}

func (m *Model) CountNonZeroStocks(ctx context.Context, warehouseID, projectID string) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).
			Where("warehouse_id = ? AND quantity <> 0", warehouseID).Count(&n).Error
	})
	return n, err
}

func (m *Model) ListStockFactsByIDs(ctx context.Context, projectID string, stockIDs []string) (list []*StockFactRow, err error) {
	if len(stockIDs) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return stockRowsQuery(ctx, tx).
			Where("s.id IN ?", stockIDs).
			Order("w.is_default DESC, w.sort ASC, w.code ASC, s.sku_code ASC, s.id ASC").
			Scan(&list).Error
	})
	return list, err
}

func (m *Model) ListAllStockIDs(ctx context.Context, projectID string) (ids []string, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).Order("id ASC").Pluck("id", &ids).Error
	})
	return ids, err
}

// ListStocksByIDsTx 在事务内按库存行 ID 集合读取本工程库存行。
func (m *Model) ListStocksByIDsTx(ctx context.Context, tx *gorm.DB, projectID string, stockIDs []string) ([]*StockEntity, error) {
	if len(stockIDs) == 0 {
		return nil, nil
	}
	var out []*StockEntity
	if err := tx.WithContext(ctx).Model(&StockEntity{}).
		Where("project_id = ? AND id IN ?", projectID, stockIDs).Order("warehouse_id ASC, sku_code ASC, id ASC").Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ListStockVariantHintsByIDs 只读无锁批量读取指定库存行的 (id, variant_id) 线索映射，避免全工程扫表。
func (m *Model) ListStockVariantHintsByIDs(ctx context.Context, projectID string, stockIDs []string) ([]*StockEntity, error) {
	if len(stockIDs) == 0 {
		return nil, nil
	}
	var out []*StockEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).
			Select("id, variant_id").
			Where("project_id = ? AND id IN ?", projectID, stockIDs).
			Find(&out).Error
	})
	return out, err
}

type StockFactRow struct {
	ID               string   `gorm:"column:id"`
	WarehouseID      string   `gorm:"column:warehouse_id"`
	WarehouseCode    string   `gorm:"column:warehouse_code"`
	WarehouseName    string   `gorm:"column:warehouse_name"`
	SKUCode          string   `gorm:"column:sku_code"`
	TrackQuantity    bool     `gorm:"column:track_quantity"`
	Quantity         int      `gorm:"column:quantity"`
	ReservedQuantity int      `gorm:"column:reserved_quantity"`
	CostPrice        *float64 `gorm:"column:cost_price"`

	Name     string `gorm:"column:sku_name"`
	ImageURL string `gorm:"column:sku_image_url"`
}

type ProductWarehouseStockRow struct {
	ProductID     string   `gorm:"column:product_id"`
	WarehouseID   string   `gorm:"column:warehouse_id"`
	WarehouseCode string   `gorm:"column:warehouse_code"`
	WarehouseName string   `gorm:"column:warehouse_name"`
	SKUCode       string   `gorm:"column:sku_code"`
	TrackQuantity bool     `gorm:"column:track_quantity"`
	Quantity      int      `gorm:"column:quantity"`
	CostPrice     *float64 `gorm:"column:cost_price"`
}

func (m *Model) WarehouseStocksByProducts(ctx context.Context, projectID string, productIDs []string) (list []ProductWarehouseStockRow, err error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_stocks AS s").
			Select("s.product_id, s.warehouse_id, s.sku_code, s.track_quantity, s.quantity, s.cost_price, "+
				"w.code AS warehouse_code, w.name AS warehouse_name").
			Joins("JOIN inventory_warehouses AS w ON w.id = s.warehouse_id").
			Where("s.product_id IN ?", productIDs).
			Order("s.product_id ASC, w.is_default DESC, w.sort ASC, w.code ASC, s.sku_code ASC").
			Scan(&list).Error
	})
	return list, err
}

func stockRowsQuery(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.WithContext(ctx).Table("inventory_stocks AS s").
		Select("s.id, s.project_id, s.warehouse_id, s.product_id, s.variant_id, s.sku_code, " +
			"s.external_sku, s.track_quantity, s.quantity, s.reserved_quantity, s.cost_price, " +
			"s.freight_price, s.status, s.remark, " +
			"s.create_time, s.update_time, " +
			"k.name AS sku_name, k.image_url AS sku_image_url, k.barcode AS sku_barcode, " +
			"w.code AS warehouse_code, w.name AS warehouse_name").
		Joins("JOIN inventory_warehouses AS w ON w.id = s.warehouse_id").
		Joins("LEFT JOIN inventory_skus AS k ON k.project_id = s.project_id AND k.sku_code = s.sku_code")
}

func applyStockFilter(q *gorm.DB, f StockFilter) *gorm.DB {
	if f.ProjectID != "" {
		q = q.Where("s.project_id = ?", f.ProjectID)
	}
	if f.WarehouseID != "" {
		q = q.Where("s.warehouse_id = ?", f.WarehouseID)
	}
	if f.ProductID != "" {
		q = q.Where("s.product_id = ?", f.ProductID)
	}
	if f.VariantID != "" {
		q = q.Where("s.variant_id = ?", f.VariantID)
	}
	if len(f.ProductIDs) > 0 {
		q = q.Where("s.product_id IN ?", f.ProductIDs)
	}
	if len(f.VariantIDs) > 0 {
		q = q.Where("s.variant_id IN ?", f.VariantIDs)
	}
	if f.SKUCode != "" {
		q = q.Where("upper(s.sku_code) = ?", strings.ToUpper(f.SKUCode))
	}
	if f.ExternalSKU != "" {
		q = q.Where("s.external_sku = ?", f.ExternalSKU)
	}
	return q
}

func (m *Model) ListStockRows(ctx context.Context, f StockFilter, limit, offset int) (list []*StockRow, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := applyStockFilter(stockRowsQuery(ctx, tx), f).
			Order("w.is_default DESC, w.sort ASC, w.code ASC, s.variant_id ASC")
		if limit > 0 {
			q = q.Limit(limit).Offset(offset)
		}
		return q.Scan(&list).Error
	})
	return list, err
}

type WarehouseSKURow struct {
	ID            string  `gorm:"column:id"`
	WarehouseID   string  `gorm:"column:warehouse_id"`
	WarehouseCode string  `gorm:"column:warehouse_code"`
	WarehouseName string  `gorm:"column:warehouse_name"`
	IsDefault     bool    `gorm:"column:is_default"`
	SKUCode       string  `gorm:"column:sku_code"`
	ExternalSKU   string  `gorm:"column:external_sku"`
	ProductID     *string `gorm:"column:product_id"`
	VariantID     *string `gorm:"column:variant_id"`

	HasVariant bool `gorm:"column:has_variant"`

	Quantity         int `gorm:"column:quantity"`
	ReservedQuantity int `gorm:"column:reserved_quantity"`

	TrackQuantity bool `gorm:"column:track_quantity"`

	Name           string    `gorm:"column:sku_name"`
	ImageURL       string    `gorm:"column:sku_image_url"`
	Barcode        string    `gorm:"column:sku_barcode"`
	FreightPrice   *float64  `gorm:"column:freight_price"`
	Status         string    `gorm:"column:status"`
	Remark         string    `gorm:"column:remark"`
	CostPrice      *float64  `gorm:"column:cost_price"`
	AlertThreshold int       `gorm:"column:alert_threshold"`
	DeductPriority int       `gorm:"column:deduct_priority"`
	CreatedAt      time.Time `gorm:"column:create_time"`
	UpdatedAt      time.Time `gorm:"column:update_time"`
}

type WarehouseSKUFilter struct {
	ProjectID    string
	ID           string
	IDs          []string
	WarehouseID  string
	WarehouseIDs []string

	Keyword string

	Status string

	// ProductID 非空时只取该商品的库存行。
	ProductID string
}

func warehouseSKUsQuery(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.WithContext(ctx).Table("inventory_stocks AS s").
		Select("s.id, s.warehouse_id, s.product_id, s.variant_id, s.sku_code, s.external_sku, " +
			"s.quantity, s.reserved_quantity, s.track_quantity, " +

			"s.cost_price, s.update_time, " +
			"s.freight_price, s.status, s.remark, s.create_time, " +
			"k.name AS sku_name, k.image_url AS sku_image_url, k.barcode AS sku_barcode, " +
			"COALESCE(k.alert_fixed_threshold, 0) AS alert_threshold, " +
			"w.code AS warehouse_code, w.name AS warehouse_name, w.is_default AS is_default, " +
			"w.deduct_priority AS deduct_priority, " +
			"(s.variant_id IS NOT NULL) AS has_variant").
		Joins("JOIN inventory_warehouses AS w ON w.id = s.warehouse_id").
		Joins("LEFT JOIN inventory_skus AS k ON k.project_id = s.project_id AND k.sku_code = s.sku_code")
}

func applyWarehouseSKUFilter(q *gorm.DB, f WarehouseSKUFilter) *gorm.DB {
	if f.ProjectID != "" {
		q = q.Where("s.project_id = ?", f.ProjectID)
	}
	if id := strings.TrimSpace(f.ID); id != "" {
		q = q.Where("s.id = ?", id)
	}
	if ids := utils.MergeTrimmed("", f.IDs); len(ids) == 1 {
		q = q.Where("s.id = ?", ids[0])
	} else if len(ids) > 1 {
		q = q.Where("s.id IN ?", ids)
	}
	if whs := utils.MergeTrimmed(f.WarehouseID, f.WarehouseIDs); len(whs) == 1 {
		q = q.Where("s.warehouse_id = ?", whs[0])
	} else if len(whs) > 1 {
		q = q.Where("s.warehouse_id IN ?", whs)
	}
	if f.Status != "" {
		q = q.Where("s.status = ?", f.Status)
	}
	if pid := strings.TrimSpace(f.ProductID); pid != "" {
		q = q.Where("s.product_id = ?", pid)
	}
	if kw := f.Keyword; kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(s.sku_code ILIKE ? OR s.external_sku ILIKE ? OR k.name ILIKE ? OR k.barcode = ?)",
			like, like, like, kw)
	}
	return q
}

func (m *Model) CountWarehouseSKUs(ctx context.Context, f WarehouseSKUFilter) (total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		return applyWarehouseSKUFilter(warehouseSKUsQuery(ctx, tx), f).Count(&total).Error
	})
	return total, err
}

func (m *Model) ListWarehouseSKUs(ctx context.Context, f WarehouseSKUFilter, limit, offset int) (list []*WarehouseSKURow, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := applyWarehouseSKUFilter(warehouseSKUsQuery(ctx, tx), f).
			Order("w.is_default DESC, w.sort ASC, w.code ASC, s.sku_code ASC")
		if limit > 0 {
			q = q.Limit(limit).Offset(offset)
		}
		return q.Scan(&list).Error
	})
	return list, err
}

func (m *Model) FindStockByWarehouseSKU(ctx context.Context, projectID, warehouseID, skuCode string) (e *StockEntity, err error) {
	e = &StockEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).
			Where("warehouse_id = ? AND upper(sku_code) = ?", warehouseID, strings.ToUpper(strings.TrimSpace(skuCode))).First(e).Error
	})
	return e, err
}

func (m *Model) SetExternalSKUByVariantWarehouse(ctx context.Context, projectID, warehouseID, variantID, externalSKU string) (affected int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.WithContext(ctx).Model(&StockEntity{}).
			Where("warehouse_id = ? AND variant_id = ?", warehouseID, variantID).
			Update("external_sku", externalSKU)
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		return nil
	})
	return affected, err
}

func (m *Model) StockSKUCodeExists(ctx context.Context, projectID, warehouseID, skuCode, excludeVariantID string) (exists bool, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&StockEntity{}).
			Where("warehouse_id = ? AND upper(sku_code) = ?", warehouseID, strings.ToUpper(strings.TrimSpace(skuCode)))
		if excludeVariantID != "" {
			q = q.Where("variant_id <> ?", excludeVariantID)
		}
		var n int64
		if cerr := q.Count(&n).Error; cerr != nil {
			return cerr
		}
		exists = n > 0
		return nil
	})
	return exists, err
}

func (m *Model) ExternalSKUProductConflict(ctx context.Context, projectID, warehouseID, externalSKU, excludeProductID string) (owner string, err error) {
	if externalSKU == "" {
		return "", nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&StockEntity{}).
			Where("warehouse_id = ? AND external_sku = ?", warehouseID, externalSKU)
		if excludeProductID != "" {
			q = q.Where("product_id <> ?", excludeProductID)
		}
		var ids []string
		if qerr := q.Order("product_id ASC").Limit(1).Pluck("product_id", &ids).Error; qerr != nil {
			return qerr
		}
		if len(ids) > 0 {
			owner = ids[0]
		}
		return nil
	})
	return owner, err
}

// UpdateWarehouseTx 在调用方事务内整行保存仓库。
func (m *Model) UpdateWarehouseTx(ctx context.Context, tx *gorm.DB, e *WarehouseEntity) error {
	return tx.WithContext(ctx).Model(&WarehouseEntity{}).Where("id = ?", e.ID).Save(e).Error
}

// SetDefaultWarehouseTx 在调用方事务内先把同工程其它仓库置为非默认，再把目标置为默认。
//
// 两步必须在同一事务：分开提交会让「旧默认已清、新默认未置」的中间态对外可见，
// 并发下还会撞上 uq_inventory_warehouses_project_default。
func (m *Model) SetDefaultWarehouseTx(ctx context.Context, tx *gorm.DB, projectID, id string) error {
	if err := tx.WithContext(ctx).Model(&WarehouseEntity{}).
		Where("project_id = ? AND is_default AND id <> ?", projectID, id).
		Update("is_default", false).Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).Model(&WarehouseEntity{}).Where("id = ?", id).Update("is_default", true).Error
}

// CodeExistsTx 在调用方事务内复核仓库编码是否已被同工程其它仓库占用。
func (m *Model) CodeExistsTx(ctx context.Context, tx *gorm.DB, projectID, code, excludeID string) (bool, error) {
	q := tx.WithContext(ctx).Model(&WarehouseEntity{}).Where("project_id = ? AND code = ?", projectID, code)
	if excludeID != "" {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// CountWarehousesTx 在调用方事务内统计本工程仓库数（判断新建是否应成为默认）。
func (m *Model) CountWarehousesTx(ctx context.Context, tx *gorm.DB, projectID string) (int64, error) {
	var n int64
	err := tx.WithContext(ctx).Model(&WarehouseEntity{}).Where("project_id = ?", projectID).Count(&n).Error
	return n, err
}

// CreateWarehouseTx 在调用方事务内建仓库；置默认时同事务内先清掉旧默认。
func (m *Model) CreateWarehouseTx(ctx context.Context, tx *gorm.DB, e *WarehouseEntity, asDefault bool) error {
	if asDefault {
		if err := tx.WithContext(ctx).Model(&WarehouseEntity{}).
			Where("project_id = ? AND is_default", e.ProjectID).
			Update("is_default", false).Error; err != nil {
			return err
		}
	}
	return tx.WithContext(ctx).Create(e).Error
}

// ListStocksBySKUCodesTx 取一批 SKU 在所有仓的库存行（含仓的扣减优先级），供跨仓预占规划。
func (m *Model) ListStocksBySKUCodesTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string) (
	[]*WarehouseSKURow, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	out := make([]*WarehouseSKURow, 0, len(codes)*4)
	err := tx.WithContext(ctx).Table("inventory_stocks AS s").
		Select("s.id, s.warehouse_id, s.sku_code, s.quantity, s.reserved_quantity, s.track_quantity, "+
			"s.cost_price, w.code AS warehouse_code, w.name AS warehouse_name, "+
			"w.deduct_priority AS deduct_priority, w.sort AS warehouse_sort").
		Joins("JOIN inventory_warehouses AS w ON w.id = s.warehouse_id AND w.status = 'active'").
		Where("s.project_id = ? AND s.status = 'active' AND upper(s.sku_code) IN ?", projectID, codes).
		Order("w.deduct_priority ASC, w.sort ASC, w.id ASC").Scan(&out).Error
	return out, err
}

// SKUSimpleRow 是预警引擎需要的 SKU 主档精简行。
type SKUSimpleRow struct {
	SKUCode             string `gorm:"column:sku_code"`
	Name                string `gorm:"column:name"`
	AlertFixedThreshold int    `gorm:"column:alert_fixed_threshold"`
	AlertLeadDays       int    `gorm:"column:alert_lead_days"`
	AlertSafetyDays     int    `gorm:"column:alert_safety_days"`
	AlertDisabled       bool   `gorm:"column:alert_disabled"`
	Status              string `gorm:"column:status"`
}

func (m *Model) ListSKUSimple(ctx context.Context, projectID string) ([]*SKUSimpleRow, error) {
	var out []*SKUSimpleRow
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_skus").
			Select("sku_code, name, alert_fixed_threshold, alert_lead_days, alert_safety_days, alert_disabled, status").
			Where("project_id = ? AND status = 'active'", projectID).
			Scan(&out).Error
	})
	return out, err
}

// ListStockEntitiesBySKUsTx 取某批 SKU 在各仓的库存行（StockEntity 形态，供变更事务合并已有行）。
func (m *Model) ListStockEntitiesBySKUsTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string) (
	[]*StockEntity, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	out := make([]*StockEntity, 0, len(codes)*2)
	err := tx.WithContext(ctx).Model(&StockEntity{}).
		Where("project_id = ? AND upper(sku_code) IN ?", projectID, codes).Find(&out).Error
	return out, err
}
