package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/i18n"
)

type tmplOverviewKPI struct {
	RangeOrders      int64
	RangeSalesLabel  string
	RangeItems       int64
	PageViews        int64
	ArticleViews     int64
	NewCustomers     int64
	ShipPendingCount int64
	PendingCount     int64
}

type tmplTrendBar struct{ Y, Height float64 }

type tmplTrendPoint struct {
	Day            string
	DayLabel       string
	Orders         int64
	SalesLabel     string
	Views          int64
	SalesHeightPct int
	ViewsHeightPct int
	SalesBar       tmplTrendBar
	ViewsBar       tmplTrendBar
	X              int
	BarWidth       int
	ShowLabel      bool

	LabelX      int
	LabelAnchor string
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
	Range              tmplRange
	Presets            []tmplRangePreset
	GranularityPresets []tmplGranularityPreset
	KPI                tmplOverviewKPI
	Trend              []tmplTrendPoint
	Top                []tmplTopProduct
	TopPages           []tmplTopPage
}

func TestDashboardRendersOverviewBlocks(t *testing.T) {

	// 粒度标题的文案归词库（578_dashboard_trend_granularity_i18n.sql 已 seed），
	// 模板不再带中文兜底 —— 这里按生产 seed 注入，别为了迁就测试把兜底写回模板。
	i18n.InjectForTest(map[string]map[string]string{
		"admin.dashboard.trend.title.day":   {"zh-CN": "趋势（按天）"},
		"admin.dashboard.trend.title.hour":  {"zh-CN": "趋势（按小时）"},
		"admin.dashboard.trend.title.week":  {"zh-CN": "趋势（按周）"},
		"admin.dashboard.trend.title.month": {"zh-CN": "趋势（按月）"},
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
		PortsReady: true,
		Range: tmplRange{
			Key: "week", From: "2026-09-29", To: "2026-10-05", Days: 7,
			Granularity:         "day",
			GranularityTitleKey: "admin.dashboard.trend.title.day",
			GranularityTitle:    "趋势（按天）",
		},
		Presets: []tmplRangePreset{
			{Key: "week", LabelKey: "admin.dashboard.range.week", Label: "本周", URL: "/admin?range=week", Active: true},
			{Key: "month", LabelKey: "admin.dashboard.range.month", Label: "本月", URL: "/admin?range=month"},
		},
		GranularityPresets: []tmplGranularityPreset{
			{Key: "hour", LabelKey: "admin.dashboard.trend.granularity.hour", Label: "小时", URL: "/admin?range=week&granularity=hour"},
			{Key: "day", LabelKey: "admin.dashboard.trend.granularity.day", Label: "天", URL: "/admin?range=week&granularity=day", Active: true},
			{Key: "week", LabelKey: "admin.dashboard.trend.granularity.week", Label: "周", URL: "/admin?range=week&granularity=week"},
			{Key: "month", LabelKey: "admin.dashboard.trend.granularity.month", Label: "月", URL: "/admin?range=week&granularity=month"},
		},
		KPI: tmplOverviewKPI{
			RangeOrders: 12, RangeSalesLabel: "¥1,234.50",
			RangeItems: 23, PageViews: 456,
			ArticleViews: 88, NewCustomers: 7, ShipPendingCount: 3, PendingCount: 2,
		},
		Trend: []tmplTrendPoint{

			{Day: "2026-09-29", DayLabel: "09-29", Orders: 1, SalesLabel: "CNY 0.00", Views: 40, SalesHeightPct: 4, ViewsHeightPct: 66, SalesBar: tmplTrendBar{Y: 129.6, Height: 5.4}, ViewsBar: tmplTrendBar{Y: 45.9, Height: 89.1}, X: 1, BarWidth: 68, ShowLabel: true},
			{Day: "2026-10-05", DayLabel: "10-05", Orders: 12, SalesLabel: "¥1,234.50", Views: 60, SalesHeightPct: 100, ViewsHeightPct: 100, SalesBar: tmplTrendBar{Height: 135}, ViewsBar: tmplTrendBar{Height: 135}, X: 71, BarWidth: 68, ShowLabel: true},
		},
		Top: []tmplTopProduct{
			{Rank: 1, ProductName: "TEO 香水 50ml", SKU: "TEO-50-01", Quantity: 5, AmountLabel: "CNY 400.00"},
		},
		TopPages: []tmplTopPage{
			{Rank: 1, Path: "/blog/teo-50", Kind: "article", Views: 40, KindKey: "admin.dashboard.pageKind.article"},
			{Rank: 2, Path: "/about", Views: 7},
		},
	}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatalf("渲染失败：%v", err)
	}

	for _, want := range []string{

		"订单数", "销售额", "¥1,234.50",
		"页面浏览", "456", "待发货",

		"销售数据", "stat-grid-three", "stat-inline-row",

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

		"stat-card-link", `href="/admin/orders"`,

		"新客户", "7", `href="/admin/customers/overview?range=week"`,

		`data-tabs`, `role="tablist"`, "dash-tab-sales", "dash-tab-views",
		`id="dash-panel-sales"`, `id="dash-panel-views"`,
		"销售额与订单", "页面浏览", "排行维度", "热销商品", "热门页面",

		"<svg", "trend-bar", "height=\"135\"",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("渲染结果应含 %q", want)
		}
	}

	if strings.Contains(out, "（区间已按上限截取）") {
		t.Error("未发生收敛时不该显示截取提示")
	}

	for _, gone := range []string{"商品销售总量", "站点工程", "页面总数", "最近更新的页面"} {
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

	if !strings.Contains(out, `height="89.1"`) {
		t.Error("浏览量图应出现 ViewsHeightPct 折算出的柱高（66% -> 89.1px），说明它没借用销售额的归一化")
	}
	if !strings.Contains(out, `height="5.4"`) {
		t.Error("销售额图应出现 SalesHeightPct 折算出的柱高（4% -> 5.4px）")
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
