package purchasemodel

import (
	"context"
	"strings"
	"time"

	json "go_wp/pkg/jsonx"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

type PurchaseOrderEntity struct {
	ID          string          `gorm:"column:id;primaryKey"`
	ProjectID   string          `gorm:"column:project_id;not null"`
	Code        string          `gorm:"column:code;not null"`
	SourceID    string          `gorm:"column:source_id;not null"`
	WarehouseID string          `gorm:"column:warehouse_id;not null"`
	Status      string          `gorm:"column:status;not null"`
	OrderedAt   time.Time       `gorm:"column:ordered_at;not null"`
	ExpectedAt  *time.Time      `gorm:"column:expected_at"`
	Remark      string          `gorm:"column:remark;not null"`
	OperatorID  string          `gorm:"column:operator_id;not null"`
	Metadata    json.RawMessage `gorm:"column:metadata;type:jsonb;not null"`

	// ShippingFee / TaxFee / OtherFee 是整单额外费用（元）：收货时按件数分摊进单位到岸成本，
	// 不直接改任何行单价（行单价仍是供货商报价）。
	ShippingFee float64 `gorm:"column:shipping_fee;not null;default:0"`
	TaxFee      float64 `gorm:"column:tax_fee;not null;default:0"`
	OtherFee    float64 `gorm:"column:other_fee;not null;default:0"`

	// 阶段 C：币种与冻结汇率、主币种金额、付款状态（独立于订单状态）、完结冻结时刻与设置快照。
	Currency                  string     `gorm:"column:currency;not null"`
	FXRate                    *float64   `gorm:"column:fx_rate"`
	FXRateID                  *int64     `gorm:"column:fx_rate_id"`
	BaseTotal                 float64    `gorm:"column:base_total;not null"`
	PaymentStatus             string     `gorm:"column:payment_status;not null"`
	FrozenAt                  *time.Time `gorm:"column:frozen_at"`
	PaymentTermDaysSnapshot   int        `gorm:"column:payment_term_days_snapshot;not null"`
	AllocMethodSnapshot       string     `gorm:"column:alloc_method_snapshot;not null"`
	MatchTolerancePctSnapshot int        `gorm:"column:match_tolerance_pct_snapshot;not null"`

	CreatedAt time.Time `gorm:"column:create_time;not null"`
	UpdatedAt time.Time `gorm:"column:update_time;not null"`
}

func (PurchaseOrderEntity) TableName() string { return "inventory_purchase_orders" }

type PurchaseLineEntity struct {
	ID               string          `gorm:"column:id;primaryKey"`
	OrderID          string          `gorm:"column:order_id;not null"`
	ProjectID        string          `gorm:"column:project_id;not null"`
	SKUCode          string          `gorm:"column:sku_code;not null"`
	Quantity         int             `gorm:"column:quantity;not null"`
	ReceivedQuantity int             `gorm:"column:received_quantity;not null"`
	UnitPrice        float64         `gorm:"column:unit_price;not null"`
	Sort             int             `gorm:"column:sort;not null"`
	Remark           string          `gorm:"column:remark;not null"`
	Metadata         json.RawMessage `gorm:"column:metadata;type:jsonb;not null"`
	CreatedAt        time.Time       `gorm:"column:create_time;not null"`
	UpdatedAt        time.Time       `gorm:"column:update_time;not null"`
}

func (PurchaseLineEntity) TableName() string { return "inventory_purchase_order_lines" }

type PurchaseOrderFilter struct {
	ProjectID string
	Status    string
	Statuses  []string
	SourceID  string
	SourceIDs []string
	Keyword   string
	// IDs 非 nil 时只查这些采购单；空切片表示没有可见项。
	IDs []string
}

type PurchaseOrderRow struct {
	FrozenAt         *time.Time `gorm:"column:frozen_at"`
	ID               string     `gorm:"column:id"`
	ProjectID        string     `gorm:"column:project_id"`
	Code             string     `gorm:"column:code"`
	SourceID         string     `gorm:"column:source_id"`
	SourceName       string     `gorm:"column:source_name"`
	SourceType       string     `gorm:"column:source_type"`
	WarehouseID      string     `gorm:"column:warehouse_id"`
	WarehouseName    string     `gorm:"-"`
	Status           string     `gorm:"column:status"`
	OrderedAt        time.Time  `gorm:"column:ordered_at"`
	ExpectedAt       *time.Time `gorm:"column:expected_at"`
	Remark           string     `gorm:"column:remark"`
	OperatorID       string     `gorm:"column:operator_id"`
	TotalQuantity    int        `gorm:"column:total_quantity"`
	ReceivedQuantity int        `gorm:"column:received_quantity"`
	CreatedAt        time.Time  `gorm:"column:create_time"`
	UpdatedAt        time.Time  `gorm:"column:update_time"`
}

func (m *Model) CreatePurchaseOrderTx(ctx context.Context, tx *gorm.DB, e *PurchaseOrderEntity, lines []*PurchaseLineEntity) (err error) {

	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	if err = tx.WithContext(ctx).Create(e).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}
	return tx.WithContext(ctx).CreateInBatches(&lines, 100).Error
}

func (m *Model) GetPurchaseOrder(ctx context.Context, id, projectID string) (e *PurchaseOrderEntity, err error) {
	e = &PurchaseOrderEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	})
	return e, err
}

// ListPurchaseOrdersByIDs 按 ID 批量读取当前工程下的采购单（去重 + 空切片早退 + 单次 IN 查询）。
func (m *Model) ListPurchaseOrdersByIDs(ctx context.Context, ids []string, projectID string) ([]*PurchaseOrderEntity, error) {
	clean := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return nil, nil
	}
	out := make([]*PurchaseOrderEntity, 0, len(clean))
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
			Where("project_id = ? AND id IN ?", projectID, clean).
			Find(&out).Error
	})
	return out, err
}

func (m *Model) LockPurchaseOrderTx(ctx context.Context, tx *gorm.DB, id, projectID string) (e *PurchaseOrderEntity, err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	e = &PurchaseOrderEntity{}
	err = tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ?", id, projectID).First(e).Error
	return e, err
}

func (m *Model) PurchaseCodeExists(ctx context.Context, projectID, code, excludeID string) (exists bool, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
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
	if err != nil {
		return false, err
	}
	return exists, nil
}

func (m *Model) UpdatePurchaseOrderTx(ctx context.Context, tx *gorm.DB, e *PurchaseOrderEntity) (err error) {
	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).Where("id = ?", e.ID).Save(e).Error
}

// UpdatePurchaseOrderEditTx 只写「编辑表单」涉及的列，不整行覆盖：
// 并发的收货/冻结/付款流转写的 status 之外的列（payment_status、frozen_at 等）不会被旧快照冲回。
func (m *Model) UpdatePurchaseOrderEditTx(ctx context.Context, tx *gorm.DB, e *PurchaseOrderEntity) (err error) {
	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).Where("id = ? AND project_id = ?", e.ID, e.ProjectID).
		Select("SourceID", "WarehouseID", "ExpectedAt", "Remark", "OperatorID", "Metadata",
			"ShippingFee", "TaxFee", "OtherFee", "Status", "FXRate", "FXRateID", "BaseTotal", "UpdatedAt").
		Updates(e).Error
}

func (m *Model) UpdatePurchaseOrderStatusTx(ctx context.Context, tx *gorm.DB, id, status string, projectID string, at time.Time) (err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return serr
	}
	return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "update_time": at}).Error
}

func applyPurchaseOrderFilter(q *gorm.DB, f PurchaseOrderFilter) *gorm.DB {
	if f.ProjectID != "" {
		q = q.Where("o.project_id = ?", f.ProjectID)
	}
	if len(f.Statuses) > 0 {
		q = q.Where("o.status IN ?", f.Statuses)
	} else if f.Status != "" {
		q = q.Where("o.status = ?", f.Status)
	}
	if len(f.SourceIDs) > 0 {
		q = q.Where("o.source_id IN ?", f.SourceIDs)
	} else if f.SourceID != "" {
		q = q.Where("o.source_id = ?", f.SourceID)
	}
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		q = q.Where("o.code ILIKE ? OR o.remark ILIKE ?", like, like)
	}
	if f.IDs != nil {
		if len(f.IDs) == 0 {
			return q.Where("1 = 0")
		}
		q = q.Where("o.id IN ?", f.IDs)
	}
	return q
}

func (m *Model) purchaseOrderRows(db *gorm.DB) *gorm.DB {
	return db.Table("inventory_purchase_orders AS o").
		Select("o.id, o.project_id, o.code, o.source_id, o.warehouse_id, o.status, o.frozen_at, " +
			"o.ordered_at, o.expected_at, o.remark, o.operator_id, o.create_time, o.update_time, " +
			"s.name AS source_name, s.type AS source_type, " +
			"COALESCE(agg.total_quantity, 0) AS total_quantity, " +
			"COALESCE(agg.received_quantity, 0) AS received_quantity").
		Joins("JOIN inventory_sources AS s ON s.id = o.source_id").
		Joins("LEFT JOIN (SELECT order_id, SUM(quantity) AS total_quantity, " +
			"SUM(received_quantity) AS received_quantity FROM inventory_purchase_order_lines GROUP BY order_id) " +
			"AS agg ON agg.order_id = o.id")
}

func (m *Model) ListPurchaseOrderRows(ctx context.Context, f PurchaseOrderFilter, limit, offset int) (list []*PurchaseOrderRow, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := applyPurchaseOrderFilter(m.purchaseOrderRows(tx.WithContext(ctx)), f).
			Order("o.ordered_at DESC, o.code ASC")
		if limit > 0 {
			q = q.Limit(limit).Offset(offset)
		}
		return q.Scan(&list).Error
	})
	return list, err
}

func (m *Model) CountPurchaseOrders(ctx context.Context, f PurchaseOrderFilter) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Table("inventory_purchase_orders AS o")
		return applyPurchaseOrderFilter(q, f).Count(&n).Error
	})
	return n, err
}

func (m *Model) ListPurchaseLines(ctx context.Context, orderID, projectID string) (list []*PurchaseLineEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseLineEntity{}).Where("order_id = ?", orderID).
			Order("sort ASC, create_time ASC").Find(&list).Error
	})
	return list, err
}

func (m *Model) ListPurchaseLinesTx(ctx context.Context, tx *gorm.DB, orderID, projectID string) (list []*PurchaseLineEntity, err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	err = tx.WithContext(ctx).Model(&PurchaseLineEntity{}).Where("order_id = ?", orderID).
		Order("sort ASC, create_time ASC").Find(&list).Error
	return list, err
}

func (m *Model) ListPurchaseLinesByOrders(ctx context.Context, orderIDs []string, projectID string) (list []*PurchaseLineEntity, err error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseLineEntity{}).Where("order_id IN ?", orderIDs).
			Order("order_id ASC, sort ASC, create_time ASC").Find(&list).Error
	})
	return list, err
}

func (m *Model) ReplacePurchaseLinesTx(ctx context.Context, tx *gorm.DB, orderID, projectID string, lines []*PurchaseLineEntity) (err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return serr
	}
	if err = tx.WithContext(ctx).Model(&PurchaseLineEntity{}).
		Where("order_id = ?", orderID).Delete(&PurchaseLineEntity{}).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}
	return tx.WithContext(ctx).CreateInBatches(&lines, 100).Error
}

func (m *Model) IncrPurchaseLineReceivedTx(ctx context.Context, tx *gorm.DB, lineID string, delta int, projectID string, at time.Time) (rows int64, err error) {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return 0, serr
	}
	res := tx.WithContext(ctx).Model(&PurchaseLineEntity{}).
		Where("id = ? AND received_quantity + ? <= quantity", lineID, delta).
		Updates(map[string]any{
			"received_quantity": gorm.Expr("received_quantity + ?", delta),
			"update_time":       at,
		})
	return res.RowsAffected, res.Error
}

// FreezePurchaseOrderTx 完结冻结采购单：写入 frozen_at。触发器只在 OLD.frozen_at 已非空时拒绝，
// 因此首次冻结（未冻结 → 已冻结）是允许的一次性动作，之后再改一律被拒。
func (m *Model) FreezePurchaseOrderTx(ctx context.Context, tx *gorm.DB, id, projectID string, at time.Time) error {
	return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
		Where("id = ? AND project_id = ? AND frozen_at IS NULL", id, projectID).
		Updates(map[string]any{"frozen_at": at, "update_time": at}).Error
}

// ClosePurchaseOrderTx 关单：置 cancelled 并冻结（未到货份额记入采购差异，不回改库存成本）。
func (m *Model) ClosePurchaseOrderTx(ctx context.Context, tx *gorm.DB, id, projectID string, at time.Time) error {
	return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
		Where("id = ? AND project_id = ? AND frozen_at IS NULL", id, projectID).
		Updates(map[string]any{
			"status": "cancelled", "frozen_at": at, "update_time": at,
		}).Error
}

// UpdatePurchaseOrderRemarkTx 只改备注（关单理由等），不动冻结列。
func (m *Model) UpdatePurchaseOrderRemarkTx(ctx context.Context, tx *gorm.DB, id, projectID, remark string, at time.Time) error {
	return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
		Where("id = ? AND project_id = ?", id, projectID).
		Updates(map[string]any{"remark": remark, "update_time": at}).Error
}

// ListOrdersInRange 列出区间内创建的有效采购单（排除草稿与已取消，供采购概览统计）。
func (m *Model) ListOrdersInRange(ctx context.Context, projectID string, from, to time.Time) (
	[]*PurchaseOrderEntity, error) {
	out := make([]*PurchaseOrderEntity, 0, 64)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&PurchaseOrderEntity{}).
			Where("project_id = ? AND status NOT IN ('draft','cancelled') AND create_time >= ? AND create_time < ?", projectID, from, to).
			Find(&out).Error
	})
	return out, err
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
		// 过滤草稿/已取消单据，并按订单冻结汇率统一折算为主币种单价，避免多币种原币混算。
		const baseUnitPrice = "l.unit_price * COALESCE(NULLIF(o.fx_rate, 0), 1)"
		return tx.WithContext(ctx).Table("inventory_purchase_order_lines AS l").
			Select(`upper(l.sku_code) AS sku_code, MIN(`+baseUnitPrice+`) AS min_price,
				MAX(`+baseUnitPrice+`) AS max_price,
				(ARRAY_AGG(`+baseUnitPrice+` ORDER BY l.create_time DESC))[1] AS last_price`).
			Joins("JOIN inventory_purchase_orders AS o ON o.id = l.order_id AND o.project_id = l.project_id").
			Where("l.project_id = ? AND o.status NOT IN ('draft','cancelled') AND o.create_time >= ? AND o.create_time < ?", projectID, from, to).
			Group("upper(l.sku_code)").Order("sku_code ASC").Limit(20).Scan(&out).Error
	})
	return out, err
}
