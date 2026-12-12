package orderservice

import (
	"context"
	"sort"
	"strings"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/utils"
)

// 阶段 E：订单概览与商品概览。
//
// 口径纪律：
//   1. 已结算（已完结且冻结利润）与预估（已付款 / 已发货）**两组分开显示、绝不相加**；
//   2. 利润瀑布只用已结算口径的冻结字段，预估只给「预计利润」清单，不混进瀑布；
//   3. 更正差额与完结后调整单单列，不回写原订单利润。
//   4. 商品概览的三维排行与退货率都按订单行快照（product_id）聚合。

// overviewRange 归一化概览区间（默认本月），与销售概览同一口径。
func overviewRange(fromRaw, toRaw string) (string, string) {
	fromRaw, toRaw = strings.TrimSpace(fromRaw), strings.TrimSpace(toRaw)
	now := time.Now().UTC()
	if toRaw == "" {
		toRaw = now.Format("2006-01-02")
	}
	if fromRaw == "" {
		fromRaw = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	return fromRaw, toRaw
}

// OrderOverview 组装订单概览页（已结算 / 预估两组 + 利润瀑布 + 拆解 + 趋势 + 清单）。
func (s *Service) OrderOverview(ctx context.Context, projectID, fromRaw, toRaw, grain string) (*orderdto.OrderOverviewPageResp, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	fromRaw, toRaw = overviewRange(fromRaw, toRaw)
	from, to, rerr := normalizeRangeWindow(fromRaw, toRaw, time.Now())
	if rerr != nil {
		return nil, rerr
	}
	settled, serr := s.orders.OverviewOrders(ctx, pid, from, to, true, 2000)
	if serr != nil {
		return nil, serr
	}
	open, oerr := s.orders.OverviewOrders(ctx, pid, from, to, false, 2000)
	if oerr != nil {
		return nil, oerr
	}
	out := &orderdto.OrderOverviewPageResp{
		SelectedProject: pid, From: fromRaw, To: toRaw, Currency: orderCurrency(),
	}
	out.Settlement, err = s.SettlementSummary(ctx, pid, fromRaw, toRaw, grain)
	if err != nil {
		return nil, err
	}
	out.SettledOrderCount, out.SettledRevenue, out.SettledProfit = out.Settlement.Total.Orders, out.Settlement.Total.Revenue, out.Settlement.Total.Profit
	var estRevenue, estProfit int64
	for _, r := range open {
		estRevenue += r.Total + r.CustomerShipping
		estProfit += r.ProfitAmount
	}
	// 预估利润未终结：用订单行成本估算并回填到行，供清单与商品概览读取。
	for _, r := range open {
		if est, eerr := s.EstimateProfit(ctx, pid, r.OrderID); eerr == nil {
			r.ProfitAmount = est
		}
	}
	estProfit = 0
	for _, r := range open {
		estProfit += r.ProfitAmount
	}
	out.EstimatedOrderCount, out.EstimatedRevenue, out.EstimatedProfit = int64(len(open)), estRevenue, estProfit
	out.ProfitWaterfall = settlementWaterfall(out.Settlement.Total)
	out.ByPayment = breakdownBy(settled, func(r *ordermodel.OrderOverviewRow) string { return r.PaymentMethod }, "oePayAll")
	out.BySource = breakdownBy(settled, func(r *ordermodel.OrderOverviewRow) string { return r.CreatedVia }, "oeSourceAll")
	out.EstimatedOrders = rankByProfit(open, 10)
	out.TrendPoints = trendPoints(settled, from, to)
	out.TrendBars = buildOrderTrendBars(out.TrendPoints)
	out.LossOrders = lossOrders(settled)
	out.SlowProducts = s.slowProducts(ctx, pid, from, to)
	return out, nil
}

// ProductOverview 组装商品概览页（三维度排行 + 退货率 + 滞销 / 未配置体检）。
func (s *Service) ProductOverview(ctx context.Context, projectID, fromRaw, toRaw string) (*orderdto.ProductOverviewPageResp, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	fromRaw, toRaw = overviewRange(fromRaw, toRaw)
	from, to, rerr := normalizeRangeWindow(fromRaw, toRaw, time.Now())
	if rerr != nil {
		return nil, rerr
	}
	rows, serr := s.orders.ProductSalesByRange(ctx, pid, from, to, 200)
	if serr != nil {
		return nil, serr
	}
	returned, _ := s.orders.ReturnedUnitsByProduct(ctx, pid, from, to)
	out := &orderdto.ProductOverviewPageResp{
		SelectedProject: pid, From: fromRaw, To: toRaw, Currency: orderCurrency(),
	}
	stats := make([]*orderdto.OverviewProductStats, 0, len(rows))
	for _, r := range rows {
		ret := returned[r.ProductID]
		pct := 0.0
		if r.Units > 0 {
			pct = float64(ret) * 10000 / float64(r.Units) / 100
		}
		stats = append(stats, &orderdto.OverviewProductStats{
			ProductID: r.ProductID, ProductName: r.ProductName, Units: r.Units, Sales: r.Sales,
			Profit: r.Profit, ReturnedUnits: ret, ReturnRatePct: pct,
		})
	}
	// 当前可售 + 未配置 SKU 体检：同一批商品事实回填。
	s.fillProductOverviewFacts(ctx, pid, stats)
	out.Stats = stats
	// 排行一律降序（卖得最多在前）；滞销榜升序（卖得最少在前）——方向不能反。
	out.ByUnits = rankRows(stats, func(p *orderdto.OverviewProductStats) int64 { return p.Units }, false, true)
	out.BySales = rankRows(stats, func(p *orderdto.OverviewProductStats) int64 { return p.Sales }, true, true)
	out.ByProfit = rankRows(stats, func(p *orderdto.OverviewProductStats) int64 { return p.Profit }, true, true)
	out.SlowSellers = rankRows(stats, func(p *orderdto.OverviewProductStats) int64 { return p.Units }, false, false)
	out.Unconfigured = s.unconfiguredProducts(ctx, pid)
	return out, nil
}

// fillProductOverviewFacts 用商品契约回读当前可售并标出未配置 SKU 的商品。
func (s *Service) fillProductOverviewFacts(ctx context.Context, projectID string, stats []*orderdto.OverviewProductStats) {
	productFacts, ok := s.product.(productcontract.ProductOverviewFactsPort)
	if !ok || productFacts == nil || len(stats) == 0 {
		return
	}
	ids := make([]string, 0, len(stats))
	for _, st := range stats {
		ids = append(ids, st.ProductID)
	}
	facts, err := productFacts.ProductOverviewFacts(ctx, projectID, ids)
	if err != nil {
		return
	}
	for _, st := range stats {
		if f, ok := facts[st.ProductID]; ok {
			st.Available = f.AvailableTotal
		}
	}
}

// unconfiguredProducts 未配置 SKU 体检：有启用变体但 SKU 构成缺失的商品。
func (s *Service) unconfiguredProducts(ctx context.Context, projectID string) []*orderdto.OverviewRankRow {
	productFacts, ok := s.product.(productcontract.ProductOverviewFactsPort)
	if !ok || productFacts == nil {
		return nil
	}
	list, err := productFacts.ListAllBasic(ctx, projectID)
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(list))
	for _, p := range list {
		if p != nil {
			ids = append(ids, p.ID)
		}
	}
	facts, ferr := productFacts.ProductOverviewFacts(ctx, projectID, ids)
	if ferr != nil {
		return nil
	}
	out := make([]*orderdto.OverviewRankRow, 0, len(facts))
	for _, p := range list {
		if p == nil {
			continue
		}
		if f, ok := facts[p.ID]; ok && f.SKUUnconfigured {
			out = append(out, &orderdto.OverviewRankRow{Label: p.Name, Sub: p.ID, Value: 1, ValueText: "1"})
		}
	}
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

// sumProfit 汇总已结算口径：订单数、收入（含客户运费）、冻结利润。
func sumProfit(rows []*ordermodel.OrderOverviewRow) (count, revenue, profit int64) {
	for _, r := range rows {
		count++
		revenue += r.Total + r.CustomerShipping
		profit += r.ProfitAmount
	}
	return count, revenue, profit
}

// settlementWaterfall 展示同一份冻结结算数据的利润分解。
func settlementWaterfall(total orderdto.SettlementPeriod) []*orderdto.OverviewRankRow {
	items := []struct {
		label, sub string
		value      int64
	}{
		{"owNetSales", "净销售额", total.Revenue},
		{"oeWfCost", "出库成本", -total.OutboundCost},
		{"oeWfShip", "实际运费", -total.ShippingCost},
		{"oeWfFee", "手续费及其他", -total.Fees},
		{"oeWfProfit", "利润", total.Profit},
	}
	var maxAbs int64
	for _, it := range items {
		v := it.value
		if v < 0 {
			v = -v
		}
		if v > maxAbs {
			maxAbs = v
		}
	}
	out := make([]*orderdto.OverviewRankRow, 0, len(items))
	for _, it := range items {
		v := it.value
		if v < 0 {
			v = -v
		}
		out = append(out, &orderdto.OverviewRankRow{
			Label: it.label, Sub: it.sub, Value: it.value, ValueText: centsText(it.value),
			SharePct: utils.ShareBarWidth(float64(v), float64(maxAbs)),
		})
	}
	return out
}

func buildOrderTrendBars(points []*orderdto.OverviewTrendPoint) []utils.BarChartPoint {
	bars := make([]utils.BarChartPoint, 0, len(points))
	for _, p := range points {
		bars = append(bars, utils.BarChartPoint{
			Label:     p.Key,
			Value:     float64(p.Value),
			ValueText: centsText(p.Value),
		})
	}
	return utils.LayoutBarChart(bars)
}

// breakdownBy 按维度拆解销售额与占比。
func breakdownBy(rows []*ordermodel.OrderOverviewRow, key func(*ordermodel.OrderOverviewRow) string,
	fallbackKey string) []*orderdto.OverviewDimensionRow {
	by := map[string]*orderdto.OverviewDimensionRow{}
	var total int64
	for _, r := range rows {
		k := strings.TrimSpace(key(r))
		if k == "" {
			k = fallbackKey
		}
		row := by[k]
		if row == nil {
			row = &orderdto.OverviewDimensionRow{Key: k, Label: k}
			by[k] = row
		}
		row.Orders++
		row.Sales += r.Total + r.CustomerShipping
		total += r.Total + r.CustomerShipping
	}
	out := make([]*orderdto.OverviewDimensionRow, 0, len(by))
	for _, row := range by {
		if total > 0 {
			row.SharePct = float64(row.Sales) * 100 / float64(total)
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Sales > out[j].Sales })
	return out
}

// rankByProfit 预估利润清单（预估口径）：低利润在前。
func rankByProfit(rows []*ordermodel.OrderOverviewRow, limit int) []*orderdto.OverviewRankRow {
	sorted := append([]*ordermodel.OrderOverviewRow{}, rows...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ProfitAmount < sorted[j].ProfitAmount })
	if len(sorted) > limit {
		sorted = sorted[:limit]
	}
	out := make([]*orderdto.OverviewRankRow, 0, len(sorted))
	for _, r := range sorted {
		out = append(out, &orderdto.OverviewRankRow{
			Label: r.OrderNo, Sub: utils.NewJSONTime(r.CreateTime).Time().Format("2006-01-02"),
			Value: r.ProfitAmount, ValueText: centsText(r.ProfitAmount), OrderID: r.OrderID,
		})
	}
	return out
}

// lossOrders 亏损 / 低毛利清单（已结算口径）。
func lossOrders(rows []*ordermodel.OrderOverviewRow) []*orderdto.OverviewRankRow {
	out := make([]*orderdto.OverviewRankRow, 0, 8)
	for _, r := range rows {
		if r.ProfitAmount >= 0 {
			continue
		}
		out = append(out, &orderdto.OverviewRankRow{
			Label: r.OrderNo, Sub: utils.NewJSONTime(r.CreateTime).Time().Format("2006-01-02"),
			Value: r.ProfitAmount, ValueText: centsText(r.ProfitAmount), OrderID: r.OrderID,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}

// trendPoints 共轴趋势：已结算收入按日（与商品概览同一时间窗，不含预估）。
func trendPoints(rows []*ordermodel.OrderOverviewRow, from, to time.Time) []*orderdto.OverviewTrendPoint {
	byDay := map[string]int64{}
	for _, r := range rows {
		key := r.CreateTime.UTC().Format("2006-01-02")
		byDay[key] += r.Total + r.CustomerShipping
	}
	out := make([]*orderdto.OverviewTrendPoint, 0, len(byDay))
	for i := 0; from.AddDate(0, 0, i).Before(to); i++ {
		key := from.AddDate(0, 0, i).Format("2006-01-02")
		out = append(out, &orderdto.OverviewTrendPoint{Key: key, Value: byDay[key]})
	}
	if len(out) > 62 {
		out = out[len(out)-62:]
	}
	return out
}

// slowProducts 滞销榜：区间内有销量的商品之外，当前可售 > 0 且销量最低的商品。
func (s *Service) slowProducts(ctx context.Context, projectID string, from, to time.Time) []*orderdto.OverviewRankRow {
	rows, err := s.orders.ProductSalesByRange(ctx, projectID, from, to, 200)
	if err != nil {
		return nil
	}
	ranked := make([]*orderdto.OverviewRankRow, 0, len(rows))
	for _, r := range rows {
		ranked = append(ranked, &orderdto.OverviewRankRow{
			Label: r.ProductName, Sub: r.ProductID, Value: r.Units,
			ValueText: itoa(r.Units),
		})
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].Value < ranked[j].Value })
	if len(ranked) > 10 {
		ranked = ranked[:10]
	}
	return ranked
}

func rankRows(stats []*orderdto.OverviewProductStats, value func(*orderdto.OverviewProductStats) int64,
	cents, desc bool) []*orderdto.OverviewRankRow {
	sorted := append([]*orderdto.OverviewProductStats{}, stats...)
	sort.Slice(sorted, func(i, j int) bool {
		if desc {
			return value(sorted[i]) > value(sorted[j])
		}
		return value(sorted[i]) < value(sorted[j])
	})
	if len(sorted) > 10 {
		sorted = sorted[:10]
	}
	var maxVal int64
	for _, p := range sorted {
		if v := value(p); v > maxVal {
			maxVal = v
		}
	}
	out := make([]*orderdto.OverviewRankRow, 0, len(sorted))
	for _, p := range sorted {
		v := value(p)
		text := itoa(v)
		if cents {
			text = centsText(v)
		}
		out = append(out, &orderdto.OverviewRankRow{
			Label: p.ProductName, Sub: p.ProductID, Value: v, ValueText: text,
			SharePct: utils.ShareBarWidth(float64(v), float64(maxVal)),
		})
	}
	return out
}

// itoa 非负整数转文本（模板展示用）。
func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	buf := make([]byte, 0, 20)
	for v > 0 {
		buf = append([]byte{byte('0' + v%10)}, buf...)
		v /= 10
	}
	if neg {
		return "-" + string(buf)
	}
	return string(buf)
}
