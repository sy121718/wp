package service

import (
	"context"
	"errors"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	ordercontract "go_wp/internal/module/order/contract"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
)

type stubOrderPort struct {
	summary       map[string]*ordercontract.OrderRangeSummaryResp
	status        map[string]*ordercontract.OrderStatusCountsResp
	daily         map[string]*ordercontract.OrderDailySeriesResp
	top           map[string]*ordercontract.OrderTopProductsResp
	items         map[string]*ordercontract.OrderSoldQuantityResp
	growth        map[string]*ordercontract.CustomerGrowthResp
	customerTrend map[string]*ordercontract.CustomerGrowthTrendResp
	failWith      error
	calls         int

	growthReq *ordercontract.CustomerGrowthReq
}

func (s *stubOrderPort) CustomerGrowthByRange(_ context.Context, req *ordercontract.CustomerGrowthReq) (*ordercontract.CustomerGrowthResp, error) {
	s.growthReq = req
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.growth[req.ProjectID]; ok {
		return res, nil
	}
	return &ordercontract.CustomerGrowthResp{ProjectID: req.ProjectID}, nil
}

func (s *stubOrderPort) CustomerGrowthTrendByRange(_ context.Context, req *ordercontract.CustomerGrowthTrendReq) (*ordercontract.CustomerGrowthTrendResp, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.customerTrend[req.ProjectID]; ok {
		return res, nil
	}
	return &ordercontract.CustomerGrowthTrendResp{ProjectID: req.ProjectID}, nil
}

func (s *stubOrderPort) SummaryByRange(_ context.Context, req *ordercontract.OrderRangeSummaryReq) (*ordercontract.OrderRangeSummaryResp, error) {
	s.calls++
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.summary[req.ProjectID]; ok {
		return res, nil
	}
	return &ordercontract.OrderRangeSummaryResp{ProjectID: req.ProjectID}, nil
}

func (s *stubOrderPort) StatusCounts(_ context.Context, req *ordercontract.OrderStatusCountsReq) (*ordercontract.OrderStatusCountsResp, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.status[req.ProjectID]; ok {
		return res, nil
	}
	return &ordercontract.OrderStatusCountsResp{ProjectID: req.ProjectID}, nil
}

func (s *stubOrderPort) DailySeries(_ context.Context, req *ordercontract.OrderDailySeriesReq) (*ordercontract.OrderDailySeriesResp, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.daily[req.ProjectID]; ok {
		return res, nil
	}
	return &ordercontract.OrderDailySeriesResp{ProjectID: req.ProjectID}, nil
}

func (s *stubOrderPort) HourlySeries(_ context.Context, req *ordercontract.OrderDailySeriesReq) (*ordercontract.OrderDailySeriesResp, error) {
	return s.DailySeries(context.Background(), req)
}

func (s *stubOrderPort) TopProducts(_ context.Context, req *ordercontract.OrderTopProductsReq) (*ordercontract.OrderTopProductsResp, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.top[req.ProjectID]; ok {
		return res, nil
	}
	return &ordercontract.OrderTopProductsResp{ProjectID: req.ProjectID}, nil
}

func (s *stubOrderPort) SoldQuantityByRange(_ context.Context, req *ordercontract.OrderSoldQuantityReq) (*ordercontract.OrderSoldQuantityResp, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.items[req.ProjectID]; ok {
		return res, nil
	}
	return &ordercontract.OrderSoldQuantityResp{ProjectID: req.ProjectID}, nil
}

type stubAnalyticsPort struct {
	byProject map[string]*analyticscontract.SummaryResp
	failWith  error
}

func (s *stubAnalyticsPort) Summary(_ context.Context, req *analyticscontract.SummaryReq) (*analyticscontract.SummaryResp, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.byProject[req.ProjectID]; ok {
		return res, nil
	}
	return &analyticscontract.SummaryResp{ProjectID: req.ProjectID}, nil
}

type stubPageKindPort struct {
	byProject map[string]map[string]string
	failWith  error
}

func (s *stubPageKindPort) KindsOfPaths(_ context.Context, projectID string, _ []string) (map[string]string, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	if res, ok := s.byProject[projectID]; ok {
		return res, nil
	}
	return map[string]string{}, nil
}

func TestCollectOverviewAggregatesAcrossProjects(t *testing.T) {
	orders := &stubOrderPort{
		summary: map[string]*ordercontract.OrderRangeSummaryResp{
			"p1": {OrderCount: 3, PaidOrderCount: 3, NetSales: 10000, NetSalesLabel: "100.00"},
			"p2": {OrderCount: 4, PaidOrderCount: 4, NetSales: 20050, NetSalesLabel: "200.50"},
		},
		status: map[string]*ordercontract.OrderStatusCountsResp{
			"p1": {ShipPendingCount: 2, PendingCount: 1, TotalCount: 10},
			"p2": {ShipPendingCount: 3, PendingCount: 0, TotalCount: 20},
		},
		daily: map[string]*ordercontract.OrderDailySeriesResp{
			"p1": {Points: []ordercontract.OrderDailyPointDTO{
				{Day: "2026-09-29", OrderCount: 1, NetSales: 1000},
				{Day: "2026-10-05", OrderCount: 2, NetSales: 9000},
			}},
			"p2": {Points: []ordercontract.OrderDailyPointDTO{
				{Day: "2026-09-29", OrderCount: 2, NetSales: 500},
				{Day: "2026-10-05", OrderCount: 2, NetSales: 1000},
			}},
		},
		top: map[string]*ordercontract.OrderTopProductsResp{
			"p1": {Items: []ordercontract.OrderTopProductItemDTO{{ProductName: "A", SKU: "A-1", Quantity: 5, Amount: 5000, AmountLabel: "50.00"}}},
			"p2": {Items: []ordercontract.OrderTopProductItemDTO{{ProductName: "B", SKU: "B-1", Quantity: 9, Amount: 9000, AmountLabel: "90.00"}}},
		},
		items: map[string]*ordercontract.OrderSoldQuantityResp{
			"p1": {Quantity: 5},
			"p2": {Quantity: 9},
		},
	}

	analytics := &stubAnalyticsPort{byProject: map[string]*analyticscontract.SummaryResp{
		"p1": {Total: 45, Daily: []analyticscontract.DailyCount{
			{Day: "2026-09-29", Views: 40},
			{Day: "2026-10-04", Views: 5},
		}, Paths: []analyticscontract.PathCount{
			{Path: "/blog/a", Views: 30},
			{Path: "/about", Views: 7},
		}},
		"p2": {Total: 60, Daily: []analyticscontract.DailyCount{
			{Day: "2026-10-05", Views: 60},
		}, Paths: []analyticscontract.PathCount{{Path: "/blog/b", Views: 12}}},
	}}
	kinds := &stubPageKindPort{byProject: map[string]map[string]string{
		"p1": {"/blog/a": "article", "/about": "page"},
		"p2": {"/blog/b": "article"},
	}}

	h := NewDashboard(nil, orders, analytics, kinds, nil)
	snap := h.collectOverview(context.Background(), []string{"p1", "p2"}, testRange(), DashboardAccess{Orders: true, Analytics: true, Customers: true})

	if !snap.OrdersReady || !snap.CustomersReady || !snap.AnalyticsReady {
		t.Fatal("三个端口都已注入，三组数据应全部可用")
	}
	if snap.KPI.RangeOrders != 7 {
		t.Errorf("区间订单应跨工程累加 = 7，实得 %d", snap.KPI.RangeOrders)
	}
	if snap.KPI.RangeSalesCents != 30050 {
		t.Errorf("区间销售额 = %d 分，期望 30050", snap.KPI.RangeSalesCents)
	}
	if snap.KPI.ShipPendingCount != 5 || snap.KPI.PendingCount != 1 {
		t.Errorf("待发货/待付款 = %d/%d，期望 5/1", snap.KPI.ShipPendingCount, snap.KPI.PendingCount)
	}
	if snap.KPI.PaidOrders != 7 || snap.KPI.TotalOrders != 30 {
		t.Errorf("已付款/历史总单 = %d/%d，期望 7/30", snap.KPI.PaidOrders, snap.KPI.TotalOrders)
	}
	if snap.KPI.AOVCents <= 0 {
		t.Errorf("有单时应算出客单价，实得 %d", snap.KPI.AOVCents)
	}
	if snap.KPI.RangeItems != 14 {
		t.Errorf("商品销售总量应跨工程累加 = 14，实得 %d", snap.KPI.RangeItems)
	}
	if snap.KPI.PageViews != 105 {
		t.Errorf("页面浏览总量应取 analytics 的 Total 并跨工程累加（45+60），实得 %d", snap.KPI.PageViews)
	}
	if snap.KPI.ArticleViews != 42 {
		t.Errorf("其中文章页应只算 article 路径（30+12），实得 %d", snap.KPI.ArticleViews)
	}

	if len(snap.Trend) != 3 {
		t.Fatalf("趋势点应合并成 3 天，实得 %d：%+v", len(snap.Trend), snap.Trend)
	}
	byDay := map[string]workbenchdto.OverviewTrendPoint{}
	for _, p := range snap.Trend {
		byDay[p.Day] = p
	}
	for i, want := range []string{"2026-09-29", "2026-10-04", "2026-10-05"} {
		if snap.Trend[i].Day != want {
			t.Errorf("第 %d 天应为 %s（按日期升序），实得 %s", i, want, snap.Trend[i].Day)
		}
	}
	if got := byDay["2026-09-29"]; got.Orders != 3 || got.Views != 40 {
		t.Errorf("09-29 应为 3 单 / 40 浏览，实得 %d / %d", got.Orders, got.Views)
	}

	if got := byDay["2026-10-04"]; got.Orders != 0 || got.Views != 5 {
		t.Errorf("10-04 应为 0 单 / 5 浏览（只有浏览没有订单的天不能被丢掉），实得 %d / %d", got.Orders, got.Views)
	}
	if got := byDay["2026-10-05"]; got.Orders != 4 || got.Views != 60 {
		t.Errorf("10-05 应为 4 单 / 60 浏览，实得 %d / %d", got.Orders, got.Views)
	}

	if len(snap.Top) != 2 || snap.Top[0].ProductName != "B" || snap.Top[0].Rank != 1 {
		t.Errorf("榜单应跨工程按销量合并并重排名次，实得 %+v", snap.Top)
	}

	if len(snap.TopPages) != 3 {
		t.Fatalf("页面排行应合并成 3 条，实得 %d：%+v", len(snap.TopPages), snap.TopPages)
	}
	wantPages := []struct {
		path  string
		views int64
		kind  string
	}{
		{"/blog/a", 30, "article"},
		{"/blog/b", 12, "article"},
		{"/about", 7, "page"},
	}
	for i, want := range wantPages {
		got := snap.TopPages[i]
		if got.Path != want.path || got.Views != want.views || got.Rank != i+1 {
			t.Errorf("第 %d 条应为 %s / %d 浏览，实得 %+v", i+1, want.path, want.views, got)
		}
		if got.Kind != want.kind {
			t.Errorf("%s 的类型应为 %s，实得 %q", want.path, want.kind, got.Kind)
		}
	}
}
func TestCollectOverviewKeepsOtherBlocksWhenOneFails(t *testing.T) {

	orders := &stubOrderPort{failWith: errors.New("db down: password=secret")}
	analytics := &stubAnalyticsPort{byProject: map[string]*analyticscontract.SummaryResp{
		"p1": {Paths: []analyticscontract.PathCount{{Path: "/blog/a", Views: 11}}},
	}}
	kinds := &stubPageKindPort{byProject: map[string]map[string]string{"p1": {"/blog/a": "article"}}}

	h := NewDashboard(nil, orders, analytics, kinds, nil)
	snap := h.collectOverview(context.Background(), []string{"p1"}, testRange(), DashboardAccess{Orders: true, Analytics: true, Customers: true})

	if snap.KPI.RangeOrders != 0 || len(snap.Trend) != 0 || len(snap.Top) != 0 {
		t.Errorf("订单块失败时应为空：%+v", snap.KPI)
	}
	if snap.KPI.ArticleViews != 11 {
		t.Errorf("订单块失败不该影响文章浏览，实得 %d", snap.KPI.ArticleViews)
	}
	if len(snap.FailedBlocks) != 2 || snap.FailedBlocks[0] != "order" {
		t.Errorf("失败块应记模块名并去重，实得 %+v", snap.FailedBlocks)
	}
}

func TestCollectOverviewWithoutPortsIsNotReady(t *testing.T) {
	h := &Dashboard{}
	snap := h.collectOverview(context.Background(), []string{"p1"}, testRange(), DashboardAccess{Orders: true, Analytics: true, Customers: true})
	if snap.OrdersReady || snap.CustomersReady || snap.AnalyticsReady {
		t.Fatal("未注入任何端口时 不能伪造统计")
	}
	if snap.Range.From == "" || snap.Range.To == "" {
		t.Error("窗口在任何情况下都应有效（模板要显示区间）")
	}
}

func TestBuildTopCapsAtLimit(t *testing.T) {
	n := overviewTopLimit + 3
	in := make([]workbenchdto.OverviewTopProduct, 0, n)
	for i := 0; i < n; i++ {
		in = append(in, workbenchdto.OverviewTopProduct{ProductName: string(rune('A' + i)), Quantity: int64(n - i)})
	}
	out := buildTop(in)
	if len(out) != overviewTopLimit {
		t.Fatalf("榜单应截到 %d 条，实得 %d", overviewTopLimit, len(out))
	}
	for i := range out {
		if out[i].Rank != i+1 {
			t.Errorf("第 %d 行的名次应为 %d，实得 %d", i, i+1, out[i].Rank)
		}
	}
}

func testRange() workbenchdto.OverviewRange {
	return newRange(rangeWeek, "2026-01-01", "2026-01-07", false)
}

func TestOverviewKPIIncludesNewCustomers(t *testing.T) {
	orders := &stubOrderPort{growth: map[string]*ordercontract.CustomerGrowthResp{
		"p1": {ProjectID: "p1", NewCustomers: 4},
		"p2": {ProjectID: "p2", NewCustomers: 3},
	}}
	h := NewDashboard(nil, orders, nil, nil, nil)
	rng := testRange()
	snap := h.collectOverview(context.Background(), []string{"p1", "p2"}, rng, DashboardAccess{Orders: true, Analytics: true, Customers: true})

	if snap.KPI.NewCustomers != 7 {
		t.Errorf("两个工程的新客应累加为 7，实得 %d", snap.KPI.NewCustomers)
	}
	if orders.growthReq == nil {
		t.Fatal("没有调用区间客户增长")
	}
	if orders.growthReq.From != rng.From || orders.growthReq.To != rng.To {
		t.Errorf("传下去的区间应与页面区间一致：got %s~%s, want %s~%s",
			orders.growthReq.From, orders.growthReq.To, rng.From, rng.To)
	}
}

type stubCurrencyPort struct {
	opts []sysconfigcontract.DictOption
	err  error
}

func (s *stubCurrencyPort) ListDictOptions(context.Context, string) ([]sysconfigcontract.DictOption, error) {
	return s.opts, s.err
}

func TestOverviewSalesLabelUsesDictSymbol(t *testing.T) {
	orders := &stubOrderPort{summary: map[string]*ordercontract.OrderRangeSummaryResp{
		"p1": {OrderCount: 1, NetSales: 12345, NetSalesLabel: "123.45"},
	}}
	h := NewDashboard(nil, orders, nil, nil, &stubCurrencyPort{opts: []sysconfigcontract.DictOption{
		{Code: "CNY", Label: "CNY ¥", Symbol: "¥"},
	}})
	snap := h.collectOverview(context.Background(), []string{"p1"}, testRange(), DashboardAccess{Orders: true, Analytics: true, Customers: true})
	if snap.CurrencySymbol != "¥" || snap.KPI.RangeSalesCents != 12345 {
		t.Fatalf("销售额应用字典里的符号且保留分值，实得 symbol=%q cents=%d", snap.CurrencySymbol, snap.KPI.RangeSalesCents)
	}
}

func TestOverviewSalesLabelSurvivesDictFailure(t *testing.T) {
	orders := &stubOrderPort{summary: map[string]*ordercontract.OrderRangeSummaryResp{
		"p1": {OrderCount: 1, NetSales: 12345, NetSalesLabel: "123.45"},
	}}
	h := NewDashboard(nil, orders, nil, nil, &stubCurrencyPort{err: errors.New("字典暂时读不到")})
	snap := h.collectOverview(context.Background(), []string{"p1"}, testRange(), DashboardAccess{Orders: true, Analytics: true, Customers: true})
	if snap.KPI.RangeSalesCents != 12345 {
		t.Errorf("字典失败不该丢失金额分值，实得 %d", snap.KPI.RangeSalesCents)
	}
}

func TestOverviewAggregatesCustomerTrendAcrossProjects(t *testing.T) {
	orders := &stubOrderPort{
		customerTrend: map[string]*ordercontract.CustomerGrowthTrendResp{
			"p1": {Points: []*ordercontract.CustomerGrowthTrendPoint{
				{Label: "01-01", OrderingCustomers: 2},
				{Label: "01-02", OrderingCustomers: 5},
			}},
			"p2": {Points: []*ordercontract.CustomerGrowthTrendPoint{
				{Label: "01-01", OrderingCustomers: 3},
				{Label: "01-02", OrderingCustomers: 1},
			}},
		},
	}
	h := NewDashboard(nil, orders, nil, nil, nil)
	snap := h.collectOverview(context.Background(), []string{"p1", "p2"}, testRange(), DashboardAccess{Orders: true, Analytics: true, Customers: true})
	if len(snap.CustomerTrend) != 2 || snap.CustomerTrend[0] != 5 || snap.CustomerTrend[1] != 6 {
		t.Fatalf("多工程客户趋势累加失败：got %v，期望 [5 6]", snap.CustomerTrend)
	}
}
