package inventoryservice

import (
	"context"
	"strings"
	"time"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorymodel "go_wp/internal/module/inventory/model"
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

	whRows, err := s.m.WarehouseStockOverviewRows(ctx, pid, fromAt, toAt)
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

	out.TrendGrain, out.Trend = s.stockMoveTrend(ctx, pid, fromAt, toAt)
	return out, nil
}

// stockMoveTrendGrain 按区间长度选趋势粒度：31 天内按日、一年内按周、更长按月。
func stockMoveTrendGrain(from, to time.Time) string {
	switch days := int(to.Sub(from) / (24 * time.Hour)); {
	case days <= 31:
		return "day"
	case days <= 366:
		return "week"
	default:
		return "month"
	}
}

func stockMoveBucketStart(t time.Time, grain string) time.Time {
	u := t.UTC()
	day := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	switch grain {
	case "week":
		return day.AddDate(0, 0, -((int(u.Weekday()) + 6) % 7))
	case "month":
		return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
	default:
		return day
	}
}

func stockMoveNextBucket(t time.Time, grain string) time.Time {
	switch grain {
	case "week":
		return t.AddDate(0, 0, 7)
	case "month":
		return t.AddDate(0, 1, 0)
	default:
		return t.AddDate(0, 0, 1)
	}
}

func stockMoveBucketLabel(t time.Time, grain string) string {
	if grain == "month" {
		return t.Format("2006-01")
	}
	return t.Format("01-02")
}

// stockMoveTrend 组装出入库趋势：缺口补零、点按时间升序；区间内没有流水返回 nil。
func (s *Service) stockMoveTrend(ctx context.Context, projectID string, from, to time.Time) (
	string, []inventorycontract.StockMovePoint) {
	grain := stockMoveTrendGrain(from, to)
	rows, err := s.m.StockMovementTrendRows(ctx, projectID, grain, from, to)
	if err != nil || len(rows) == 0 {
		return grain, nil
	}
	byKey := make(map[string]*inventorymodel.StockMovementTrendRow, len(rows))
	for _, r := range rows {
		if r != nil {
			byKey[r.Bucket.UTC().Format("2006-01-02")] = r
		}
	}
	out := make([]inventorycontract.StockMovePoint, 0, 32)
	for b := stockMoveBucketStart(from, grain); b.Before(to); b = stockMoveNextBucket(b, grain) {
		pt := inventorycontract.StockMovePoint{Label: stockMoveBucketLabel(b, grain)}
		if r, ok := byKey[b.Format("2006-01-02")]; ok {
			pt.In, pt.Out = r.InQty, r.OutQty
		}
		out = append(out, pt)
	}
	return grain, out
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
