package seohttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func renderTrafficTemplate(t *testing.T, path, tpl string, isPage bool, data any) string {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	view.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
		for _, err := range c.Errors() {
			t.Fatalf("渲染产生错误: %v", err)
		}
	})
	routePath := path
	if idx := strings.IndexByte(routePath, '?'); idx >= 0 {
		routePath = routePath[:idx]
	}
	if isPage {
		if routePath == "/admin/traffic" {
			engine.GET("/admin/system/google", func(c *web.Ctx) {}).Name("admin.seo.systemGoogle")
		}
		engine.Group("").Page().GET(routePath, func(c *web.Ctx) (web.Result, error) {
			return c.View(tpl, data), nil
		})
	} else {
		engine.Group("").Fragment().GET(routePath, func(c *web.Ctx) (web.Result, error) {
			return c.Fragment(tpl, data), nil
		})
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s 状态码 = %d，期望 200：%s", path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestTrafficOverviewStandaloneSiteModeVsGoogleBoundMode(t *testing.T) {
	t.Run("未绑定 Google（类 WP 纯本站模式）：不显示同步按钮与空白对照区", func(t *testing.T) {
		view.SetAdminPort(view.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodGet && path == "/admin/system/google"
		}})
		t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
		body := renderTrafficTemplate(t, "/admin/traffic?days=28&view=paths&page=2", "admin/traffic/overview.html", true, &seodto.TrafficPageResp{
			Projects:             []seodto.ProjectOption{{ID: "p-1", Name: "主站"}},
			Selected:             "p-1",
			Days:                 28,
			GoogleBound:          false,
			GSCBound:             false,
			GA4Bound:             false,
			ViewMode:             "paths",
			Paths:                []seodto.SitePathRow{{Path: "/products/x", Views: 88, Visitors: 41}},
			PathTotal:            45,
			BreakdownUnavailable: true,
			Pagination:           pagination.NewPage(45, 2, 20),
		})
		if strings.Contains(body, `id="traffic-project"`) {
			t.Fatal("单网站模式下不应渲染工程切换下拉框")
		}
		if strings.Contains(body, `method="post" action="/admin/traffic/sync"`) {
			t.Fatal("未绑定 Google 时不应渲染无意义的同步数据按钮")
		}
		if strings.Contains(body, `/admin/traffic/pages-compare`) {
			t.Fatal("未绑定 Google 时不应重复渲染跨源页面对照卡片")
		}
		if strings.Contains(body, `id="trf-panel-queries-tab"`) {
			t.Fatal("未绑定 GSC 且无查询数据时不应渲染空的热门查询标签")
		}
		for _, want := range []string{
			`href="/admin/system/google"`,
			`/products/x`, `88`, `41`,
			`id="trf-panel-paths-tab"`, `aria-selected="true"`,
			`view=paths`, `保留期`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("纯本站模式响应缺少 %q", want)
			}
		}

		// 纯本站 KPI 与趋势表同样不渲染空白的 Google 卡片与列
		kpiBody := renderTrafficTemplate(t, "/admin/traffic/kpis", "admin/traffic/components/kpis.html", false, &seodto.TrafficKPIResp{
			Metrics: seodto.TrafficKPI{
				RangeStart:     "2026-11-03",
				RangeEnd:       "2026-11-30",
				HasSite:        true,
				SiteViews:      360,
				SiteVisitors:   210,
				SitePathTotal:  12,
				SiteViewsDelta: seodto.DeltaFact{Valid: true, Value: 10.0},
			},
			Health: seodto.TrafficHealthFact{
				Known:   true,
				Score:   100,
				Grade:   seoenums.HealthExcellent,
				Factors: []string{seoenums.FactorHealthy},
			},
		})
		if strings.Contains(kpiBody, "Google 搜索与统计") {
			t.Fatalf("未绑定 Google 时 KPI 区不应渲染空白 Google 分组：%s", kpiBody)
		}

		trendBody := renderTrafficTemplate(t, "/admin/traffic/trend", "admin/traffic/components/trend.html", false, &seodto.TrafficTrendResp{
			HasSite:  true,
			GSCBound: false,
			GA4Bound: false,
			Points:   []seodto.TrafficTrendPoint{{Day: "2026-11-30", HasSite: true, SiteViews: 32, SiteVisitors: 20}},
		})
		if strings.Contains(trendBody, "GSC") || strings.Contains(trendBody, "GA4") {
			t.Fatalf("未绑定 Google 时趋势表只应渲染本站 3 列，实际包含外部列：%s", trendBody)
		}
	})

	t.Run("绑定 Google（双源对比模式）与多工程切换", func(t *testing.T) {
		view.SetAdminPort(view.AdminPort{
			CanAccess: func(_ *web.Ctx, path, method string) bool {
				return method == http.MethodPost && path == "/admin/traffic/sync"
			},
			Resource: func(_ *web.Ctx, path, _ string) *view.Resource { return &view.Resource{URL: path, Title: "同步"} },
		})
		t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
		body := renderTrafficTemplate(t, "/admin/traffic", "admin/traffic/overview.html", true, &seodto.TrafficPageResp{
			Projects: []seodto.ProjectOption{
				{ID: "p-1", Name: "主站"},
				{ID: "p-2", Name: "二站"},
			},
			Selected:    "p-1",
			Days:        7,
			GoogleBound: true,
			GSCBound:    true,
			ViewMode:    "queries",
			KPI:         &seodto.TrafficKPIResp{Metrics: seodto.TrafficKPI{HasSite: true, SiteViews: 120}},
			Trend:       &seodto.TrafficTrendResp{HasSite: true},
			PagesCompare: &seodto.TrafficPageCompareResp{
				GSCBound: true,
			},
		})
		for _, want := range []string{
			`id="traffic-project"`,
			`method="post" action="/admin/traffic/sync"`,
			`页面流量对照`,
			`id="trf-panel-queries-tab"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("绑定 Google 后应展开双源入口 %q", want)
			}
		}
	})
}

func TestTrafficDualSourceFragmentsRender(t *testing.T) {
	kpiBody := renderTrafficTemplate(t, "/admin/traffic/kpis", "admin/traffic/components/kpis.html", false, &seodto.TrafficKPIResp{
		Metrics: seodto.TrafficKPI{
			RangeStart:        "2026-11-01",
			RangeEnd:          "2026-11-28",
			HasRecent:         true,
			RecentStart:       "2026-11-29",
			RecentEnd:         "2026-11-30",
			RecentViews:       24,
			RecentUV:          15,
			HasSite:           true,
			SiteViews:         1200,
			SiteViewsDelta:    seodto.DeltaFact{Valid: true, Value: 15.4},
			SiteVisitors:      650,
			SiteVisitorsDelta: seodto.DeltaFact{Valid: true, Value: 9.2},
			SitePathTotal:     18,
			GSCBound:          true,
			HasGSC:            true,
			GSCClicks:         320,
			GSCClicksDelta:    seodto.DeltaFact{Valid: true, Value: 12.0},
			GSCImpressions:    8400,
			GSCCTR:            0.038,
			GSCPosition:       5.4,
			GSCPositionDelta:  seodto.DeltaFact{Valid: true, Value: 1.2},
			GA4Bound:          true,
			HasGA4:            true,
			GA4Sessions:       490,
			GA4Users:          380,
			GA4Views:          900,
			GA4Engaged:        360,
			GA4KeyEvents:      27,
		},
		Health: seodto.TrafficHealthFact{
			Known:   true,
			Score:   95,
			Grade:   seoenums.HealthExcellent,
			Factors: []string{seoenums.FactorHealthy},
		},
		Compare: seodto.TrafficCompareFact{
			HasSiteVsGA4:      true,
			ViewsDiff:         300,
			SiteToGA4Ratio:    1.33,
			HasSearchShare:    true,
			ClickVisitorShare: 49.2,
		},
		GoogleConnected: true,
		Spark: seodto.TrafficKPISparks{
			SiteViews:      []int64{300, 420, 480},
			SiteVisitors:   []int64{180, 220, 250},
			GSCClicks:      []float64{80, 110, 130},
			GSCImpressions: []float64{2400, 2800, 3200},
			GA4Sessions:    []float64{140, 170, 180},
			GA4Users:       []float64{110, 130, 140},
		},
	})
	for _, want := range []string{
		"本站检测访问", "1200", "+15.4%", "24",
		"Google 搜索与统计", "320", "+12.0%", "27",
		"健康分 95", "1.33x", "49.2%",
		"stat-icon", "data-wb-sparkline",
		`data-points="300,420,480"`, `data-points="80,110,130"`, `data-points="140,170,180"`,
	} {
		if !strings.Contains(kpiBody, want) {
			t.Errorf("KPI 片段缺少 %q：%s", want, kpiBody)
		}
	}

	trendBody := renderTrafficTemplate(t, "/admin/traffic/trend", "admin/traffic/components/trend.html", false, &seodto.TrafficTrendResp{
		HasSite:  true,
		GSCBound: true,
		GA4Bound: true,
		Points: []seodto.TrafficTrendPoint{
			{Day: "2026-11-28", HasSite: true, SiteViews: 50, SiteVisitors: 30, GSCReady: true, GSCClicks: 12, GSCImpressions: 300, GA4Ready: true, GA4Sessions: 20, GA4Users: 18},
			{Day: "2026-11-30", HasSite: true, SiteViews: 19, SiteVisitors: 11, GSCReady: false, GA4Ready: false},
		},
	})
	if !strings.Contains(trendBody, "2026-11-30") || !strings.Contains(trendBody, ">—</td>") {
		t.Fatalf("滞后期未出数的外部源列应显示 — 而非 0：%s", trendBody)
	}

	cmpBody := renderTrafficTemplate(t, "/admin/traffic/pages-compare", "admin/traffic/components/pages_compare.html", false, &seodto.TrafficPageCompareResp{
		GSCBound: true,
		GA4Bound: true,
		Rows: []seodto.TrafficPageCompareRow{
			{
				Path: "/products/kit", HasSite: true, SiteViews: 210, SiteVisitors: 140,
				HasGSC: true, GSCClicks: 64, GSCImpressions: 1200, GSCCTR: 0.053, GSCPosition: 3.8,
				HasGA4: true, GA4Sessions: 95, GA4KeyEvents: 9,
			},
		},
	})
	for _, want := range []string{"/products/kit", "210", "64", "95", "9"} {
		if !strings.Contains(cmpBody, want) {
			t.Errorf("页面对照表缺少 %q：%s", want, cmpBody)
		}
	}
}

func TestGoogleSettingsPageRendersInlinePropertySelectors(t *testing.T) {
	view.SetAdminPort(view.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return path == "/admin/system/traffic-bindings/save" && method == http.MethodPost
		},
	})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	body := renderTrafficTemplate(t, "/admin/system/google", "admin/system/google.html", true, &seodto.GoogleSettingsPageResp{
		ClientID:   "cid-1",
		HasSecret:  true,
		Configured: true,
		Connected:  true,
		Projects:   []seodto.ProjectOption{{ID: "p-1", Name: "主站"}},
		Selected:   "p-1",
		Bindings: seodto.TrafficBindingsFacts{
			ProjectID:       "p-1",
			GSCProperty:     "sc-domain:example.com",
			GA4Property:     "987654",
			GoogleConnected: true,
			GSCOptions:      []seodto.PropertyOption{{ID: "sc-domain:example.com", Label: "sc-domain:example.com"}},
			GA4Options:      []seodto.PropertyOption{{ID: "987654", Label: "Main Web（987654）"}},
		},
	})
	for _, want := range []string{
		`id="seo-traffic-bindings-p-1"`,
		`method="post" action="/admin/system/traffic-bindings/save"`,
		`<select class="form-select" id="seo-gsc-property-p-1"`,
		`sc-domain:example.com`,
		`Main Web（987654）`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Google 授权页未内嵌属性下拉选择 %q：%s", want, body)
		}
	}

	// 只读态：同步页直接透传 .Bindings 同样不输出保存表单与编辑控件，仍显示已保存值。
	view.SetAdminPort(view.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool { return false },
	})
	roBody := renderTrafficTemplate(t, "/admin/system/google", "admin/system/google.html", true, &seodto.GoogleSettingsPageResp{
		ClientID: "cid-1", HasSecret: true, Configured: true, Connected: true,
		Projects: []seodto.ProjectOption{{ID: "p-1", Name: "主站"}}, Selected: "p-1",
		Bindings: seodto.TrafficBindingsFacts{ProjectID: "p-1", GSCProperty: "sc-domain:example.com", GA4Property: "987654"},
	})
	for _, deny := range []string{`method="post" action="/admin/system/traffic-bindings/save"`, `<select class="form-select" id="seo-gsc-property-p-1"`} {
		if strings.Contains(roBody, deny) {
			t.Errorf("只读 Google 设置页不应输出编辑控件 %q", deny)
		}
	}
	if !strings.Contains(roBody, "sc-domain:example.com") || !strings.Contains(roBody, "987654") {
		t.Errorf("只读 Google 设置页应保留已保存绑定值")
	}
}
