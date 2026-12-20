package workbenchhttp

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	analyticsdto "go_wp/internal/module/analytics/dto"
	orderdto "go_wp/internal/module/order/dto"
	pageenums "go_wp/internal/module/page/enums"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// DashboardPageTemplate 是后台概览页模板。
const DashboardPageTemplate = "admin/dashboard"

const (
	overviewTopLimit = 10

	overviewPageTopLimit = 10

	overviewPathLimit = 200
)

type OverviewOrderPort interface {
	SummaryByRange(ctx context.Context, req *orderdto.OrderRangeSummaryReq) (res *orderdto.OrderRangeSummaryResp, err error)
	DailySeries(ctx context.Context, req *orderdto.OrderDailySeriesReq) (res *orderdto.OrderDailySeriesResp, err error)

	HourlySeries(ctx context.Context, req *orderdto.OrderDailySeriesReq) (res *orderdto.OrderDailySeriesResp, err error)
	TopProducts(ctx context.Context, req *orderdto.OrderTopProductsReq) (res *orderdto.OrderTopProductsResp, err error)
	StatusCounts(ctx context.Context, req *orderdto.OrderStatusCountsReq) (res *orderdto.OrderStatusCountsResp, err error)
	SoldQuantityByRange(ctx context.Context, req *orderdto.OrderSoldQuantityReq) (res *orderdto.OrderSoldQuantityResp, err error)

	CustomerGrowthByRange(ctx context.Context, req *orderdto.CustomerGrowthReq) (res *orderdto.CustomerGrowthResp, err error)
	CustomerGrowthTrendByRange(ctx context.Context, req *orderdto.CustomerGrowthTrendReq) (res *orderdto.CustomerGrowthTrendResp, err error)
}

type OverviewAnalyticsPort interface {
	Summary(ctx context.Context, req *analyticsdto.SummaryReq) (res *analyticsdto.SummaryResp, err error)
}

type OverviewPageKindPort interface {
	KindsOfPaths(ctx context.Context, projectID string, paths []string) (map[string]string, error)
}

type OverviewCurrencyPort interface {
	ListDictOptions(ctx context.Context, dictType string) ([]sysconfigdto.DictOption, error)
}

func (h *Handle) Dashboard(c *web.Ctx) {

	if h.projects == nil || h.pages == nil {
		pageview.RenderPage(c, DashboardPageTemplate, &workbenchdto.DashboardPageResp{
			Title: workbenchenums.MsgDashboardTitle,
		})
		return
	}

	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {

		logger.Scene("workbench").Error(err, "概览数据读取失败")
		// 页面 GET 失败一律 JSON（AGENTS：没有失败页）。概览读不到不是「渲染一个空页」，
		// 否则前端既拿不到真实状态码，也没法把失败与「本来就没有数据」区分开。
		pageview.FailScene(c, "workbench.dashboard", err)
		return
	}

	pageview.RenderPage(c, DashboardPageTemplate, &workbenchdto.DashboardPageResp{
		Title: workbenchenums.MsgDashboardTitle,

		Overview: withPresets(c, h.collectOverview(ctx, projectIDs(projects), parseOverviewRange(c, time.Now().UTC()))),
	})
}

func projectIDs(projects []projectcontract.ProjectResp) []string {
	ids := make([]string, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	return ids
}

func (h *Handle) SetOverviewPorts(orders OverviewOrderPort, analytics OverviewAnalyticsPort,
	pageKinds OverviewPageKindPort, currencies OverviewCurrencyPort) {
	h.overviewOrders = orders
	h.overviewAnalytics = analytics
	h.overviewPageKinds = pageKinds
	h.overviewCurrencies = currencies
}

func (h *Handle) currencySymbol(ctx context.Context) string {
	code := strings.TrimSpace(i18n.GetDefaultCurrency())
	if h.overviewCurrencies == nil || code == "" {
		return code
	}
	opts, err := h.overviewCurrencies.ListDictOptions(ctx, "currency")
	if err != nil {

		return code
	}
	for _, o := range opts {
		if !strings.EqualFold(strings.TrimSpace(o.Code), code) {
			continue
		}
		if sym := strings.TrimSpace(o.Symbol); sym != "" {
			return sym
		}
		return code
	}
	return code
}

func (h *Handle) collectOverview(ctx context.Context, projectIDs []string, rng workbenchdto.OverviewRange) workbenchdto.OverviewSnapshot {
	snap := workbenchdto.OverviewSnapshot{Range: rng}
	prevRng := prevOverviewRange(rng)

	// 先查上期、再查本期：既避免上期查询异常污染失败标记，也确保同周期入参聚焦在当前窗口。
	prevOrderKPI, prevByDay := h.collectPrevOrderOverview(ctx, projectIDs, prevRng)
	prevViewsTotal, prevViewsByDay := h.collectPrevViews(ctx, projectIDs, prevRng)

	byDay := h.collectOrderOverview(ctx, projectIDs, rng, &snap)
	viewsByDay := make(map[string]int64)
	viewsByPath := make(map[string]int64)
	h.collectViews(ctx, projectIDs, rng, &snap, viewsByDay, viewsByPath)

	symbol := h.currencySymbol(ctx)
	snap.CurrencySymbol = symbol
	snap.Trend = buildTrend(byDay, viewsByDay, prevByDay, prevViewsByDay, rng.Days, rng.Granularity, symbol)
	snap.KPI.RangeSalesLabel = moneyLabel(snap.KPI.RangeSalesCents, symbol)
	if snap.KPI.RangeOrders > 0 {
		snap.KPI.AOVLabel = moneyLabel(snap.KPI.RangeSalesCents/snap.KPI.RangeOrders, symbol)
	} else {
		snap.KPI.AOVLabel = "—"
	}
	if snap.KPI.UniqueVisitors > 0 {
		snap.KPI.ConversionRateLabel = fmt.Sprintf("%.1f%%", float64(snap.KPI.RangeOrders)*100/float64(snap.KPI.UniqueVisitors))
	} else {
		snap.KPI.ConversionRateLabel = "—"
	}
	snap.KPI.SalesChg = overviewChange(snap.KPI.RangeSalesCents, prevOrderKPI.salesCents)
	snap.KPI.OrdersChg = overviewChange(snap.KPI.RangeOrders, prevOrderKPI.orders)
	snap.KPI.CustomersChg = overviewChange(snap.KPI.OrderingCustomers, prevOrderKPI.orderingCustomers)
	snap.KPI.ViewsChg = overviewChange(snap.KPI.PageViews, prevViewsTotal)
	snap.PortsReady = snap.OrdersReady && snap.AnalyticsReady
	return snap
}

type prevOrderTotals struct {
	orders            int64
	salesCents        int64
	orderingCustomers int64
}

func prevOverviewRange(rng workbenchdto.OverviewRange) workbenchdto.OverviewRange {
	days := rng.Days
	if days < 1 {
		days = 1
	}
	from, err := time.Parse(utils.LayoutDay, rng.From)
	if err != nil {
		return rng
	}
	prevTo := from.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))
	return workbenchdto.OverviewRange{
		Key:         rng.Key,
		From:        prevFrom.Format(utils.LayoutDay),
		To:          prevTo.Format(utils.LayoutDay),
		Days:        days,
		Granularity: rng.Granularity,
	}
}

func overviewChange(cur, prev int64) workbenchdto.OverviewChange {
	if prev <= 0 {
		return workbenchdto.OverviewChange{}
	}
	return workbenchdto.OverviewChange{
		HasPrev: true,
		Pct:     float64(cur-prev) * 100 / float64(prev),
	}
}

func (h *Handle) collectPrevOrderOverview(ctx context.Context, projectIDs []string, rng workbenchdto.OverviewRange) (prevOrderTotals, map[string]*workbenchdto.OverviewTrendPoint) {
	if h.overviewOrders == nil {
		return prevOrderTotals{}, nil
	}
	var totals prevOrderTotals
	byDay := make(map[string]*workbenchdto.OverviewTrendPoint, rng.Days)
	for _, pid := range projectIDs {
		if res, err := h.overviewOrders.SummaryByRange(ctx, &orderdto.OrderRangeSummaryReq{
			ProjectID: pid, From: rng.From, To: rng.To,
		}); err == nil && res != nil {
			totals.orders += res.OrderCount
			totals.salesCents += res.NetSales
		}
		if res, err := h.overviewOrders.CustomerGrowthByRange(ctx, &orderdto.CustomerGrowthReq{
			ProjectID: pid, From: rng.From, To: rng.To,
		}); err == nil && res != nil {
			totals.orderingCustomers += res.OrderingCustomers
		}
		if res, err := h.trendSeries(ctx, pid, rng); err == nil && res != nil {
			for _, p := range res.Points {
				pt := byDay[p.Day]
				if pt == nil {
					pt = &workbenchdto.OverviewTrendPoint{Day: p.Day}
					byDay[p.Day] = pt
				}
				pt.Orders += p.OrderCount
				pt.NetSales += p.NetSales
			}
		}
	}
	return totals, byDay
}

func (h *Handle) collectPrevViews(ctx context.Context, projectIDs []string, rng workbenchdto.OverviewRange) (int64, map[string]int64) {
	if h.overviewAnalytics == nil {
		return 0, nil
	}
	var total int64
	viewsByDay := make(map[string]int64, rng.Days)
	for _, pid := range projectIDs {
		res, err := h.overviewAnalytics.Summary(ctx, &analyticsdto.SummaryReq{
			ProjectID: pid, From: rng.From, To: rng.To, PathLimit: 1,
			Granularity: rng.Granularity,
		})
		if err != nil || res == nil {
			continue
		}
		total += res.Total
		for _, d := range res.Daily {
			viewsByDay[d.Day] += d.Views
		}
	}
	return total, viewsByDay
}

func (h *Handle) collectOrderOverview(ctx context.Context, projectIDs []string, rng workbenchdto.OverviewRange, snap *workbenchdto.OverviewSnapshot) map[string]*workbenchdto.OverviewTrendPoint {
	if h.overviewOrders == nil {
		return nil
	}
	snap.OrdersReady = true
	byDay := make(map[string]*workbenchdto.OverviewTrendPoint, rng.Days)
	var products []workbenchdto.OverviewTopProduct
	var repurchasers int64
	var custOrder []string
	custByBucket := make(map[string]int64, rng.Days)

	for _, pid := range projectIDs {

		if res, err := h.overviewOrders.SummaryByRange(ctx, &orderdto.OrderRangeSummaryReq{
			ProjectID: pid, From: rng.From, To: rng.To,
		}); err != nil {
			failOverviewBlock(snap, "order", pid, err)
		} else {
			snap.KPI.RangeOrders += res.OrderCount
			snap.KPI.RangeSalesCents += res.NetSales
			snap.KPI.PaidOrders += res.PaidOrderCount
		}

		if res, err := h.overviewOrders.SoldQuantityByRange(ctx, &orderdto.OrderSoldQuantityReq{
			ProjectID: pid, From: rng.From, To: rng.To,
		}); err != nil {
			failOverviewBlock(snap, "order", pid, err)
		} else {
			snap.KPI.RangeItems += res.Quantity
		}

		if res, err := h.overviewOrders.CustomerGrowthByRange(ctx, &orderdto.CustomerGrowthReq{
			ProjectID: pid, From: rng.From, To: rng.To,
		}); err != nil {
			failOverviewBlock(snap, "order", pid, err)
		} else {
			snap.KPI.OrderingCustomers += res.OrderingCustomers
			snap.KPI.NewCustomers += res.NewCustomers
			snap.KPI.ReturningCustomers += res.ReturningCustomers
			repurchasers += res.Repurchasers
		}

		if res, err := h.overviewOrders.CustomerGrowthTrendByRange(ctx, &orderdto.CustomerGrowthTrendReq{
			ProjectID: pid, From: rng.From, To: rng.To, Grain: customerTrendGrain(rng.Granularity),
		}); err != nil {
			failOverviewBlock(snap, "order", pid, err)
		} else if res != nil {
			for _, p := range res.Points {
				if p == nil {
					continue
				}
				if _, seen := custByBucket[p.Label]; !seen {
					custOrder = append(custOrder, p.Label)
				}
				custByBucket[p.Label] += p.OrderingCustomers
			}
		}

		if res, err := h.overviewOrders.StatusCounts(ctx, &orderdto.OrderStatusCountsReq{ProjectID: pid}); err != nil {
			failOverviewBlock(snap, "order", pid, err)
		} else {
			snap.KPI.ShipPendingCount += res.ShipPendingCount
			snap.KPI.PendingCount += res.PendingCount
			snap.KPI.TotalOrders += res.TotalCount
		}

		if res, err := h.trendSeries(ctx, pid, rng); err != nil {
			failOverviewBlock(snap, "order", pid, err)
		} else {
			for _, p := range res.Points {
				pt := byDay[p.Day]
				if pt == nil {
					pt = &workbenchdto.OverviewTrendPoint{Day: p.Day}
					byDay[p.Day] = pt
				}
				pt.Orders += p.OrderCount
				pt.NetSales += p.NetSales
			}
		}

		if res, err := h.overviewOrders.TopProducts(ctx, &orderdto.OrderTopProductsReq{
			ProjectID: pid, From: rng.From, To: rng.To, Limit: overviewTopLimit,
		}); err != nil {
			failOverviewBlock(snap, "order", pid, err)
		} else {
			for _, it := range res.Items {
				products = append(products, workbenchdto.OverviewTopProduct{
					ProductName: it.ProductName, SKU: it.SKU,
					Quantity: it.Quantity, AmountLabel: it.AmountLabel,
				})
			}
		}
	}
	if snap.KPI.OrderingCustomers > 0 {
		snap.KPI.RepurchaseRateLabel = fmt.Sprintf("%.1f%%", float64(repurchasers)*100/float64(snap.KPI.OrderingCustomers))
	} else {
		snap.KPI.RepurchaseRateLabel = "0.0%"
	}
	if len(custOrder) > 0 {
		snap.CustomerTrend = make([]int64, 0, len(custOrder))
		for _, lbl := range custOrder {
			snap.CustomerTrend = append(snap.CustomerTrend, custByBucket[lbl])
		}
	}
	snap.Top = buildTop(products)
	return byDay
}

func customerTrendGrain(granularity string) string {
	switch granularity {
	case trendGranularityDay, trendGranularityWeek, trendGranularityMonth:
		return granularity
	default:
		return trendGranularityDay
	}
}

func (h *Handle) trendSeries(ctx context.Context, projectID string, rng workbenchdto.OverviewRange) (*orderdto.OrderDailySeriesResp, error) {
	req := &orderdto.OrderDailySeriesReq{ProjectID: projectID, From: rng.From, To: rng.To}
	if rng.Granularity == trendGranularityHour {
		return h.overviewOrders.HourlySeries(ctx, req)
	}
	return h.overviewOrders.DailySeries(ctx, req)
}

func (h *Handle) collectViews(ctx context.Context, projectIDs []string, rng workbenchdto.OverviewRange, snap *workbenchdto.OverviewSnapshot, viewsByDay map[string]int64, viewsByPath map[string]int64) {
	if h.overviewAnalytics == nil {
		return
	}
	snap.AnalyticsReady = true

	kindOfPath := make(map[string]string)
	for _, pid := range projectIDs {
		res, err := h.overviewAnalytics.Summary(ctx, &analyticsdto.SummaryReq{
			ProjectID: pid, From: rng.From, To: rng.To, PathLimit: overviewPathLimit,

			Granularity: rng.Granularity,
		})
		if err != nil {
			failOverviewBlock(snap, "analytics", pid, err)
			continue
		}
		snap.KPI.PageViews += res.Total
		snap.KPI.UniqueVisitors += res.Visitors

		for _, d := range res.Daily {
			viewsByDay[d.Day] += d.Views
		}

		for _, p := range res.Paths {
			viewsByPath[p.Path] += p.Views
		}
		if h.overviewPageKinds == nil {
			continue
		}
		paths := make([]string, 0, len(res.Paths))
		for _, p := range res.Paths {
			paths = append(paths, p.Path)
		}
		kinds, err := h.overviewPageKinds.KindsOfPaths(ctx, pid, paths)
		if err != nil {
			failOverviewBlock(snap, "page", pid, err)
			continue
		}
		for _, p := range res.Paths {
			if kinds[p.Path] == pageenums.PageKindArticle {
				snap.KPI.ArticleViews += p.Views
			}

			if kindOfPath[p.Path] == "" && kinds[p.Path] != "" {
				kindOfPath[p.Path] = kinds[p.Path]
			}
		}
	}
	snap.TopPages = buildTopPages(viewsByPath, kindOfPath)
}

// failOverviewBlock 记录失败的数据块并去重，日志留在控制器侧。
func failOverviewBlock(s *workbenchdto.OverviewSnapshot, block, projectID string, err error) {
	for _, b := range s.FailedBlocks {
		if b == block {
			return
		}
	}
	s.FailedBlocks = append(s.FailedBlocks, block)
	logger.Scene("workbench").With("project_id", projectID).With("block", block).
		Error(err, "概览页取数失败")
}

const (
	trendChartWidth = 900

	trendBarGap = 4

	trendBarMaxWidth = 56

	trendLabelMax = 12
)

func shiftTrendBucketKey(bucket string, shiftDays int, granularity string) string {
	if shiftDays == 0 {
		return trendBucketKey(bucket, granularity)
	}
	if granularity == trendGranularityHour && len(bucket) >= 16 {
		if t, err := time.Parse("2006-01-02 15:04", bucket[:16]); err == nil {
			return t.AddDate(0, 0, shiftDays).Format("2006-01-02 15:04")
		}
	}
	dayPart := bucket
	if len(dayPart) > 10 {
		dayPart = dayPart[:10]
	}
	if t, err := time.Parse(utils.LayoutDay, dayPart); err == nil {
		return trendBucketKey(t.AddDate(0, 0, shiftDays).Format(utils.LayoutDay), granularity)
	}
	return trendBucketKey(bucket, granularity)
}

func buildTrend(byDay map[string]*workbenchdto.OverviewTrendPoint, viewsByDay map[string]int64, prevByDay map[string]*workbenchdto.OverviewTrendPoint, prevViewsByDay map[string]int64, shiftDays int, granularity string, symbol string) []workbenchdto.OverviewTrendPoint {
	buckets := make(map[string]*workbenchdto.OverviewTrendPoint, len(byDay)+len(viewsByDay))
	bucketKey := func(day string) string { return trendBucketKey(day, granularity) }

	at := func(day string) *workbenchdto.OverviewTrendPoint {
		key := bucketKey(day)
		pt := buckets[key]
		if pt == nil {
			pt = &workbenchdto.OverviewTrendPoint{Day: key}
			buckets[key] = pt
		}
		return pt
	}
	for day, p := range byDay {
		pt := at(day)
		pt.Orders += p.Orders
		pt.NetSales += p.NetSales
	}
	for day, v := range viewsByDay {
		at(day).Views += v
	}
	mergePrevTrendBuckets(buckets, prevByDay, prevViewsByDay, shiftDays, granularity)
	points := make([]workbenchdto.OverviewTrendPoint, 0, len(buckets))
	for _, p := range buckets {
		points = append(points, *p)
	}
	slices.SortFunc(points, func(a, b workbenchdto.OverviewTrendPoint) int { return cmp.Compare(a.Day, b.Day) })

	var maxSales, maxViews int64
	for _, p := range points {
		if p.NetSales > maxSales {
			maxSales = p.NetSales
		}
		if p.Views > maxViews {
			maxViews = p.Views
		}
	}
	for i := range points {
		points[i].SalesLabel = moneyLabel(points[i].NetSales, symbol)
		points[i].DayLabel = trendLabel(points[i].Day, granularity)
		points[i].SalesHeightPct = barHeightPct(points[i].NetSales, maxSales)
		points[i].ViewsHeightPct = barHeightPct(points[i].Views, maxViews)
		points[i].SalesBar = workbenchservice.OverviewTrendBar(points[i].SalesHeightPct)
		points[i].ViewsBar = workbenchservice.OverviewTrendBar(points[i].ViewsHeightPct)
	}
	layoutTrendBars(points)
	return points
}

// mergePrevTrendBuckets 把上期序列正向平移后只回填当期已有的时间桶，避免稀疏区间凭空多出当期外点位。
func mergePrevTrendBuckets(buckets map[string]*workbenchdto.OverviewTrendPoint, prevByDay map[string]*workbenchdto.OverviewTrendPoint, prevViewsByDay map[string]int64, shiftDays int, granularity string) {
	for day, p := range prevByDay {
		key := shiftTrendBucketKey(day, shiftDays, granularity)
		if pt := buckets[key]; pt != nil {
			pt.PrevOrders += p.Orders
			pt.PrevNetSales += p.NetSales
		}
	}
	for day, v := range prevViewsByDay {
		key := shiftTrendBucketKey(day, shiftDays, granularity)
		if pt := buckets[key]; pt != nil {
			pt.PrevViews += v
		}
	}
}

func trendBucketKey(bucket, granularity string) string {
	switch granularity {
	case trendGranularityWeek:
		return weekStartOf(bucket[:min(10, len(bucket))])
	case trendGranularityMonth:
		if len(bucket) >= 7 {
			return bucket[:7]
		}
		return bucket
	default:
		return bucket
	}
}

func trendLabel(bucket, granularity string) string {
	switch granularity {
	case trendGranularityHour:
		if len(bucket) >= 16 {
			return bucket[11:16]
		}
	case trendGranularityMonth:
		return bucket
	default:
		if len(bucket) >= 10 {
			return bucket[5:10]
		}
	}
	return bucket
}

func barHeightPct(v, max int64) int {
	if max <= 0 {
		return 0
	}
	pct := int(v * 100 / max)
	if v > 0 && pct < 4 {
		pct = 4
	}
	return pct
}

func layoutTrendBars(points []workbenchdto.OverviewTrendPoint) {
	n := len(points)
	if n == 0 {
		return
	}
	step := trendChartWidth / n
	if step < 1 {
		step = 1
	}
	barWidth := step - trendBarGap
	if barWidth < 2 {

		barWidth = 2
	}

	if barWidth > trendBarMaxWidth {
		barWidth = trendBarMaxWidth
	}
	labelEvery := (n + trendLabelMax - 1) / trendLabelMax

	lastThinned := ((n - 1) / labelEvery) * labelEvery

	labelX := func(x, w int, anchor string) int {
		switch anchor {
		case trendAnchorStart:
			return x
		case trendAnchorEnd:
			return x + w
		default:
			return x + w/2
		}
	}
	for i := range points {
		points[i].X = i*step + (step-barWidth)/2
		points[i].BarWidth = barWidth
		points[i].ShowLabel = i%labelEvery == 0 ||
			(i == n-1 && i-lastThinned >= labelEvery/2)

		anchor := trendAnchorMiddle
		if n > 1 && i == 0 {
			anchor = trendAnchorStart
		} else if n > 1 && i == n-1 {
			anchor = trendAnchorEnd
		}
		points[i].LabelAnchor = anchor
		points[i].LabelX = labelX(points[i].X, barWidth, anchor)
	}
}

const (
	trendAnchorStart  = "start"
	trendAnchorMiddle = "middle"
	trendAnchorEnd    = "end"
)

func weekStartOf(day string) string {
	t, err := time.Parse(utils.LayoutDay, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)).Format(utils.LayoutDay)
}

func buildTopPages(viewsByPath map[string]int64, kindOfPath map[string]string) []workbenchdto.OverviewTopPage {
	items := make([]workbenchdto.OverviewTopPage, 0, len(viewsByPath))
	for path, views := range viewsByPath {
		kind := kindOfPath[path]
		items = append(items, workbenchdto.OverviewTopPage{
			Path: path, Views: views, Kind: kind, KindKey: overviewPageKindKey(kind),
		})
	}
	slices.SortFunc(items, func(a, b workbenchdto.OverviewTopPage) int {
		return cmp.Or(cmp.Compare(b.Views, a.Views), cmp.Compare(a.Path, b.Path))
	})
	if len(items) > overviewPageTopLimit {
		items = items[:overviewPageTopLimit]
	}
	for i := range items {
		items[i].Rank = i + 1
	}
	return items
}

func overviewPageKindKey(kind string) string {
	switch kind {
	case pageenums.PageKindHome:
		return workbenchenums.DashboardPageKindHome
	case pageenums.PageKindPage:
		return workbenchenums.DashboardPageKindPage
	case pageenums.PageKindArticle:
		return workbenchenums.DashboardPageKindArticle
	case pageenums.PageKindTag:
		return workbenchenums.DashboardPageKindTag
	case pageenums.PageKindArchive:
		return workbenchenums.DashboardPageKindArchive
	case pageenums.PageKindSearch:
		return workbenchenums.DashboardPageKindSearch

	case pageenums.PageKindNotFound:
		return workbenchenums.DashboardPageKindNotFound
	default:
		return ""
	}
}

func buildTop(products []workbenchdto.OverviewTopProduct) []workbenchdto.OverviewTopProduct {
	if len(products) == 0 {
		return nil
	}
	slices.SortStableFunc(products, func(a, b workbenchdto.OverviewTopProduct) int {
		return cmp.Or(
			cmp.Compare(b.Quantity, a.Quantity),
			cmp.Compare(a.ProductName, b.ProductName),
			cmp.Compare(a.SKU, b.SKU),
		)
	})
	if len(products) > overviewTopLimit {
		products = products[:overviewTopLimit]
	}
	for i := range products {
		products[i].Rank = i + 1
	}
	return products
}

func moneyLabel(cents int64, symbol string) string {
	raw := formatCents(cents)
	sym := strings.TrimSpace(symbol)
	if sym == "" {
		return raw
	}

	return sym + raw
}

func formatCents(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	intPart := cents / 100
	frac := cents % 100
	digits := strconv.FormatInt(intPart, 10)
	var b strings.Builder
	for i, ch := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	out := fmt.Sprintf("%s.%02d", b.String(), frac)
	if neg {
		return "-" + out
	}
	return out
}

const dashboardPath = "/admin"

const (
	rangeToday     = "today"
	rangeYesterday = "yesterday"
	rangeWeek      = "week"
	rangeMonth     = "month"
	rangeYear      = "year"
	rangeCustom    = "custom"
)

const rangeDefault = rangeWeek

const rangeMaxDays = 366

const trendDailyMaxDays = 31

const trendHourlyMaxDays = 2

const (
	trendGranularityHour  = "hour"
	trendGranularityDay   = "day"
	trendGranularityWeek  = "week"
	trendGranularityMonth = "month"
)

var trendGranularityKeys = []string{
	trendGranularityHour,
	trendGranularityDay,
	trendGranularityWeek,
	trendGranularityMonth,
}

func granularityLabelKey(g string) string {
	switch g {
	case trendGranularityHour:
		return "dashTrendGranHr"
	case trendGranularityDay:
		return "dashGranDay"
	case trendGranularityWeek:
		return "dashGranWeek"
	case trendGranularityMonth:
		return "dashGranMonth"
	default:
		return ""
	}
}

func defaultGranularity(days int) string {
	switch {
	case days <= trendHourlyMaxDays:
		return trendGranularityHour
	case days > trendDailyMaxDays:
		return trendGranularityWeek
	default:
		return trendGranularityDay
	}
}

func parseOverviewRange(c *web.Ctx, today time.Time) workbenchdto.OverviewRange {
	req, err := binding.ParseQuery[workbenchdto.DashboardQueryReq](c)
	if err != nil {
		req = &workbenchdto.DashboardQueryReq{}
	}
	key := strings.TrimSpace(req.Range)
	if key == "" {
		key = rangeDefault
	}
	day := func(t time.Time) string { return t.Format(utils.LayoutDay) }

	var r workbenchdto.OverviewRange
	switch key {
	case rangeToday:
		d := day(today)
		r = newRange(rangeToday, d, d, false)
	case rangeYesterday:
		d := day(today.AddDate(0, 0, -1))
		r = newRange(rangeYesterday, d, d, false)
	case rangeWeek:
		r = defaultRange(today)
	case rangeMonth:
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		r = newRange(rangeMonth, day(first), day(today), false)
	case rangeYear:
		first := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		r = newRange(rangeYear, day(first), day(today), false)
	case rangeCustom:
		r = parseCustomRange(req, today)
	default:

		r = defaultRange(today)
	}
	return applyGranularity(r, req.Granularity)
}

func granularityTitleKey(g string) string {
	switch g {
	case trendGranularityHour:
		return "dashTrendTtlHr"
	case trendGranularityDay:
		return "dashTrendTtlDay"
	case trendGranularityWeek:
		return "dashTitleWeek"
	case trendGranularityMonth:
		return "dashTitleMonth"
	default:
		return ""
	}
}

func applyGranularity(r workbenchdto.OverviewRange, raw string) workbenchdto.OverviewRange {
	if g := strings.TrimSpace(raw); isTrendGranularity(g) {
		if g != trendGranularityHour || r.Days <= trendHourlyMaxDays {
			r.Granularity = g
		}
	}
	r.GranularityTitleKey = granularityTitleKey(r.Granularity)
	return r
}

func isTrendGranularity(g string) bool {
	for _, k := range trendGranularityKeys {
		if k == g {
			return true
		}
	}
	return false
}

func defaultRange(today time.Time) workbenchdto.OverviewRange {
	offset := (int(today.Weekday()) + 6) % 7
	d := func(t time.Time) string { return t.Format(utils.LayoutDay) }
	return newRange(rangeDefault, d(today.AddDate(0, 0, -offset)), d(today), false)
}

func parseCustomRange(req *workbenchdto.DashboardQueryReq, today time.Time) workbenchdto.OverviewRange {
	from, errFrom := time.Parse(utils.LayoutDay, strings.TrimSpace(req.From))
	to, errTo := time.Parse(utils.LayoutDay, strings.TrimSpace(req.To))
	if errFrom != nil || errTo != nil {
		return defaultRange(today)
	}
	from, to = from.UTC(), to.UTC()
	clamped := false
	if from.After(to) {
		from, to = to, from
		clamped = true
	}
	if to.After(today) {
		to = today
		clamped = true
	}
	if days := int(to.Sub(from).Hours()/24) + 1; days > rangeMaxDays {
		from = to.AddDate(0, 0, -(rangeMaxDays - 1))
		clamped = true
	}
	r := newRange(rangeCustom, from.Format(utils.LayoutDay), to.Format(utils.LayoutDay), clamped)
	return r
}

func newRange(key, from, to string, clamped bool) workbenchdto.OverviewRange {
	f, errF := time.Parse(utils.LayoutDay, from)
	t, errT := time.Parse(utils.LayoutDay, to)
	days := 1
	if errF == nil && errT == nil {
		days = int(t.Sub(f).Hours()/24) + 1
		if days < 1 {
			days = 1
		}
	}
	return workbenchdto.OverviewRange{
		Key:         key,
		From:        from,
		To:          to,
		Days:        days,
		Granularity: defaultGranularity(days),
		Clamped:     clamped,
	}
}

func granularityPresetURL(c *web.Ctx, g string, active workbenchdto.OverviewRange) string {
	q := url.Values{}
	if p := strings.TrimSpace(dashboardProject(c)); p != "" {
		q.Set("project", p)
	}
	q.Set("range", active.Key)
	if active.Key == rangeCustom {
		q.Set("from", active.From)
		q.Set("to", active.To)
	}
	q.Set("granularity", g)
	return dashboardPath + "?" + q.Encode()
}

func granularityPresets(c *web.Ctx, active workbenchdto.OverviewRange) []workbenchdto.GranularityPreset {
	out := make([]workbenchdto.GranularityPreset, 0, len(trendGranularityKeys))
	for _, g := range trendGranularityKeys {
		out = append(out, workbenchdto.GranularityPreset{
			Key:      g,
			LabelKey: granularityLabelKey(g),
			Label:    granularityLabel(g),
			URL:      granularityPresetURL(c, g, active),
			Active:   active.Granularity == g,
		})
	}
	return out
}

func granularityLabel(g string) string {
	switch g {
	case trendGranularityHour:
		return "小时"
	case trendGranularityDay:
		return "天"
	case trendGranularityWeek:
		return "周"
	case trendGranularityMonth:
		return "月"
	default:
		return g
	}
}

func rangePresetURL(c *web.Ctx, key, from, to string) string {
	q := url.Values{}
	if p := strings.TrimSpace(dashboardProject(c)); p != "" {
		q.Set("project", p)
	}
	q.Set("range", key)
	if key == rangeCustom {
		if from != "" {
			q.Set("from", from)
		}
		if to != "" {
			q.Set("to", to)
		}
	}
	return dashboardPath + "?" + q.Encode()
}

func rangeLabelKey(key string) string {
	switch key {
	case rangeToday:
		return "dashRangeToday"
	case rangeYesterday:
		return "dashYesterday"
	case rangeWeek:
		return "dashRangeWeek"
	case rangeMonth:
		return "dashRangeMonth"
	case rangeYear:
		return "dashRangeYear"
	case rangeCustom:
		return "dashRangeCustom"
	default:
		return ""
	}
}

func rangePresets(c *web.Ctx, active workbenchdto.OverviewRange) []workbenchdto.RangePreset {
	keys := []string{rangeToday, rangeYesterday, rangeWeek, rangeMonth, rangeYear, rangeCustom}
	out := make([]workbenchdto.RangePreset, 0, len(keys))
	for _, k := range keys {
		out = append(out, workbenchdto.RangePreset{
			Key:      k,
			LabelKey: rangeLabelKey(k),
			Label:    rangePresetLabel(k),
			URL:      rangePresetURL(c, k, active.From, active.To),
			Active:   active.Key == k,
		})
	}
	return out
}

func rangePresetLabel(key string) string {
	switch key {
	case rangeToday:
		return "今日"
	case rangeYesterday:
		return "昨日"
	case rangeWeek:
		return "本周"
	case rangeMonth:
		return "本月"
	case rangeYear:
		return "本年"
	case rangeCustom:
		return "自定义"
	default:
		return key
	}
}

// dashboardProject 读概览页的项目筛选；绑定失败按无筛选处理（与旧的空值语义一致）。
func dashboardProject(c *web.Ctx) string {
	req, err := binding.ParseQuery[workbenchdto.DashboardQueryReq](c)
	if err != nil {
		return ""
	}
	return req.Project
}

func withPresets(c *web.Ctx, snap workbenchdto.OverviewSnapshot) workbenchdto.OverviewSnapshot {
	snap.Presets = rangePresets(c, snap.Range)
	snap.GranularityPresets = granularityPresets(c, snap.Range)
	return snap
}
