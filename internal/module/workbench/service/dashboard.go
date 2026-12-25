package service

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	analyticsdto "go_wp/internal/module/analytics/dto"
	orderdto "go_wp/internal/module/order/dto"
	pageenums "go_wp/internal/module/page/enums"
	projectcontract "go_wp/internal/module/project/contract"
	projectenums "go_wp/internal/module/project/enums"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

// DashboardPageTemplate 是后台概览页模板。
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

// Dashboard 按后台已挂载的权限分别读取经营、客户和流量数据。
type Dashboard struct {
	projects   projectcontract.ProjectIDs
	orders     OverviewOrderPort
	analytics  OverviewAnalyticsPort
	pageKinds  OverviewPageKindPort
	currencies OverviewCurrencyPort
}

type DashboardAccess struct {
	Orders, Customers, Analytics bool
}

func NewDashboard(projects projectcontract.ProjectIDs, orders OverviewOrderPort, analytics OverviewAnalyticsPort, kinds OverviewPageKindPort, currencies OverviewCurrencyPort) *Dashboard {
	return &Dashboard{projects: projects, orders: orders, analytics: analytics, pageKinds: kinds, currencies: currencies}
}

func (s *Dashboard) Overview(ctx context.Context, q *workbenchdto.DashboardQueryReq, access DashboardAccess) (*workbenchdto.OverviewSnapshot, error) {
	if s == nil || s.projects == nil {
		if access != (DashboardAccess{}) || strings.TrimSpace(q.Project) != "" {
			return nil, errors.New("工程目录不可用")
		}
		return &workbenchdto.OverviewSnapshot{}, nil
	}
	ids, err := s.projects.ListProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	project := strings.TrimSpace(q.Project)
	if project != "" {
		if !slices.Contains(ids, project) {
			return nil, facing.WithStatus(projectenums.Err(projectenums.ErrProjectNotFound), http.StatusNotFound)
		}
		ids = []string{project}
	}
	snap := s.collectOverview(ctx, ids, parseOverviewRange(q, time.Now().UTC()), access)
	snap.Project = project
	return &snap, nil
}

func (s *Dashboard) currencySymbol(ctx context.Context) string {
	code := strings.TrimSpace(i18n.GetDefaultCurrency())
	if s.currencies == nil || code == "" {
		return code
	}
	opts, err := s.currencies.ListDictOptions(ctx, "currency")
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

// 同一来源的两期、所有工程必须同时成功。失败时丢弃该组的部分累计值，其他来源独立保留。
func (s *Dashboard) collectOverview(ctx context.Context, ids []string, rng workbenchdto.OverviewRange, access DashboardAccess) workbenchdto.OverviewSnapshot {
	snap := workbenchdto.OverviewSnapshot{Range: rng}
	previous := prevOverviewRange(rng)
	var cur, prev period
	var products []workbenchdto.OverviewTopProduct
	var pages []workbenchdto.OverviewTopPage
	var customers []int64
	if access.Orders && s.orders == nil {
		failOverviewBlock(&snap, "order", errors.New("订单数据源不可用"))
	}
	if access.Customers && s.orders == nil {
		failOverviewBlock(&snap, "customer", errors.New("客户数据源不可用"))
	}
	if access.Analytics && (s.analytics == nil || s.pageKinds == nil) {
		failOverviewBlock(&snap, "analytics", errors.New("访问数据源不可用"))
	}
	if access.Orders && s.orders != nil {
		var err error
		products, err = s.orderFacts(ctx, ids, rng, previous, &cur, &prev)
		if err != nil {
			failOverviewBlock(&snap, "order", err)
		} else {
			snap.OrdersReady = true
			snap.KPI = cur.orders
			snap.CurrencySymbol = s.currencySymbol(ctx)
			snap.Top = buildTop(products)
			if snap.KPI.RangeOrders > 0 {
				snap.KPI.AOVCents = snap.KPI.RangeSalesCents / snap.KPI.RangeOrders
			}
			snap.KPI.SalesChg = overviewChange(snap.KPI.RangeSalesCents, prev.orders.RangeSalesCents)
		}
	}
	if access.Customers && s.orders != nil {
		var err error
		customers, err = s.customerFacts(ctx, ids, rng, previous, &cur, &prev)
		if err != nil {
			failOverviewBlock(&snap, "customer", err)
		} else {
			snap.CustomersReady = true
			snap.CustomerTrend = customers
			snap.KPI.OrderingCustomers = cur.growth.OrderingCustomers
			snap.KPI.NewCustomers = cur.growth.NewCustomers
			snap.KPI.ReturningCustomers = cur.growth.ReturningCustomers
			if cur.growth.OrderingCustomers > 0 {
				snap.KPI.RepurchaseRatePct = float64(cur.growth.Repurchasers) * 100 / float64(cur.growth.OrderingCustomers)
			}
			snap.KPI.CustomersChg = overviewChange(cur.growth.OrderingCustomers, prev.growth.OrderingCustomers)
		}
	}
	if access.Analytics && s.analytics != nil && s.pageKinds != nil {
		var err error
		pages, err = s.trafficFacts(ctx, ids, rng, previous, &cur, &prev)
		if err != nil {
			failOverviewBlock(&snap, "analytics", err)
		} else {
			snap.AnalyticsReady = true
			snap.TopPages = pages
			snap.KPI.PageViews = cur.total
			snap.KPI.UniqueVisitors = cur.visitors
			snap.KPI.ArticleViews = cur.articles
			snap.KPI.ViewsChg = overviewChange(cur.total, prev.total)
			if snap.OrdersReady && cur.visitors > 0 {
				snap.KPI.ConversionRatePct = float64(snap.KPI.RangeOrders) * 100 / float64(cur.visitors)
			}
		}
	}
	if !snap.OrdersReady {
		cur.series, prev.series = nil, nil
	}
	if !snap.AnalyticsReady {
		cur.views, prev.views = nil, nil
	}
	snap.Trend = buildTrend(cur.series, cur.views, prev.series, prev.views, rng.Days, rng.Granularity)
	return snap
}

type period struct {
	orders                    workbenchdto.OverviewKPI
	series                    map[string]*workbenchdto.OverviewTrendPoint
	growth                    orderdto.CustomerGrowthResp
	total, visitors, articles int64
	views                     map[string]int64
}

// 缺失响应不等价于空数据，后者由非空响应中的零值表示。
func required[T any](value *T, err error) (*T, error) {
	if err == nil && value == nil {
		err = errors.New("概览数据源未返回响应")
	}
	return value, err
}

func failOverviewBlock(s *workbenchdto.OverviewSnapshot, block string, err error) {
	s.FailedBlocks = append(s.FailedBlocks, block)
	logger.Scene("workbench").With("block", block).Error(err, "概览页取数失败")
}

func (s *Dashboard) orderFacts(ctx context.Context, ids []string, rng, previous workbenchdto.OverviewRange, cur, prev *period) ([]workbenchdto.OverviewTopProduct, error) {
	var products []workbenchdto.OverviewTopProduct
	for _, window := range []struct {
		rng  workbenchdto.OverviewRange
		dest *period
	}{{previous, prev}, {rng, cur}} {
		r, dest := window.rng, window.dest
		dest.series = make(map[string]*workbenchdto.OverviewTrendPoint)
		for _, id := range ids {
			summary, err := required(s.orders.SummaryByRange(ctx, &orderdto.OrderRangeSummaryReq{ProjectID: id, From: r.From, To: r.To}))
			if err != nil {
				return nil, err
			}
			dest.orders.RangeOrders += summary.OrderCount
			dest.orders.RangeSalesCents += summary.NetSales
			dest.orders.PaidOrders += summary.PaidOrderCount
			series, err := required(s.trendSeries(ctx, id, r))
			if err != nil {
				return nil, err
			}
			for _, point := range series.Points {
				p := dest.series[point.Day]
				if p == nil {
					p = &workbenchdto.OverviewTrendPoint{Day: point.Day}
					dest.series[point.Day] = p
				}
				p.Orders += point.OrderCount
				p.NetSales += point.NetSales
			}
			if dest == prev {
				continue
			}
			sold, err := required(s.orders.SoldQuantityByRange(ctx, &orderdto.OrderSoldQuantityReq{ProjectID: id, From: r.From, To: r.To}))
			if err != nil {
				return nil, err
			}
			dest.orders.RangeItems += sold.Quantity
			status, err := required(s.orders.StatusCounts(ctx, &orderdto.OrderStatusCountsReq{ProjectID: id}))
			if err != nil {
				return nil, err
			}
			dest.orders.ShipPendingCount += status.ShipPendingCount
			dest.orders.PendingCount += status.PendingCount
			dest.orders.TotalOrders += status.TotalCount
			top, err := required(s.orders.TopProducts(ctx, &orderdto.OrderTopProductsReq{ProjectID: id, From: r.From, To: r.To, Limit: overviewTopLimit}))
			if err != nil {
				return nil, err
			}
			for _, item := range top.Items {
				products = append(products, workbenchdto.OverviewTopProduct{ProductName: item.ProductName, SKU: item.SKU, Quantity: item.Quantity, Amount: item.Amount})
			}
		}
	}
	return products, nil
}

func (s *Dashboard) customerFacts(ctx context.Context, ids []string, rng, previous workbenchdto.OverviewRange, cur, prev *period) ([]int64, error) {
	var trend []int64
	for _, id := range ids {
		before, err := required(s.orders.CustomerGrowthByRange(ctx, &orderdto.CustomerGrowthReq{ProjectID: id, From: previous.From, To: previous.To}))
		if err != nil {
			return nil, err
		}
		prev.growth.OrderingCustomers += before.OrderingCustomers
		growth, err := required(s.orders.CustomerGrowthByRange(ctx, &orderdto.CustomerGrowthReq{ProjectID: id, From: rng.From, To: rng.To}))
		if err != nil {
			return nil, err
		}
		cur.growth.OrderingCustomers += growth.OrderingCustomers
		cur.growth.NewCustomers += growth.NewCustomers
		cur.growth.ReturningCustomers += growth.ReturningCustomers
		cur.growth.Repurchasers += growth.Repurchasers
		series, err := required(s.orders.CustomerGrowthTrendByRange(ctx, &orderdto.CustomerGrowthTrendReq{ProjectID: id, From: rng.From, To: rng.To, Grain: customerTrendGrain(rng.Granularity)}))
		if err != nil {
			return nil, err
		}
		// 下游按相同粒度补齐整个时间轴。按位置求和，避免跨年同名日期合并。
		if len(series.Points) == 0 {
			continue
		}
		if trend == nil {
			trend = make([]int64, len(series.Points))
		}
		if len(trend) != len(series.Points) {
			return nil, errors.New("客户趋势窗口不一致")
		}
		for i, p := range series.Points {
			if p == nil {
				return nil, errors.New("客户趋势缺少时间桶")
			}
			trend[i] += p.OrderingCustomers
		}
	}
	return trend, nil
}

func (s *Dashboard) trafficFacts(ctx context.Context, ids []string, rng, previous workbenchdto.OverviewRange, cur, prev *period) ([]workbenchdto.OverviewTopPage, error) {
	counts := map[string]int64{}
	kinds := map[string]string{}
	for _, window := range []struct {
		rng  workbenchdto.OverviewRange
		dest *period
	}{{previous, prev}, {rng, cur}} {
		r, dest := window.rng, window.dest
		dest.views = map[string]int64{}
		for _, id := range ids {
			q := &analyticsdto.SummaryReq{ProjectID: id, From: r.From, To: r.To, Granularity: r.Granularity, SkipBreakdown: true, SkipPaths: dest == prev, PathLimit: overviewPathLimit}
			summary, err := required(s.analytics.Summary(ctx, q))
			if err != nil {
				return nil, err
			}
			dest.total += summary.Total
			dest.visitors += summary.Visitors
			for _, p := range summary.Daily {
				dest.views[p.Day] += p.Views
			}
			if dest == prev {
				continue
			}
			paths := summary.Paths
			for seen := int64(0); len(paths) > 0 || seen < summary.PathTotal; {
				if len(paths) == 0 {
					return nil, errors.New("缺失访问路径")
				}
				keys := make([]string, 0, len(paths))
				for _, p := range paths {
					keys = append(keys, p.Path)
				}
				found, err := s.pageKinds.KindsOfPaths(ctx, id, keys)
				if err != nil {
					return nil, err
				}
				for _, p := range paths {
					kind := found[p.Path]
					if kind == pageenums.PageKindArticle {
						dest.articles += p.Views
					}
					if old, ok := kinds[p.Path]; ok && old != kind {
						kind = ""
					}
					kinds[p.Path] = kind
					counts[p.Path] += p.Views
				}
				seen += int64(len(paths))
				if seen >= summary.PathTotal {
					break
				}
				tail := paths[len(paths)-1]
				q.PathAfter, q.PathAfterViews = tail.Path, tail.Views
				more, err := required(s.analytics.Summary(ctx, q))
				if err != nil {
					return nil, err
				}
				if len(more.Paths) == 0 || more.Paths[0].Path == tail.Path {
					return nil, errors.New("访问路径游标未推进")
				}
				paths = more.Paths
			}

		}
	}
	return buildTopPages(counts, kinds), nil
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

func customerTrendGrain(granularity string) string {
	switch granularity {
	case trendGranularityDay, trendGranularityWeek, trendGranularityMonth:
		return granularity
	default:
		return trendGranularityDay
	}
}

func (s *Dashboard) trendSeries(ctx context.Context, projectID string, rng workbenchdto.OverviewRange) (*orderdto.OrderDailySeriesResp, error) {
	req := &orderdto.OrderDailySeriesReq{ProjectID: projectID, From: rng.From, To: rng.To}
	if rng.Granularity == trendGranularityHour {
		return s.orders.HourlySeries(ctx, req)
	}
	return s.orders.DailySeries(ctx, req)
}

func shiftTrendBucketKey(bucket string, shiftDays int, granularity string) string {
	if shiftDays == 0 {
		return trendBucketKey(bucket, granularity)
	}
	if granularity == trendGranularityHour && len(bucket) >= 16 {
		if t, err := time.Parse(utils.LayoutHour, bucket[:16]); err == nil {
			return t.AddDate(0, 0, shiftDays).Format(utils.LayoutHour)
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

func buildTrend(byDay map[string]*workbenchdto.OverviewTrendPoint, viewsByDay map[string]int64, prevByDay map[string]*workbenchdto.OverviewTrendPoint, prevViewsByDay map[string]int64, shiftDays int, granularity string) []workbenchdto.OverviewTrendPoint {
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

	return points
}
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
			Path: path, Views: views, Kind: kind,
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

func parseOverviewRange(req *workbenchdto.DashboardQueryReq, today time.Time) workbenchdto.OverviewRange {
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

func applyGranularity(r workbenchdto.OverviewRange, raw string) workbenchdto.OverviewRange {
	if g := strings.TrimSpace(raw); isTrendGranularity(g) {
		if g != trendGranularityHour || r.Days <= trendHourlyMaxDays {
			r.Granularity = g
		}
	}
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
	from, to, err := utils.ParseDateRangeUTC(req.From, req.To)
	if err != nil {
		return defaultRange(today)
	}
	clamped := false
	if from.After(to) {
		from, to = to, from
		clamped = true
	}
	if to.After(today) {
		to = today
		clamped = true
	}
	if from.After(to) {
		from = to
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

// Metrics 不返回商品、页面或逐日明细，保证工具上下文只包含汇总指标。
func (s *Dashboard) Metrics(ctx context.Context, q *workbenchdto.MetricsQuery, access DashboardAccess) (*workbenchdto.OverviewSnapshot, error) {
	if access == (DashboardAccess{}) {
		return nil, facing.WithStatus(errors.New("overview denied"), http.StatusForbidden)
	}
	result, e := s.Overview(ctx, &workbenchdto.DashboardQueryReq{Project: q.ProjectID, Range: q.Period}, access)
	if e != nil {
		return nil, e
	}
	result.Trend = nil
	result.Top = nil
	result.TopPages = nil
	result.CustomerTrend = nil
	return result, nil
}
