package inventorymodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	"go_wp/pkg/rls"
)

// WarehouseStockOverviewRows 列出启用仓的库存合计与周期出库（按 from..to 窗口统计出库流水）。
func (m *Model) WarehouseStockOverviewRows(ctx context.Context, projectID string, from, to time.Time) (
	[]inventorycontract.WarehouseOutStats, error) {
	var out []inventorycontract.WarehouseOutStats
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		outQty := tx.Table("inventory_stock_movements AS mv").
			Select("mv.warehouse_id, COALESCE(SUM(ABS(mv.delta)) FILTER (WHERE mv.direction = 'out'), 0) AS out_qty").
			Where("mv.project_id = ? AND mv.create_time >= ? AND mv.create_time < ?", projectID, from, to).
			Group("mv.warehouse_id")
		return tx.WithContext(ctx).Table("inventory_warehouses AS w").
			Select(`w.id AS warehouse_id, w.name AS warehouse_name, w.code AS warehouse_code,
				w.deduct_priority,
				COUNT(DISTINCT s.sku_code) FILTER (WHERE s.track_quantity) AS sku_count,
				COALESCE(SUM(s.quantity), 0) AS on_hand,
				COALESCE(SUM(GREATEST(s.quantity - s.reserved_quantity, 0)), 0) AS available,
				COALESCE(SUM(s.reserved_quantity), 0) AS reserved,
				COALESCE(SUM(s.quantity * COALESCE(s.cost_price, 0)), 0) AS stock_value,
				COALESCE(MAX(mo.out_qty), 0) AS period_out`).
			Joins("LEFT JOIN inventory_stocks AS s ON s.warehouse_id = w.id AND s.status = 'active'").
			Joins("LEFT JOIN (?) AS mo ON mo.warehouse_id = w.id", outQty).
			Where("w.project_id = ? AND w.status = 'active'", projectID).
			Group("w.id, w.name, w.code, w.deduct_priority").
			Order("w.deduct_priority ASC, w.code ASC").Scan(&out).Error
	})
	return out, err
}

// SKUOutOverviewRows 列出周期内出库的 SKU 排行（含当前位置与 DOS）。
func (m *Model) SKUOutOverviewRows(ctx context.Context, projectID string, from, to time.Time) (
	[]inventorycontract.SKUOutStats, error) {
	var out []inventorycontract.SKUOutStats
	days := int(to.Sub(from).Hours() / 24)
	if days < 1 {
		days = 1
	}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_stock_movements AS m").
			Select(`m.sku_code,
				COALESCE(k.name, '') AS name,
				COALESCE(SUM(ABS(m.delta)) FILTER (WHERE m.direction = 'out'), 0) AS period_out`).
			Joins("LEFT JOIN inventory_skus AS k ON k.project_id = m.project_id AND k.sku_code = m.sku_code").
			Where("m.project_id = ? AND m.create_time >= ? AND m.create_time < ?", projectID, from, to).
			Group("m.sku_code, k.name").
			Order("period_out DESC").Limit(20).Scan(&out).Error
	})
	if err != nil {
		return nil, err
	}
	// 补日均与位置。
	for i := range out {
		out[i].DailyAvg = float64(out[i].PeriodOut) / float64(days)
	}
	sums, err := m.SKUStockSums(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if sum, ok := sums[strings.ToUpper(out[i].SKUCode)]; ok {
			out[i].Available = sum.Available
			if out[i].DailyAvg > 0 {
				out[i].DOS = float64(sum.Available) / out[i].DailyAvg
			}
		}
	}
	return out, nil
}

// StockMovementTrendRow 是出入库趋势的一个时间桶：入库件数与出库件数。
type StockMovementTrendRow struct {
	Bucket time.Time `gorm:"column:bucket"`
	InQty  int       `gorm:"column:in_qty"`
	OutQty int       `gorm:"column:out_qty"`
}

// StockMovementTrendRows 按时间桶汇总库存流水的入库 / 出库件数（direction in / out）。
// 调整（adjust）与调拨不在这两档里，避免把盘点/搬仓算成进销。
func (m *Model) StockMovementTrendRows(ctx context.Context, projectID, grain string,
	from, to time.Time) ([]*StockMovementTrendRow, error) {
	if strings.TrimSpace(projectID) == "" || from.IsZero() || to.IsZero() {
		return []*StockMovementTrendRow{}, nil
	}
	out := make([]*StockMovementTrendRow, 0, 32)
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_stock_movements AS m").
			Select("date_trunc(?, m.create_time AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AS bucket, "+
				"COALESCE(SUM(ABS(m.delta)) FILTER (WHERE m.direction = 'in'), 0) AS in_qty, "+
				"COALESCE(SUM(ABS(m.delta)) FILTER (WHERE m.direction = 'out'), 0) AS out_qty", grain).
			Where("m.project_id = ? AND m.create_time >= ? AND m.create_time < ?", projectID, from, to).
			Group("bucket").Order("bucket").Scan(&out).Error
	})
	return out, err
}
