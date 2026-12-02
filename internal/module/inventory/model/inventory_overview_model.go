package inventorymodel

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	"go_wp/pkg/rls"
)

// WarehouseStockOverviewRows 列出启用仓的库存合计与周期出库。
func (m *Model) WarehouseStockOverviewRows(ctx context.Context, projectID string) (
	[]inventorycontract.WarehouseOutStats, error) {
	var out []inventorycontract.WarehouseOutStats
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Table("inventory_warehouses AS w").
			Select(`w.id AS warehouse_id, w.name AS warehouse_name, w.code AS warehouse_code,
				w.deduct_priority,
				COUNT(DISTINCT s.sku_code) FILTER (WHERE s.track_quantity) AS sku_count,
				COALESCE(SUM(s.quantity), 0) AS on_hand,
				COALESCE(SUM(GREATEST(s.quantity - s.reserved_quantity, 0)), 0) AS available,
				COALESCE(SUM(s.reserved_quantity), 0) AS reserved,
				COALESCE(SUM(s.quantity * COALESCE(s.cost_price, 0)), 0) AS stock_value`).
			Joins("LEFT JOIN inventory_stocks AS s ON s.warehouse_id = w.id AND s.status = 'active'").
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
	sums, _ := m.SKUStockSums(ctx, projectID)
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
