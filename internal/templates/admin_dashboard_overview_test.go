package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/i18n"
)

type tmplOverviewChange struct {
	HasPrev bool
	Pct     float64
}

type tmplOverviewKPI struct {
	RangeOrders         int64
	RangeSalesLabel     string
	AOVLabel            string
	SalesChg            tmplOverviewChange
	OrdersChg           tmplOverviewChange
	RangeItems          int64
	PageViews           int64
	UniqueVisitors      int64
	ArticleViews        int64
	ConversionRateLabel string
	ViewsChg            tmplOverviewChange
	OrderingCustomers   int64
	NewCustomers        int64
	ReturningCustomers  int64
	RepurchaseRateLabel string
	CustomersChg        tmplOverviewChange
	ShipPendingCount    int64
	PendingCount        int64
	PaidOrders          int64
	TotalOrders         int64
}

type tmplTrendPoint struct {
	Day          string
	DayLabel     string
	Orders       int64
	NetSales     int64
	SalesLabel   string
	Views        int64
	PrevOrders   int64
	PrevNetSales int64
	PrevViews    int64
}

type tmplTopProduct struct {
	Rank        int
	ProductName string
	SKU         string
	Quantity    int64
	AmountLabel string
}

type tmplRange struct {
	Key  string
	From string
	To   string
	Days int

	Granularity         string
	GranularityTitleKey string
	GranularityTitle    string
	Clamped             bool
}

type tmplGranularityPreset struct {
	Key      string
	LabelKey string
	Label    string
	URL      string
	Active   bool
}

type tmplRangePreset struct {
	Key      string
	LabelKey string
	Label    string
	URL      string
	Active   bool
}

type tmplTopPage struct {
	Rank    int
	Path    string
	Kind    string
	Views   int64
	KindKey string
}

type tmplOverview struct {
	PortsReady         bool
	CurrencySymbol     string
	Range              tmplRange
	Presets            []tmplRangePreset
	GranularityPresets []tmplGranularityPreset
	KPI                tmplOverviewKPI
	Trend              []tmplTrendPoint
	CustomerTrend      []int64
	Top                []tmplTopProduct
	TopPages           []tmplTopPage
}

func TestDashboardRendersOverviewBlocks(t *testing.T) {

	// 粒度标题的文案归词库（578_dashboard_trend_granularity_i18n.sql 已 seed），
	// 模板不再带中文兜底 —— 这里按生产 seed 注入，别为了迁就测试把兜底写回模板。
	i18n.InjectForTest(map[string]map[string]string{
		"dashTrendTtlDay": {"zh-CN": "趋势（按天）"},
		"dashTrendTtlHr":  {"zh-CN": "趋势（按小时）"},
		"dashTitleWeek":   {"zh-CN": "趋势（按周）"},
		"dashTitleMonth":  {"zh-CN": "趋势（按月）"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	data := adminShellData()
	data["ProjectCount"] = 1
	data["PageTotal"] = 42
	data["PagePublished"] = 40
	data["PageDraft"] = 2
	data["PageStale"] = 1
	data["RecentPages"] = []map[string]any{}
	data["Overview"] = tmplOverview{
		PortsReady:     true,
		CurrencySymbol: "¥",
		Range: tmplRange{
			Key: "week", From: "2026-09-29", To: "2026-10-05", Days: 7,
			Granularity:         "day",
			GranularityTitleKey: "dashTrendTtlDay",
			GranularityTitle:    "趋势（按天）",
		},
		Presets: []tmplRangePreset{
			{Key: "week", LabelKey: "dashRangeWeek", Label: "本周", URL: "/admin?range=week", Active: true},
			{Key: "month", LabelKey: "dashRangeMonth", Label: "本月", URL: "/admin?range=month"},
		},
		GranularityPresets: []tmplGranularityPreset{
			{Key: "hour", LabelKey: "dashTrendGranHr", Label: "小时", URL: "/admin?range=week&granularity=hour"},
			{Key: "day", LabelKey: "dashGranDay", Label: "天", URL: "/admin?range=week&granularity=day", Active: true},
			{Key: "week", LabelKey: "dashGranWeek", Label: "周", URL: "/admin?range=week&granularity=week"},
			{Key: "month", LabelKey: "dashGranMonth", Label: "月", URL: "/admin?range=week&granularity=month"},
		},
		KPI: tmplOverviewKPI{
			RangeOrders: 12, RangeSalesLabel: "¥1,234.50", AOVLabel: "¥102.88",
			SalesChg: tmplOverviewChange{HasPrev: true, Pct: 12.5},
			RangeItems: 23, PageViews: 456, UniqueVisitors: 120,
			ArticleViews: 88, ConversionRateLabel: "10.0%",
			ViewsChg:            tmplOverviewChange{HasPrev: true, Pct: -5.2},
			OrderingCustomers:   10,
			NewCustomers:        7,
			ReturningCustomers:  3,
			RepurchaseRateLabel: "30.0%",
			CustomersChg:        tmplOverviewChange{HasPrev: true, Pct: 25.0},
			ShipPendingCount:    3,
			PendingCount:        2,
			PaidOrders:          12,
			TotalOrders:         99,
		},
		Trend: []tmplTrendPoint{
			{Day: "2026-09-29", DayLabel: "09-29", Orders: 1, NetSales: 10000, SalesLabel: "¥100.00", Views: 40, PrevOrders: 2, PrevNetSales: 8000, PrevViews: 30},
			{Day: "2026-10-05", DayLabel: "10-05", Orders: 12, NetSales: 123450, SalesLabel: "¥1,234.50", Views: 60, PrevOrders: 8, PrevNetSales: 90000, PrevViews: 50},
		},
		CustomerTrend: []int64{4, 9},
		Top: []tmplTopProduct{
			{Rank: 1, ProductName: "TEO 香水 50ml", SKU: "TEO-50-01", Quantity: 5, AmountLabel: "CNY 400.00"},
		},
		TopPages: []tmplTopPage{
			{Rank: 1, Path: "/blog/teo-50", Kind: "article", Views: 40, KindKey: "dashKindArticle"},
			{Rank: 2, Path: "/about", Views: 7},
		},
	}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatalf("渲染失败：%v", err)
	}

	for _, want := range []string{

		"订单数", "销售额", "¥1,234.50", "¥102.88", "售出件数",
		"履约待办", "待发货", "待付款", "已付款", "历史总单", "99",
		"下单客户", "新客户", "7", "回头客", "30.0%",
		"流量与内容", "页面浏览", "456", "独立访客", "120", "文章浏览", "88", "10.0%",
		"stat-delta", "12.5%", "5.2%", "25.0%", "查看全部 →",
		"stat-inline-row",
		"stat-icon", "data-wb-sparkline",
		`data-points="10000,123450"`, `data-points="1,12"`, `data-points="4,9"`, `data-points="40,60"`,

		"dash-ai", "data-ai-fab-dock", "data-ai-fab-input", "问 AI（经营数据）",
		"趋势（按天）", "排行榜（当前区间）", "热销商品", "热门页面", "TEO 香水 50ml", "TEO-50-01", "09-29",

		"gran-bar", "小时", ">天<", ">周<", ">月<",
		`class="gran-btn is-active"`,

		`range=week&amp;granularity=day`,

		"granularity=hour", "granularity=week", "granularity=month",

		"date-filter", "data-wb-daterange", "name=\"range\"",

		`class="form-input date-filter-date"`,

		`name="from"`, `value="2026-09-29"`, `name="to"`, `value="2026-10-05"`,
		`action="/admin"`,

		`/admin/orders?from=2026-09-29`, `/admin/orders?status=paid`,
		`/admin/customers/overview?range=week`, `/admin/traffic`,

		`data-tabs`, `role="tablist"`, "dash-tab-sales", "dash-tab-views",
		`id="dash-panel-sales"`, `id="dash-panel-views"`,
		"销售额与订单", "页面浏览", "排行维度", "热销商品", "热门页面",

		`data-compare-chart`, `data-compare-prev="1"`, `data-currency="¥"`,
		`data-compare-chart-items`, `data-sales="123450"`, `data-prev-sales="90000"`, `data-units="40"`,
		"虚线为上一等长周期同位置的值。",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("渲染结果应含 %q", want)
		}
	}

	if strings.Contains(out, "compare-chart-swatch--dash") {
		t.Error("当前周期折线图图例不应再带虚线类 compare-chart-swatch--dash")
	}

	if strings.Contains(out, "（区间已按上限截取）") {
		t.Error("未发生收敛时不该显示截取提示")
	}

	for _, gone := range []string{"站点工程", "页面总数", "最近更新的页面"} {
		if strings.Contains(out, gone) {
			t.Errorf("已下线的区块 %q 又出现在概览页上", gone)
		}
	}

	if !strings.Contains(out, `id="dash-panel-views" role="tabpanel" aria-labelledby="dash-tab-views" hidden`) {
		t.Error("浏览量面板初始应带 hidden（选中态由 data-tabs 的那套 aria 属性表达）")
	}
	if strings.Contains(out, `id="dash-panel-sales" role="tabpanel" aria-labelledby="dash-tab-sales" hidden`) {
		t.Error("销售额面板是默认选中的那个，不该带 hidden")
	}

	if !strings.Contains(out, `id="dash-panel-toppage" role="tabpanel" aria-labelledby="dash-tab-toppage" hidden`) {
		t.Error("页面榜面板初始应带 hidden")
	}
	if strings.Contains(out, `id="dash-panel-topprod" role="tabpanel" aria-labelledby="dash-tab-topprod" hidden`) {
		t.Error("热销商品面板是默认选中的那个，不该带 hidden")
	}

	if !strings.Contains(out, "/blog/teo-50") || !strings.Contains(out, "/about") {
		t.Error("页面排行应渲染路径")
	}
	if !strings.Contains(out, `class="badge badge-mute"`) {
		t.Error("KindKey 非空的行应渲染类型标签（空 Key 的行不渲染，见下一条）")
	}
	if strings.Contains(out, `class="badge badge-mute">`+"/about") {
		t.Error("KindKey 为空的行不该渲染类型标签")
	}
	if strings.Contains(out, "暂不可用") {
		t.Error("端口已就绪时不该显示「暂不可用」提示")
	}
}

func TestDashboardOverviewDegradesWhenPortsMissing(t *testing.T) {
	data := adminShellData()
	data["ProjectCount"] = 1
	data["PageTotal"] = 0
	data["PagePublished"] = 0
	data["PageDraft"] = 0
	data["PageStale"] = 0
	data["RecentPages"] = []map[string]any{}
	data["Overview"] = tmplOverview{PortsReady: false}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	if !strings.Contains(out, "暂不可用") {
		t.Error("端口未接线时应显示「暂不可用」提示")
	}

	for _, bad := range []string{"今日订单", "今日销售额", "文章浏览", "待发货"} {
		if strings.Contains(out, bad) {
			t.Errorf("端口未接线时不该渲染 KPI 卡 %q（一片 0 会被当成真实统计）", bad)
		}
	}
}

func TestAdminDashboardFormActionMatchesRoute(t *testing.T) {
	src, err := os.ReadFile(filepath.FromSlash("admin/dashboard.html"))
	if err != nil {
		t.Fatalf("读取模板失败：%v", err)
	}
	src0 := src
	if !strings.Contains(string(src0), `"formAction", "/admin"`) {
		t.Error(`筛选条的 formAction 应为 "/admin"（仪表盘的真实路由）`)
	}

	if strings.Contains(string(src0), `"/admin/dashboard`) {
		t.Error(`模板里不该把 /admin/dashboard 写进属性值：那条路由不存在（点下去 404，页面不报错）`)
	}
}
