package inventorymodel

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// SKUEntity 是 inventory_skus 主档的一行。
type SKUEntity struct {
	ID                  string    `gorm:"column:id;primaryKey"`
	ProjectID           string    `gorm:"column:project_id;not null"`
	SKUCode             string    `gorm:"column:sku_code;not null"`
	Name                string    `gorm:"column:name;not null"`
	ImageURL            string    `gorm:"column:image_url;not null"`
	Barcode             string    `gorm:"column:barcode;not null"`
	SpecValue           string    `gorm:"column:spec_value;not null"`
	Unit                string    `gorm:"column:unit;not null"`
	AlertFixedThreshold int       `gorm:"column:alert_fixed_threshold;not null"`
	AlertLeadDays       int       `gorm:"column:alert_lead_days;not null"`
	AlertSafetyDays     int       `gorm:"column:alert_safety_days;not null"`
	AlertDisabled       bool      `gorm:"column:alert_disabled;not null"`
	Status              string    `gorm:"column:status;not null"`
	Remark              string    `gorm:"column:remark;not null"`
	CreateTime          time.Time `gorm:"column:create_time;not null"`
	UpdateTime          time.Time `gorm:"column:update_time;not null"`
}

func (SKUEntity) TableName() string { return "inventory_skus" }

// SKUFilter 是 SKU 主档列表筛选。
type SKUFilter struct {
	ProjectID string
	Keyword   string
	Status    string
}

func (m *Model) ListSKUs(ctx context.Context, f SKUFilter, limit, offset int) ([]*SKUEntity, error) {
	out := make([]*SKUEntity, 0, limit)
	err := rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&SKUEntity{}).Where("project_id = ?", f.ProjectID)
		if f.Status != "" {
			q = q.Where("status = ?", f.Status)
		}
		if kw := strings.TrimSpace(f.Keyword); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("(sku_code ILIKE ? OR name ILIKE ? OR barcode = ?)", like, like, kw)
		}
		return q.Order("sku_code ASC").Limit(limit).Offset(offset).Find(&out).Error
	})
	return out, err
}

func (m *Model) CountSKUs(ctx context.Context, f SKUFilter) (int64, error) {
	var n int64
	err := rls.InProjectScope(ctx, m.db, f.ProjectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&SKUEntity{}).Where("project_id = ?", f.ProjectID)
		if f.Status != "" {
			q = q.Where("status = ?", f.Status)
		}
		if kw := strings.TrimSpace(f.Keyword); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("(sku_code ILIKE ? OR name ILIKE ? OR barcode = ?)", like, like, kw)
		}
		return q.Count(&n).Error
	})
	return n, err
}

func (m *Model) GetSKU(ctx context.Context, projectID, skuCode string) (*SKUEntity, error) {
	e := &SKUEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SKUEntity{}).
			Where("project_id = ? AND sku_code = ?", projectID, strings.TrimSpace(skuCode)).First(e).Error
	})
	return e, err
}

func (m *Model) GetSKUTx(ctx context.Context, tx *gorm.DB, projectID, skuCode string) (*SKUEntity, error) {
	e := &SKUEntity{}
	err := tx.WithContext(ctx).Model(&SKUEntity{}).
		Where("project_id = ? AND sku_code = ?", projectID, strings.TrimSpace(skuCode)).First(e).Error
	return e, err
}

// ListSKUsByCodes 批量读取一组 SKU 主档（空切片早退 + 去重 + 一次 IN 查询）。
func (m *Model) ListSKUsByCodes(ctx context.Context, projectID string, codes []string) (map[string]*SKUEntity, error) {
	out := make(map[string]*SKUEntity, len(codes))
	clean := make([]string, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, raw := range codes {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		clean = append(clean, c)
	}
	if len(clean) == 0 {
		return out, nil
	}
	var rows []*SKUEntity
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SKUEntity{}).
			Where("project_id = ? AND sku_code IN ?", projectID, clean).
			Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.SKUCode] = r
	}
	return out, nil
}

func (m *Model) CreateSKU(ctx context.Context, e *SKUEntity) error {
	return rls.InProjectScope(ctx, m.db, e.ProjectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Create(e).Error
	})
}

// SKUPatch 是 SKU 主档的语义化补丁：nil 表示本次不改该列。
// 用结构体而不是列名 map，调用方不再把数据库列名写进 service。
type SKUPatch struct {
	Name                *string
	ImageURL            *string
	Barcode             *string
	SpecValue           *string
	Unit                *string
	AlertFixedThreshold *int
	AlertLeadDays       *int
	AlertSafetyDays     *int
	AlertDisabled       *bool
	Remark              *string
	Status              *string
}

func (p SKUPatch) columns() map[string]any {
	out := map[string]any{}
	setString := func(col, val string) { out[col] = val }
	if p.Name != nil {
		setString("name", *p.Name)
	}
	if p.ImageURL != nil {
		setString("image_url", *p.ImageURL)
	}
	if p.Barcode != nil {
		setString("barcode", *p.Barcode)
	}
	if p.SpecValue != nil {
		setString("spec_value", *p.SpecValue)
	}
	if p.Unit != nil {
		setString("unit", *p.Unit)
	}
	if p.AlertFixedThreshold != nil {
		out["alert_fixed_threshold"] = *p.AlertFixedThreshold
	}
	if p.AlertLeadDays != nil {
		out["alert_lead_days"] = *p.AlertLeadDays
	}
	if p.AlertSafetyDays != nil {
		out["alert_safety_days"] = *p.AlertSafetyDays
	}
	if p.AlertDisabled != nil {
		out["alert_disabled"] = *p.AlertDisabled
	}
	if p.Remark != nil {
		setString("remark", *p.Remark)
	}
	if p.Status != nil {
		setString("status", *p.Status)
	}
	return out
}

func (m *Model) UpdateSKU(ctx context.Context, projectID, skuCode string, patch SKUPatch) error {
	updates := patch.columns()
	if len(updates) == 0 {
		return nil
	}
	updates["update_time"] = time.Now().UTC()
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&SKUEntity{}).
			Where("project_id = ? AND sku_code = ?", projectID, skuCode).Updates(updates).Error
	})
}

// IsSKUReferenced 判断该 SKU 是否被任何实体引用（库存行 / 采购行 / 商品变量 / 订单快照）。
// 被引用后编码禁改、禁物理删除。这里只查本模块能看到的库存行；其他域的引用由各域在自己的
// DocSpec / 校验里承担，不跨模块直查别表。
func (m *Model) StockRowsBySKU(ctx context.Context, projectID, skuCode string) (int64, error) {
	var n int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&StockEntity{}).
			Where("project_id = ? AND sku_code = ?", projectID, skuCode).Count(&n).Error
	})
	return n, err
}

// WarehousesSellable 返回参与销售且启用的仓 id 集合（可售计算用）。
func (m *Model) SellableWarehouseIDs(ctx context.Context, projectID string) (map[string]bool, error) {
	var rows []struct {
		ID string `gorm:"column:id"`
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_warehouses").
			Select("id").Where("project_id = ? AND status = 'active' AND sellable", projectID).
			Scan(&rows).Error
	})
	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		out[r.ID] = true
	}
	return out, err
}

// StockRowsBySKUTx 取某 SKU 在所有仓的库存行（分仓明细，供可售聚合）。
func (m *Model) StockRowsBySKUTx(ctx context.Context, tx *gorm.DB, projectID, skuCode string) ([]*StockEntity, error) {
	out := make([]*StockEntity, 0, 8)
	err := tx.WithContext(ctx).Model(&StockEntity{}).
		Where("project_id = ? AND sku_code = ?", projectID, strings.TrimSpace(skuCode)).
		Order("warehouse_id ASC").Find(&out).Error
	return out, err
}

// DeleteSKURow 物理删除未被引用的 SKU 主档。
func (m *Model) DeleteSKURow(ctx context.Context, projectID, skuCode string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Where("project_id = ? AND sku_code = ?", projectID, skuCode).
			Delete(&SKUEntity{}).Error
	})
}

// ListSKUsByCodesTx 按编码集合读取 SKU 主档。
func (m *Model) ListSKUsByCodesTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string) ([]*SKUEntity, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	var out []*SKUEntity
	err := tx.WithContext(ctx).Where("project_id = ? AND sku_code IN ?", projectID, codes).Order("sku_code").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&out).Error
	return out, err
}

// ReferencedSKUCodesTx 查询在库存及业务单据中被引用过的 SKU 编码集合。
func (m *Model) ReferencedSKUCodesTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string) (map[string]bool, error) {
	used := make(map[string]bool)
	if len(codes) == 0 {
		return used, nil
	}
	tables := []string{
		"inventory_stocks",
		"inventory_stock_movements",
		"inventory_outbound_order_items",
		"inventory_return_inbound_items",
	}
	for _, table := range tables {
		var hit []string
		err := tx.WithContext(ctx).Table(table).
			Select("DISTINCT sku_code").
			Where("project_id = ? AND sku_code IN ?", projectID, codes).
			Pluck("sku_code", &hit).Error
		if err != nil {
			return nil, err
		}
		for _, c := range hit {
			used[strings.ToUpper(strings.TrimSpace(c))] = true
		}
	}
	// inventory_transfer_items 不含 project_id 列，需 JOIN inventory_transfers 过滤工程归属。
	var transferHit []string
	if err := tx.WithContext(ctx).Table("inventory_transfer_items AS ti").
		Joins("JOIN inventory_transfers AS t ON t.id = ti.transfer_id").
		Select("DISTINCT ti.sku_code").
		Where("t.project_id = ? AND ti.sku_code IN ?", projectID, codes).
		Pluck("ti.sku_code", &transferHit).Error; err != nil {
		return nil, err
	}
	for _, c := range transferHit {
		used[strings.ToUpper(strings.TrimSpace(c))] = true
	}
	return used, nil
}

// DeleteSKUsByCodesTx 批量物理删除未被引用的 SKU 主档。
func (m *Model) DeleteSKUsByCodesTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string) (int64, error) {
	if len(codes) == 0 {
		return 0, nil
	}
	res := tx.WithContext(ctx).Where("project_id = ? AND sku_code IN ?", projectID, codes).Delete(&SKUEntity{})
	return res.RowsAffected, res.Error
}

// UpsertAlertThresholdBatchTx 批量设置 SKU 安全库存预警阈值；缺失主档时补齐默认主档。
func (m *Model) UpsertAlertThresholdBatchTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string, threshold int, now time.Time) (int64, error) {
	if len(codes) == 0 {
		return 0, nil
	}
	existing, err := m.ListSKUsByCodesTx(ctx, tx, projectID, codes)
	if err != nil {
		return 0, err
	}
	byCode := make(map[string]*SKUEntity, len(existing))
	for _, e := range existing {
		if e != nil {
			byCode[strings.ToUpper(strings.TrimSpace(e.SKUCode))] = e
		}
	}
	var updated int64
	for _, raw := range codes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		if cur, ok := byCode[code]; ok {
			res := tx.WithContext(ctx).Model(&SKUEntity{}).
				Where("id = ? AND project_id = ?", cur.ID, projectID).
				Select("alert_fixed_threshold", "update_time").
				Updates(&SKUEntity{AlertFixedThreshold: threshold, UpdateTime: now})
			if res.Error != nil {
				return updated, res.Error
			}
			updated += res.RowsAffected
			continue
		}
		row := &SKUEntity{
			ID:                  uuid.NewString(),
			ProjectID:           projectID,
			SKUCode:             code,
			AlertFixedThreshold: threshold,
			Status:              "active",
			CreateTime:          now,
			UpdateTime:          now,
		}
		if err := m.CreateSKUTx(ctx, tx, row); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

// InventorySettingsEntity 是 inventory_settings 的一行。
type InventorySettingsEntity struct {
	ID                     string    `gorm:"column:id;primaryKey"`
	ProjectID              string    `gorm:"column:project_id;not null"`
	AlertEnabled           bool      `gorm:"column:alert_enabled;not null"`
	DefaultLeadDays        int       `gorm:"column:default_lead_days;not null"`
	DefaultSafetyDays      int       `gorm:"column:default_safety_days;not null"`
	ReplenishCycleDays     int       `gorm:"column:replenish_cycle_days;not null"`
	OverstockDays          int       `gorm:"column:overstock_days;not null"`
	StatWindowDays         int       `gorm:"column:stat_window_days;not null"`
	MinHistoryDays         int       `gorm:"column:min_history_days;not null"`
	InTransitIncluded      bool      `gorm:"column:in_transit_included;not null"`
	FallbackThreshold      int       `gorm:"column:fallback_threshold;not null"`
	RequireShipVoucher     bool      `gorm:"column:require_ship_voucher;not null"`
	RequireTransferVoucher bool      `gorm:"column:require_transfer_voucher;not null"`
	RequireReturnVoucher   bool      `gorm:"column:require_return_voucher;not null"`
	RequireRevalVoucher    bool      `gorm:"column:require_reval_voucher;not null"`
	CreateTime             time.Time `gorm:"column:create_time;not null"`
	UpdateTime             time.Time `gorm:"column:update_time;not null"`
}

func (InventorySettingsEntity) TableName() string { return "inventory_settings" }

func (m *Model) GetInventorySettings(ctx context.Context, projectID string) (*InventorySettingsEntity, error) {
	e := &InventorySettingsEntity{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&InventorySettingsEntity{}).
			Where("project_id = ?", projectID).First(e).Error
	})
	return e, err
}

func (m *Model) UpsertInventorySettingsTx(ctx context.Context, tx *gorm.DB, e *InventorySettingsEntity) error {
	if serr := rls.ScopeTx(tx, e.ProjectID); serr != nil {
		return serr
	}
	var existing InventorySettingsEntity
	gerr := tx.WithContext(ctx).Model(&InventorySettingsEntity{}).
		Where("project_id = ?", e.ProjectID).First(&existing).Error
	if gerr != nil {
		return tx.WithContext(ctx).Create(e).Error
	}
	return tx.WithContext(ctx).Model(&InventorySettingsEntity{}).
		Where("project_id = ?", e.ProjectID).
		Updates(map[string]any{
			"alert_enabled":            e.AlertEnabled,
			"default_lead_days":        e.DefaultLeadDays,
			"default_safety_days":      e.DefaultSafetyDays,
			"replenish_cycle_days":     e.ReplenishCycleDays,
			"overstock_days":           e.OverstockDays,
			"stat_window_days":         e.StatWindowDays,
			"min_history_days":         e.MinHistoryDays,
			"in_transit_included":      e.InTransitIncluded,
			"fallback_threshold":       e.FallbackThreshold,
			"require_ship_voucher":     e.RequireShipVoucher,
			"require_transfer_voucher": e.RequireTransferVoucher,
			"require_return_voucher":   e.RequireReturnVoucher,
			"require_reval_voucher":    e.RequireRevalVoucher,
			"update_time":              time.Now().UTC(),
		}).Error
}

// SKUStockSum 是某 SKU 在所有可售仓的库存合计。
type SKUStockSum struct {
	SKUCode   string `gorm:"column:sku_code"`
	OnHand    int    `gorm:"column:on_hand"`
	Reserved  int    `gorm:"column:reserved"`
	Available int    `gorm:"column:available"`
}

func (m *Model) SKUStockSums(ctx context.Context, projectID string) (map[string]SKUStockSum, error) {
	var rows []SKUStockSum
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_stocks AS s").
			Select("s.sku_code, SUM(s.quantity) AS on_hand, SUM(s.reserved_quantity) AS reserved, "+
				"SUM(GREATEST(s.quantity - s.reserved_quantity, 0)) AS available").
			Joins("JOIN inventory_warehouses AS w ON w.id = s.warehouse_id AND w.status = 'active' AND w.sellable").
			Where("s.project_id = ? AND s.status = 'active' AND s.track_quantity", projectID).
			Group("s.sku_code").Scan(&rows).Error
	})
	out := make(map[string]SKUStockSum, len(rows))
	for _, r := range rows {
		out[strings.ToUpper(r.SKUCode)] = r
	}
	return out, err
}

// SKUAvgDailyOut 返回窗口内各 SKU 的日均出库量、窗口内最早出库时间与最近一次出库时间。
func (m *Model) SKUAvgDailyOut(ctx context.Context, projectID string, since time.Time, days int) (
	avg map[string]float64, first map[string]time.Time, last map[string]time.Time, err error) {
	var rows []struct {
		SKUCode string    `gorm:"column:sku_code"`
		Total   int       `gorm:"column:total"`
		FirstAt time.Time `gorm:"column:first_at"`
		LastAt  time.Time `gorm:"column:last_at"`
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_stock_movements AS m").
			Select("m.sku_code, SUM(ABS(m.delta)) AS total, MIN(m.create_time) AS first_at, MAX(m.create_time) AS last_at").
			Where("m.project_id = ? AND m.direction = 'out' AND m.create_time >= ?", projectID, since).
			Group("m.sku_code").Scan(&rows).Error
	})
	avg = make(map[string]float64, len(rows))
	first = make(map[string]time.Time, len(rows))
	last = make(map[string]time.Time, len(rows))
	if days < 1 {
		days = 1
	}
	for _, r := range rows {
		key := strings.ToUpper(r.SKUCode)
		avg[key] = float64(r.Total) / float64(days)
		first[key] = r.FirstAt
		last[key] = r.LastAt
	}
	return avg, first, last, err
}

// RebuildDailyOutTx 幂等重建某日 SKU 出库汇总：先删当日，再按流水聚合。
// 用 AT TIME ZONE 'UTC' 取日期桶，避免 ::date 受会话时区影响。
func (m *Model) RebuildDailyOutTx(ctx context.Context, tx *gorm.DB, projectID string, day time.Time) error {
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return serr
	}
	dayStr := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	if derr := tx.WithContext(ctx).Exec(
		`DELETE FROM inventory_sku_daily_out WHERE project_id = ? AND out_day = ?::date`,
		projectID, dayStr).Error; derr != nil {
		return derr
	}
	return tx.WithContext(ctx).Exec(`
		INSERT INTO inventory_sku_daily_out (id, project_id, sku_code, out_day, out_quantity, create_time, update_time)
		SELECT gen_random_uuid(), ?, m.sku_code,
		       ((m.create_time AT TIME ZONE 'UTC')::date), SUM(ABS(m.delta)), now(), now()
		  FROM inventory_stock_movements AS m
		 WHERE m.project_id = ?
		   AND m.direction = 'out'
		   AND (m.create_time AT TIME ZONE 'UTC')::date = ?::date
		 GROUP BY m.sku_code, (m.create_time AT TIME ZONE 'UTC')::date`,
		projectID, projectID, dayStr).Error
}

// ListDistinctProjectIDs 取有库存记录的工程（夜间汇总用）。
func (m *Model) ListDistinctProjectIDs(ctx context.Context) ([]string, error) {
	var ids []string
	err := m.db.WithContext(ctx).Table("inventory_stocks").
		Distinct().Pluck("project_id", &ids).Error
	return ids, err
}

// CostRevaluationEntity 是 inventory_cost_revaluations 的一行。
type CostRevaluationEntity struct {
	ID             string     `gorm:"column:id;primaryKey"`
	ProjectID      string     `gorm:"column:project_id;not null"`
	RevalNo        string     `gorm:"column:reval_no;not null"`
	WarehouseSKUID string     `gorm:"column:warehouse_sku_id;not null"`
	SKUCode        string     `gorm:"column:sku_code;not null"`
	WarehouseID    string     `gorm:"column:warehouse_id;not null"`
	BeforeCost     *float64   `gorm:"column:before_cost"`
	AfterCost      float64    `gorm:"column:after_cost;not null"`
	Reason         string     `gorm:"column:reason;not null"`
	AttachmentIDs  string     `gorm:"column:attachment_ids;not null"`
	OperatorID     string     `gorm:"column:operator_id;not null"`
	OperatorName   string     `gorm:"column:operator_name;not null"`
	FrozenAt       *time.Time `gorm:"column:frozen_at"`
	CreateTime     time.Time  `gorm:"column:create_time;not null"`
}

func (CostRevaluationEntity) TableName() string { return "inventory_cost_revaluations" }

func (m *Model) InsertCostRevaluationTx(ctx context.Context, tx *gorm.DB, e *CostRevaluationEntity) error {
	// attachment_ids 是 jsonb：空串会写不进去。
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) CreateSKUTx(ctx context.Context, tx *gorm.DB, e *SKUEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *Model) UpdateSKUPatchTx(ctx context.Context, tx *gorm.DB, projectID, skuCode string, patch SKUPatch) error {
	updates := patch.columns()
	if len(updates) == 0 {
		return nil
	}
	updates["update_time"] = time.Now().UTC()
	return tx.WithContext(ctx).Model(&SKUEntity{}).
		Where("project_id = ? AND sku_code = ?", projectID, skuCode).Updates(updates).Error
}
