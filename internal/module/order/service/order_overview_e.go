package orderservice

import (
	"context"
	"math"
	"math/big"
	"slices"
	"sort"
	"strings"
	"time"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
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
		if end, ok := parseDay(toRaw); ok {
			fromRaw = end.AddDate(0, 0, 1-end.Day()).Format(utils.LayoutDay)
		}
	}
	return fromRaw, toRaw
}

// OrderOverview 组装订单概览首屏数据（KPI + 销售趋势 + 默认周期结算 Tab），
// 利润瀑布、拆解、风险明细与滞销榜由 OrderOverviewTab 在切入非默认 Tab 时按需加载。
func (s *Service) OrderOverview(ctx context.Context, projectID, fromRaw, toRaw, grain, paymentMethod, utmSource string) (*orderdto.OrderOverviewPageResp, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	fromRaw, toRaw = overviewRange(fromRaw, toRaw)
	from, to, rerr := normalizeRangeWindow(fromRaw, toRaw, time.Now())
	if rerr != nil {
		return nil, rerr
	}
	filter := ordermodel.OrderOverviewFilter{PaymentMethod: paymentMethod, UTMSource: utmSource}
	open, oerr := s.orders.OverviewOrders(ctx, pid, from, to, false, filter)
	if oerr != nil {
		return nil, oerr
	}
	out := &orderdto.OrderOverviewPageResp{
		SelectedProject: pid, From: fromRaw, To: toRaw, Currency: orderCurrency(),
		FilterPayment: strings.TrimSpace(paymentMethod), FilterSource: strings.TrimSpace(utmSource),
	}
	out.PaymentOptions, out.SourceOptions, err = s.orders.OverviewFilterOptions(ctx, pid)
	if err != nil {
		return nil, err
	}
	out.Settlement, err = s.settlementSummaryWith(ctx, pid, fromRaw, toRaw, grain, filter)
	if err != nil {
		return nil, err
	}
	out.SettledOrderCount, out.SettledRevenue, out.SettledProfit = out.Settlement.Total.Orders, out.Settlement.Total.Revenue, out.Settlement.Total.Profit
	out.MarginPct = percentOf(out.SettledProfit, out.SettledRevenue)
	// 销量（件）取订单行口径：已结算来自完结冻结单，预估来自其余在途单。
	out.SettledUnits, err = s.orders.SettledOverviewUnits(ctx, pid, from, to, filter)
	if err != nil {
		return nil, err
	}
	// 环比：上一周期是紧邻当前区间、长度相同的前一段；settlementSummaryWith 接收闭区间末日。
	prevFrom, prevTo := from.Add(-to.Sub(from)), from
	prev, perr := s.settlementSummaryWith(ctx, pid, prevFrom.Format(utils.LayoutDay), prevTo.AddDate(0, 0, -1).Format(utils.LayoutDay), grain, filter)
	if perr != nil {
		return nil, perr
	}
	out.SettledRevenueChg = overviewChange(out.SettledRevenue, prev.Total.Revenue)
	out.SettledProfitChg = overviewChange(out.SettledProfit, prev.Total.Profit)
	out.SettledOrderCountChg = overviewChange(out.SettledOrderCount, prev.Total.Orders)
	out.EstimatedUnits, err = s.batchEstimateOverviewProfits(ctx, pid, from, to, filter, open)
	if err != nil {
		return nil, err
	}
	var estRevenue, estProfit int64
	for _, r := range open {
		estRevenue += overviewRowRevenue(r)
		estProfit += r.ProfitAmount
	}
	out.EstimatedOrderCount, out.EstimatedRevenue, out.EstimatedProfit = int64(len(open)), estRevenue, estProfit
	prevOpen, perr := s.orders.OverviewOrders(ctx, pid, prevFrom, prevTo, false, filter)
	if perr != nil {
		return nil, perr
	}
	var prevEstimated int64
	for _, r := range prevOpen {
		prevEstimated += overviewRowRevenue(r)
	}
	out.EstimatedRevenueChg = overviewChange(out.EstimatedRevenue, prevEstimated)
	out.TrendGrain, out.TrendPoints, err = s.overviewTrends(ctx, pid, from, to, filter)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// OrderOverviewTab 按需组装订单概览单个懒加载 Tab（waterfall / risk / slow）。
func (s *Service) OrderOverviewTab(ctx context.Context, tab, projectID, fromRaw, toRaw, grain, paymentMethod, utmSource string) (*orderdto.OrderOverviewPageResp, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	fromRaw, toRaw = overviewRange(fromRaw, toRaw)
	from, to, rerr := normalizeRangeWindow(fromRaw, toRaw, time.Now())
	if rerr != nil {
		return nil, rerr
	}
	filter := ordermodel.OrderOverviewFilter{PaymentMethod: paymentMethod, UTMSource: utmSource}
	out := &orderdto.OrderOverviewPageResp{
		SelectedProject: pid, From: fromRaw, To: toRaw, Currency: orderCurrency(),
		FilterPayment: strings.TrimSpace(paymentMethod), FilterSource: strings.TrimSpace(utmSource),
	}
	switch strings.TrimSpace(tab) {
	case "waterfall":
		settled, serr := s.orders.OverviewOrders(ctx, pid, from, to, true, filter)
		if serr != nil {
			return nil, serr
		}
		summary, err := s.settlementSummaryWith(ctx, pid, fromRaw, toRaw, grain, filter)
		if err != nil {
			return nil, err
		}
		out.SettledRevenue = summary.Total.Revenue
		out.ProfitWaterfall = settlementWaterfall(summary.Total)
		out.ByPayment = breakdownBy(settled, func(r *ordermodel.OrderOverviewRow) string { return r.PaymentMethod }, "oePayAll")
		out.BySource = breakdownBy(settled, func(r *ordermodel.OrderOverviewRow) string { return r.CreatedVia }, "oeSourceAll")
	case "risk":
		settled, serr := s.orders.OverviewOrders(ctx, pid, from, to, true, filter)
		if serr != nil {
			return nil, serr
		}
		open, oerr := s.orders.OverviewOrders(ctx, pid, from, to, false, filter)
		if oerr != nil {
			return nil, oerr
		}
		if _, err = s.batchEstimateOverviewProfits(ctx, pid, from, to, filter, open); err != nil {
			return nil, err
		}
		out.EstimatedOrders = rankByProfit(open, 10)
		out.LossOrders = lossOrders(settled)
	case "slow":
		out.SlowProducts, err = s.slowProducts(ctx, pid, from, to, filter)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// 商品概览可切换的维度（走 GET 参数重新渲染）；商品排行固定按销量。
var productOverviewDims = map[string]bool{"attr": true, "category": true, "brand": true, "tag": true}

const productOverviewRankLimit = 10

// 商品概览默认本周，按日边界与订单行聚合统一使用 UTC。
func productOverviewWindow(fromRaw, toRaw string, now time.Time) (time.Time, time.Time, error) {
	fromRaw, toRaw = strings.TrimSpace(fromRaw), strings.TrimSpace(toRaw)
	today := dayStart(now)
	if fromRaw == "" && toRaw == "" {
		return today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7)), today.AddDate(0, 0, 1), nil
	}
	if toRaw == "" {
		toRaw = today.Format(utils.LayoutDay)
	}
	// 移除起始日期后仍留在截止日所在月份，避免历史区间倒挂。
	if fromRaw == "" {
		end, ok := parseDay(toRaw)
		if !ok {
			return time.Time{}, time.Time{}, orderenums.Err(orderenums.ErrInvalidParam)
		}
		fromRaw = end.AddDate(0, 0, 1-end.Day()).Format(utils.LayoutDay)
	}
	return normalizeRangeWindow(fromRaw, toRaw, now)
}

// ProductOverview 整页和局部共用商品排行与维度，仅整页加载库存、退货、趋势和上期指标。
func (s *Service) ProductOverview(ctx context.Context, projects []projectcontract.ProjectResp, q *orderdto.OverviewQuery, includeSummary bool) (*orderdto.ProductOverviewPageResp, error) {
	if q == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid := projectcontract.PickSelected(q.Project, projects)
	from, to, err := productOverviewWindow(q.From, q.To, time.Now())
	if err != nil {
		return nil, err
	}
	out := &orderdto.ProductOverviewPageResp{
		SelectedProject: pid, From: from.Format(utils.LayoutDay), To: to.AddDate(0, 0, -1).Format(utils.LayoutDay),
		Dim: normalizeOverviewKey(q.Dim, productOverviewDims, "attr"),
	}
	if includeSummary {
		out.Projects = projects
		out.Currency = orderCurrency()
	}
	if pid == "" {
		return out, nil
	}
	if !slices.ContainsFunc(projects, func(p projectcontract.ProjectResp) bool { return p.ID == pid }) {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	rows, err := s.orders.ProductUnitsByRange(ctx, pid, from, to)
	if err != nil {
		return nil, err
	}
	var badge productcontract.ProductNewBadge
	if port, ok := s.product.(productcontract.ProductNewBadgePort); ok && port != nil {
		badge, err = port.NewProductBadge(ctx, pid)
		if err != nil {
			return nil, err
		}
	}
	out.NewDays = badge.Days
	out.NewOnly = badge.Days > 0 && q.New == "1"
	var rankRows []*ordermodel.ProductUnitsRow
	for _, r := range rows {
		out.Units += r.Units
		if badge.IDs[r.ProductID] {
			out.NewCount++
			out.NewUnits += r.Units
			if out.NewOnly {
				rankRows = append(rankRows, r)
			}
		}
	}
	out.NewSharePct = percentOf(out.NewUnits, out.Units)
	if !out.NewOnly {
		rankRows = rows
	}
	out.TopProducts = rankProductRows(rankRows)
	if len(rows) > 0 {
		out.DimGroups, err = s.dimensionGroups(ctx, pid, from, to, out.Dim, rows)
		if err != nil {
			return nil, err
		}
	}
	if !includeSummary {
		return out, nil
	}
	returned, err := s.orders.ReturnedUnitsByProduct(ctx, pid, from, to)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.ReturnedUnits += returned[r.ProductID]
	}
	out.SoldProducts = int64(len(rows))
	out.AvgDailyUnits = float64(out.Units) / (to.Sub(from).Hours() / 24)
	out.ReturnRatePct = percentOf(out.ReturnedUnits, out.Units)
	if err = s.fillOverviewChanges(ctx, pid, out, from, to); err != nil {
		return nil, err
	}
	if err = s.fillProductInventory(ctx, pid, out); err != nil {
		return nil, err
	}
	out.TrendGrain, out.TrendPoints, err = s.overviewTrends(ctx, pid, from, to, ordermodel.OrderOverviewFilter{})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// overviewChange 比较本期与上一周期：上一周期基数为 0 时不给环比（返回 HasPrev=false）。
func overviewChange(cur, prev int64) orderdto.OverviewChange {
	if prev == 0 {
		return orderdto.OverviewChange{}
	}
	return orderdto.OverviewChange{HasPrev: true, Pct: float64(cur-prev) * 100 / float64(prev)}
}

// fillOverviewChanges 计算 KPI 环比：上一周期是紧邻当前区间、长度相同的前一段。
// 库存类指标是实时值，不参与环比。
func (s *Service) fillOverviewChanges(ctx context.Context, projectID string,
	out *orderdto.ProductOverviewPageResp, from, to time.Time) error {
	prevFrom := from.Add(-to.Sub(from))
	prevRows, err := s.orders.ProductUnitsByRange(ctx, projectID, prevFrom, from)
	if err != nil || len(prevRows) == 0 {
		return err
	}
	prevReturned, err := s.orders.ReturnedUnitsByProduct(ctx, projectID, prevFrom, from)
	if err != nil {
		return err
	}
	var prevUnits, prevReturnedUnits int64
	for _, r := range prevRows {
		prevUnits += r.Units
		prevReturnedUnits += prevReturned[r.ProductID]
	}
	out.UnitsChg = overviewChange(out.Units, prevUnits)
	if prevUnits > 0 {
		out.ReturnRateChg = orderdto.OverviewChange{HasPrev: true, Pct: out.ReturnRatePct - percentOf(prevReturnedUnits, prevUnits)}
	}
	return nil
}

// 两个窗口长度相同，月桶边界可能相差一个，从末尾对齐补上期数据。
func (s *Service) overviewTrends(ctx context.Context, projectID string, from, to time.Time, filter ordermodel.OrderOverviewFilter) (string, []*orderdto.OverviewSalesTrendPoint, error) {
	grain, points, err := s.productTrendPoints(ctx, projectID, from, to, filter)
	if err != nil || len(points) == 0 {
		return grain, points, err
	}
	_, prevPoints, err := s.productTrendPoints(ctx, projectID, from.Add(-to.Sub(from)), from, filter)
	if err != nil {
		return "", nil, err
	}
	offset := len(points) - len(prevPoints)
	for i, p := range points {
		j := i - offset
		if j >= 0 && j < len(prevPoints) {
			p.PrevUnits, p.PrevSales, p.PrevProfit = prevPoints[j].Units, prevPoints[j].Sales, prevPoints[j].Profit
		}
	}
	return grain, points, nil
}

// overviewTrendGrain 按区间长度选趋势粒度：31 天内按日、一年内按周、更长按月。
func overviewTrendGrain(from, to time.Time) string {
	days := int(to.Sub(from) / (24 * time.Hour))
	switch {
	case days <= 31:
		return "day"
	case days <= 366:
		return "week"
	default:
		return "month"
	}
}

// trendBucketStart 把一个时刻对齐到所在时间桶的起点（UTC）；周桶从周一起。
func trendBucketStart(t time.Time, grain string) time.Time {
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

// trendNextBucket 返回下一个时间桶起点。
func trendNextBucket(t time.Time, grain string) time.Time {
	switch grain {
	case "week":
		return t.AddDate(0, 0, 7)
	case "month":
		return t.AddDate(0, 1, 0)
	default:
		return t.AddDate(0, 0, 1)
	}
}

// trendBucketLabel 是趋势图横轴标签：日 / 周桶 MM-DD，月桶 YYYY-MM。
func trendBucketLabel(t time.Time, grain string) string {
	if grain == "month" {
		return t.Format("2006-01")
	}
	return t.Format("01-02")
}

// productTrendPoints 组装销售趋势：缺口补零，点按时间升序。
// 区间内没有任何订单行时返回 nil（模板显示空态），口径与商品排行同源。
func (s *Service) productTrendPoints(ctx context.Context, projectID string,
	from, to time.Time, filter ordermodel.OrderOverviewFilter) (string, []*orderdto.OverviewSalesTrendPoint, error) {
	grain := overviewTrendGrain(from, to)
	rows, err := s.orders.ProductSalesTrendByRange(ctx, projectID, grain, from, to, filter)
	if err != nil || len(rows) == 0 {
		return grain, nil, err
	}
	byKey := make(map[string]*ordermodel.TrendSalesRow, len(rows))
	for _, r := range rows {
		if r != nil {
			byKey[r.Bucket.UTC().Format("2006-01-02")] = r
		}
	}
	out := make([]*orderdto.OverviewSalesTrendPoint, 0, 32)
	for b := trendBucketStart(from, grain); b.Before(to); b = trendNextBucket(b, grain) {
		pt := &orderdto.OverviewSalesTrendPoint{Label: trendBucketLabel(b, grain)}
		if r, ok := byKey[b.Format("2006-01-02")]; ok {
			pt.Units, pt.Sales, pt.Profit = r.Units, r.Sales, r.Profit
		}
		out = append(out, pt)
	}
	return grain, out, nil
}

// normalizeOverviewKey 把 GET 参数归一成允许值之一（不认识的值回落到默认维度）。
func normalizeOverviewKey(raw string, allowed map[string]bool, fallback string) string {
	key := strings.TrimSpace(raw)
	if allowed[key] {
		return key
	}
	return fallback
}

// percentOf 返回 part 占 whole 的百分比；whole 不为正时返回 0。显示格式归模板。
func percentOf(part, whole int64) float64 {
	if whole <= 0 {
		return 0
	}
	return float64(part) * 100 / float64(whole)
}

// rankProductRows 按销量取前 10 名商品，分母包含未进入前十的商品。
func rankProductRows(rows []*ordermodel.ProductUnitsRow) []*orderdto.OverviewRankRow {
	sorted := append([]*ordermodel.ProductUnitsRow{}, rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Units != sorted[j].Units {
			return sorted[i].Units > sorted[j].Units
		}
		return sorted[i].ProductID < sorted[j].ProductID
	})
	var total int64
	for _, r := range sorted {
		total += r.Units
	}
	sorted = sorted[:min(len(sorted), productOverviewRankLimit)]
	out := make([]*orderdto.OverviewRankRow, 0, len(sorted))
	for _, r := range sorted {
		out = append(out, &orderdto.OverviewRankRow{
			Label: r.ProductName, Sub: r.ProductID, Value: r.Units, Rank: len(out) + 1,
			SharePct: percentOf(r.Units, total),
		})
	}
	return out
}

// fillProductInventory 用商品契约回读「商品与库存」KPI（在售数 / 总数 / 可售合计 / 缺货数）。
func (s *Service) fillProductInventory(ctx context.Context, projectID string, out *orderdto.ProductOverviewPageResp) error {
	port, ok := s.product.(productcontract.ProductInventoryPort)
	if !ok || port == nil {
		return nil
	}
	totals, err := port.ProductInventoryTotals(ctx, projectID)
	if err != nil {
		return err
	}
	out.ActiveProducts, out.TotalProducts = totals.Active, totals.Total
	out.StockTotal, out.OutOfStockCount = totals.StockTotal, totals.OutOfStock
	out.SoldRatePct = percentOf(out.SoldProducts, out.ActiveProducts)
	return nil
}

// dimensionGroups 按当前维度聚合区间表现：attr 每个属性一组，其余维度单组。
func (s *Service) dimensionGroups(ctx context.Context, projectID string, from, to time.Time, dim string,
	productRows []*ordermodel.ProductUnitsRow) ([]*orderdto.OverviewDimGroup, error) {
	switch dim {
	case "category":
		rows, err := s.orders.CategorySalesByRange(ctx, projectID, from, to)
		if err != nil || len(rows) == 0 {
			return nil, err
		}
		ids, err := s.categoryIDsByName(ctx, projectID)
		if err != nil {
			return nil, err
		}
		return []*orderdto.OverviewDimGroup{{Key: dim, Rows: sortDimRows(dimRowsOf(rows, ids))}}, nil
	case "brand":
		rows, err := s.orders.BrandSalesByRange(ctx, projectID, from, to)
		if err != nil || len(rows) == 0 {
			return nil, err
		}
		ids, err := s.brandIDsByName(ctx, projectID)
		if err != nil {
			return nil, err
		}
		return []*orderdto.OverviewDimGroup{{Key: dim, Rows: sortDimRows(dimRowsOf(rows, ids))}}, nil
	case "tag":
		return s.tagGroups(ctx, projectID, productRows)
	default:
		return s.attributeGroups(ctx, projectID, from, to)
	}
}

// dimRowsOf 把 model 的维度聚合行转成展示行；ids 是「维度值 → 目录 id」字典，
// 映射不到 id 的行留空（模板据此不生成筛选链接）。
func dimRowsOf(rows []*ordermodel.DimSalesRow, ids map[string]string) []*orderdto.OverviewDimRow {
	out := make([]*orderdto.OverviewDimRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, &orderdto.OverviewDimRow{
			ID: ids[r.Key], Key: r.Key, Label: r.Key,
			Units: r.Units,
		})
	}
	return out
}

// sortDimRows 按销量降序排列，占比以本组全部归属的销量之和为分母。
func sortDimRows(rows []*orderdto.OverviewDimRow) []*orderdto.OverviewDimRow {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Units != rows[j].Units {
			return rows[i].Units > rows[j].Units
		}
		if rows[i].Label != rows[j].Label {
			return rows[i].Label < rows[j].Label
		}
		return rows[i].Key < rows[j].Key
	})
	var total int64
	for _, r := range rows {
		total += r.Units
	}
	for _, r := range rows {
		r.SharePct = percentOf(r.Units, total)
	}
	return rows
}

// tagGroups 走商品契约取「商品 → 标签」再按标签聚合；
// 一个商品挂多个标签时会被重复计入，各标签合计因此大于总额（页面注明）。
func (s *Service) tagGroups(ctx context.Context, projectID string,
	productRows []*ordermodel.ProductUnitsRow) ([]*orderdto.OverviewDimGroup, error) {
	port, ok := s.product.(productcontract.ProductTagRefsPort)
	if !ok || port == nil || len(productRows) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(productRows))
	for _, r := range productRows {
		ids = append(ids, r.ProductID)
	}
	refs, err := port.ProductTagRefs(ctx, projectID, ids)
	if err != nil {
		return nil, err
	}
	acc := map[string]*orderdto.OverviewDimRow{}
	for _, r := range productRows {
		for _, ref := range refs[r.ProductID] {
			if strings.TrimSpace(ref.ID) == "" || strings.TrimSpace(ref.Name) == "" {
				continue
			}
			row := acc[ref.ID]
			if row == nil {
				row = &orderdto.OverviewDimRow{ID: ref.ID, Key: ref.ID, Label: ref.Name}
				acc[ref.ID] = row
			}
			row.Units += r.Units
		}
	}
	if len(acc) == 0 {
		return nil, nil
	}
	rows := make([]*orderdto.OverviewDimRow, 0, len(acc))
	for _, row := range acc {
		rows = append(rows, row)
	}
	return []*orderdto.OverviewDimGroup{{Key: "tag", Rows: sortDimRows(rows)}}, nil
}

// 同名快照不能确定唯一目录项，保留名称和销量，禁止误跳到任意一个 ID。
func recordUniqueID(ids map[string]string, name, id string) {
	if prior, exists := ids[name]; exists && prior != id {
		id = ""
	}
	ids[name] = id
}

// categoryIDsByName 用商品契约的分类树建「分类名 → id」字典：
// 订单行的分类快照只存名字，商品列表页的筛选参数要 id。
func (s *Service) categoryIDsByName(ctx context.Context, projectID string) (map[string]string, error) {
	out := map[string]string{}
	catalog, ok := s.product.(productcontract.CatalogTaxonomyQueries)
	if !ok || catalog == nil {
		return out, nil
	}
	nodes, err := catalog.CategoryNodes(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var walk func(list []*productcontract.CategoryResp)
	walk = func(list []*productcontract.CategoryResp) {
		for _, c := range list {
			if c == nil {
				continue
			}
			if c.Name != "" && c.ID != "" {
				recordUniqueID(out, c.Name, c.ID)
			}
			walk(c.Children)
		}
	}
	walk(nodes)
	return out, nil
}

// brandIDsByName 建「品牌名 → id」字典（订单行的品牌快照只存名字）。
func (s *Service) brandIDsByName(ctx context.Context, projectID string) (map[string]string, error) {
	out := map[string]string{}
	catalog, ok := s.product.(productcontract.CatalogProductQueries)
	if !ok || catalog == nil {
		return out, nil
	}
	brands, err := catalog.CatalogBrands(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, b := range brands {
		if b != nil && b.Name != "" && b.ID != "" {
			recordUniqueID(out, b.Name, b.ID)
		}
	}
	return out, nil
}

// attributeGroups 按变体选项维度聚合：每个属性（颜色 / 口味…）一组，组内按属性值排行。
// 变体 → 属性值的映射走商品契约的 OptionValues；没有选项值的变体跳过。
func (s *Service) attributeGroups(ctx context.Context, projectID string, from, to time.Time) ([]*orderdto.OverviewDimGroup, error) {
	rows, err := s.orders.VariantSalesByRange(ctx, projectID, from, to)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.VariantID)
	}
	snaps, serr := s.product.VariantSnapshots(ctx, ids, projectID)
	if serr != nil || len(snaps) == 0 {
		return nil, serr
	}
	byVariant := make(map[string]*productcontract.VariantSnapshot, len(snaps))
	for _, snap := range snaps {
		if snap != nil {
			byVariant[snap.VariantID] = snap
		}
	}
	names, labels, err := s.attributeDictionary(ctx, projectID)
	if err != nil {
		return nil, err
	}
	acc := map[string]map[string]*orderdto.OverviewDimRow{}
	for _, r := range rows {
		snap := byVariant[r.VariantID]
		if snap == nil || len(snap.OptionValues) == 0 {
			continue
		}
		for attrKey, valueKey := range snap.OptionValues {
			if strings.TrimSpace(attrKey) == "" || strings.TrimSpace(valueKey) == "" {
				continue
			}
			byValue := acc[attrKey]
			if byValue == nil {
				byValue = map[string]*orderdto.OverviewDimRow{}
				acc[attrKey] = byValue
			}
			row := byValue[valueKey]
			if row == nil {
				label := labels[attrKey+"\x00"+valueKey]
				if label == "" {
					label = valueKey
				}
				row = &orderdto.OverviewDimRow{Key: valueKey, Label: label}
				byValue[valueKey] = row
			}
			row.Units += r.Units
		}
	}
	if len(acc) == 0 {
		return nil, nil
	}
	out := make([]*orderdto.OverviewDimGroup, 0, len(acc))
	for attrKey, byValue := range acc {
		rows := make([]*orderdto.OverviewDimRow, 0, len(byValue))
		for _, row := range byValue {
			rows = append(rows, row)
		}
		name := names[attrKey]
		if name == "" {
			name = attrKey
		}
		out = append(out, &orderdto.OverviewDimGroup{Key: attrKey, Name: name, Rows: sortDimRows(rows)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// attributeDictionary 从商品属性目录建 key→属性名 与 attrKey+\x00+valueKey→值名 两张字典。
// 未装配目录端口时返回空字典，调用方回落到 option_values 里的原始 code。
func (s *Service) attributeDictionary(ctx context.Context, projectID string) (map[string]string, map[string]string, error) {
	names := map[string]string{}
	labels := map[string]string{}
	catalog, ok := s.product.(productcontract.CatalogProductQueries)
	if !ok || catalog == nil {
		return names, labels, nil
	}
	attrs, err := catalog.CatalogAttributes(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	for _, attr := range attrs {
		if attr == nil {
			continue
		}
		if attr.Key != "" {
			names[attr.Key] = attr.Name
		}
		for _, v := range attr.Values {
			if v.Key != "" && v.Label != "" {
				labels[attr.Key+"\x00"+v.Key] = v.Label
			}
		}
	}
	return names, labels, nil
}

// settlementWaterfall 展示同一份冻结结算数据的利润分解（只交词条键与数值事实，中文兜底归模板）。
func settlementWaterfall(total orderdto.SettlementPeriod) []*orderdto.OverviewRankRow {
	items := []struct {
		label string
		value int64
	}{
		{"owNetSales", total.Revenue},
		{"oeWfCost", -total.OutboundCost},
		{"oeWfShip", -total.ShippingCost},
		{"oeWfFee", -total.Fees},
		{"oeWfProfit", total.Profit},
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
			Label: it.label, Value: it.value, ValueText: money.FormatCentsFixed(it.value),
			SharePct: utils.ShareBarWidth(float64(v), float64(maxAbs)),
		})
	}
	return out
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
		rev := overviewRowRevenue(r)
		row.Sales += rev
		total += rev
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

// overviewRowRevenue 按主币种实收基数口径计算单笔订单收入：Total/BaseTotal 已含初始运费，
// 仅叠加 customer_shipping_fee 与 shipping_total 的更正差额，绝不双算运费。
func overviewRowRevenue(r *ordermodel.OrderOverviewRow) int64 {
	if r == nil {
		return 0
	}
	rate := big.NewRat(1, 1)
	if r.FXRate != nil && *r.FXRate > 0 {
		if parsed := new(big.Rat).SetFloat64(*r.FXRate); parsed != nil {
			rate = parsed
		}
	}
	base := r.BaseTotal
	if base == 0 && r.Total != 0 {
		base = convertCents(r.Total, rate)
	}
	if delta := r.CustomerShipping - r.ShippingTotal; delta != 0 {
		base += convertCents(delta, rate)
	}
	return base
}

// batchEstimateOverviewProfits 一次性批量加载在途订单行与 SKU 加权单位成本，避免概览页循环 N+1。
func (s *Service) batchEstimateOverviewProfits(ctx context.Context, projectID string, from, to time.Time, filter ordermodel.OrderOverviewFilter, open []*ordermodel.OrderOverviewRow) (int64, error) {
	if len(open) == 0 {
		return 0, nil
	}
	allItems, err := s.orders.OpenOverviewItems(ctx, projectID, from, to, filter)
	if err != nil {
		return 0, err
	}
	var units int64
	itemsByOrder := make(map[uint64][]*ordermodel.OrderItemEntity, len(open))
	seenSKU := make(map[string]struct{})
	skuLines := make([]inventorycontract.SKULine, 0, len(allItems))
	for _, it := range allItems {
		itemsByOrder[it.OrderID] = append(itemsByOrder[it.OrderID], it)
		for _, l := range ordermodel.DecodeSKULines(it.SKULines) {
			key := strings.ToUpper(strings.TrimSpace(l.SKUCode))
			if key == "" {
				continue
			}
			if _, ok := seenSKU[key]; !ok {
				seenSKU[key] = struct{}{}
				skuLines = append(skuLines, inventorycontract.SKULine{SKUCode: key, Quantity: 1})
			}
		}
	}
	var unitCosts map[string]float64
	if s.inventory != nil && len(skuLines) > 0 {
		unitCosts, err = s.inventory.EstimateCost(ctx, inventorycontract.Ref{ProjectID: projectID, RefID: "overview"}, skuLines)
		if err != nil {
			return 0, err
		}
	}
	for _, r := range open {
		var cost float64
		for _, it := range itemsByOrder[r.OrderID] {
			units += int64(it.Quantity)
			for _, l := range ordermodel.DecodeSKULines(it.SKULines) {
				key := strings.ToUpper(strings.TrimSpace(l.SKUCode))
				if unit, ok := unitCosts[key]; ok {
					cost += unit * float64(l.Qty*it.Quantity)
				} else if unit, ok := unitCosts[l.SKUCode]; ok {
					cost += unit * float64(l.Qty*it.Quantity)
				}
			}
		}
		r.ProfitAmount = overviewRowRevenue(r) - int64(math.Round(cost*100))
	}
	return units, nil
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
			Value: r.ProfitAmount, ValueText: money.FormatCentsFixed(r.ProfitAmount), OrderID: r.OrderID,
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
			Value: r.ProfitAmount, ValueText: money.FormatCentsFixed(r.ProfitAmount), OrderID: r.OrderID,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}

// slowProducts 滞销榜：区间内有销量的商品之外，当前可售 > 0 且销量最低的商品。
func (s *Service) slowProducts(ctx context.Context, projectID string, from, to time.Time, filter ordermodel.OrderOverviewFilter) ([]*orderdto.OverviewRankRow, error) {
	rows, err := s.orders.ProductSalesByRange(ctx, projectID, from, to, 200, filter)
	if err != nil {
		return nil, err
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
	return ranked, nil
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
