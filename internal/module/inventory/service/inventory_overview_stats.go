package inventoryservice

import (
	"context"
	"strings"
	"time"

	inventorycontract "go_wp/internal/module/inventory/contract"
	"go_wp/pkg/utils"
)

var _ inventorycontract.OverviewStatsReader = (*Service)(nil)

// WarehouseOverview 汇总仓库概览所需的只读事实。
func (s *Service) WarehouseOverview(ctx context.Context, projectID, from, to string) (
	*inventorycontract.WarehouseOverviewStats, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	fromAt, toAt, err := parseRange(from, to)
	if err != nil {
		return nil, err
	}
	out := &inventorycontract.WarehouseOverviewStats{}

	whRows, err := s.m.WarehouseStockOverviewRows(ctx, pid)
	if err != nil {
		return nil, err
	}
	out.Warehouses = whRows

	// SKU 概览：出库排行 + 当前位置。
	skuRows, err := s.m.SKUOutOverviewRows(ctx, pid, fromAt, toAt)
	if err != nil {
		return nil, err
	}
	out.TopSkus = skuRows

	var outTotal, sumOnHand, sumAvail, sumResv int
	var sumValue float64
	for _, w := range whRows {
		sumOnHand += w.OnHand
		sumAvail += w.Available
		sumResv += w.Reserved
		sumValue += w.StockValue
		outTotal += w.PeriodOut
	}
	for i := range out.Warehouses {
		if outTotal > 0 {
			out.Warehouses[i].OutSharePct = float64(out.Warehouses[i].PeriodOut) / float64(outTotal) * 100
		}
	}
	out.EnabledWarehouses = len(whRows)
	out.TotalOnHand, out.TotalAvailable, out.TotalReserved = sumOnHand, sumAvail, sumResv
	out.StockValue = sumValue
	out.PeriodOutQty = outTotal

	var maxSKUOut int
	for _, k := range out.TopSkus {
		if k.PeriodOut > maxSKUOut {
			maxSKUOut = k.PeriodOut
		}
	}
	if maxSKUOut > 0 {
		for i := range out.TopSkus {
			out.TopSkus[i].SharePct = utils.ShareBarWidth(float64(out.TopSkus[i].PeriodOut), float64(maxSKUOut))
		}
	}

	alerts, err := s.StockAlerts(ctx, pid)
	if err == nil {
		for _, a := range alerts {
			switch a.Level {
			case AlertOutOfStock:
				out.OutAlertCount++
			case AlertLowStock:
				out.LowAlertCount++
			case AlertOverstock:
				out.OverAlertCount++
			}
		}
	}
	aw, ax := utils.StackedSegmentLayout([]float64{float64(out.OutAlertCount), float64(out.LowAlertCount), float64(out.OverAlertCount)})
	out.OutAlertWidth, out.LowAlertWidth, out.OverAlertWidth = aw[0], aw[1], aw[2]
	out.LowAlertX, out.OverAlertX = ax[1], ax[2]
	return out, nil
}

func parseRange(from, to string) (time.Time, time.Time, error) {
	now := time.Now().UTC()
	toAt := now
	fromAt := now.AddDate(0, 0, -30)
	if s := strings.TrimSpace(from); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			fromAt = t.UTC()
		} else if t, err := time.Parse("2006-01-02", s); err == nil {
			fromAt = t.UTC()
		}
	}
	if s := strings.TrimSpace(to); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			toAt = t.UTC()
		} else if t, err := time.Parse("2006-01-02", s); err == nil {
			toAt = t.UTC().Add(24 * time.Hour)
		}
	}
	return fromAt, toAt, nil
}

func mathMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}
