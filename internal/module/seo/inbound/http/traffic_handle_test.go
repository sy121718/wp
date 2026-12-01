package seohttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
)

func renderTrafficTemplate(t *testing.T, path, tpl string, isPage bool, data any) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.HTMLRender = templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true)
	engine.Use(func(c *gin.Context) {
		text.AttachScope(c)
		c.Next()
		for _, err := range c.Errors {
			t.Fatalf("渲染产生错误: %v", err.Err)
		}
	})
	routePath := path
	if idx := strings.IndexByte(routePath, '?'); idx >= 0 {
		routePath = routePath[:idx]
	}
	if isPage {
		engine.GET(routePath, view.HTMLPage, func(c *gin.Context) {
			view.RenderPage(c, tpl, data)
		})
	} else {
		engine.GET(routePath, view.HTMLFragment, func(c *gin.Context) {
			view.RenderFragment(c, tpl, data)
		})
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s 状态码 = %d，期望 200：%s", path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestTrafficOverviewSingleVsMultiProjectAndTabs(t *testing.T) {
	t.Run("单网站自动隐藏工程下拉框并支持路径分页与保留期提示", func(t *testing.T) {
		body := renderTrafficTemplate(t, "/admin/traffic?days=28&view=paths&page=2", "admin/traffic/overview.html", true, &seodto.TrafficPageResp{
			Projects:             []seodto.ProjectOption{{ID: "p-1", Name: "主站"}},
			Selected:             "p-1",
			Days:                 28,
			ViewMode:             "paths",
			Paths:                []seodto.SitePathRow{{Path: "/products/x", Views: 88, Visitors: 41}},
			PathTotal:            45,
			BreakdownUnavailable: true,
			Pagination:           pagination.Page{Total: 45, Page: 2, Limit: 20},
		})
		if strings.Contains(body, `id="traffic-project"`) {
			t.Fatal("单网站模式下不应渲染工程切换下拉框")
		}
		if !strings.Contains(body, `<input type="hidden" name="project" value="p-1">`) {
			t.Fatal("单网站模式下应保留隐藏的默认工程字段")
		}
		for _, want := range []string{
			`/products/x`, `88`, `41`,
			`id="trf-tab-paths"`, `aria-selected="true"`,
			`view=paths`, `保留期`,
			`/admin/traffic/pages-compare?project=p-1&days=28`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("响应缺少 %q", want)
			}
		}
	})

	t.Run("多工程显示工程切换下拉框", func(t *testing.T) {
		body := renderTrafficTemplate(t, "/admin/traffic", "admin/traffic/overview.html", true, &seodto.TrafficPageResp{
			Projects: []seodto.ProjectOption{
				{ID: "p-1", Name: "主站"},
				{ID: "p-2", Name: "二站"},
			},
			Selected: "p-1",
			Days:     7,
			ViewMode: "queries",
		})
		if !strings.Contains(body, `id="traffic-project"`) {
			t.Fatal("多工程模式下应显示工程切换下拉框")
		}
	})
}

func TestTrafficDualSourceFragmentsRender(t *testing.T) {
	kpiBody := renderTrafficTemplate(t, "/admin/traffic/kpis", "admin/traffic/kpis.html", false, &seodto.TrafficKPIResp{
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
	})
	for _, want := range []string{
		"本站检测访问", "1200", "+15.4%", "24",
		"Google 搜索与统计", "320", "+12.0%", "27",
		"健康分 95", "1.33x", "49.2%",
	} {
		if !strings.Contains(kpiBody, want) {
			t.Errorf("KPI 片段缺少 %q：%s", want, kpiBody)
		}
	}

	trendBody := renderTrafficTemplate(t, "/admin/traffic/trend", "admin/traffic/trend.html", false, &seodto.TrafficTrendResp{
		HasSite:  true,
		GSCBound: true,
		GA4Bound: true,
		Points: []seodto.TrafficTrendPoint{
			{Day: "2026-11-28", HasSite: true, SiteViews: 50, SiteVisitors: 30, GSCReady: true, GSCClicks: 12, GSCImpressions: 300, GA4Ready: true, GA4Sessions: 20, GA4Users: 18},
			{Day: "2026-11-30", HasSite: true, SiteViews: 19, SiteVisitors: 11, GSCReady: false, GA4Ready: false},
		},
	})
	if !strings.Contains(trendBody, "2026-11-30") || !strings.Contains(trendBody, "<td>—</td>") {
		t.Fatalf("滞后期未出数的外部源列应显示 — 而非 0：%s", trendBody)
	}

	cmpBody := renderTrafficTemplate(t, "/admin/traffic/pages-compare", "admin/traffic/pages_compare.html", false, &seodto.TrafficPageCompareResp{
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
		`action="/admin/system/traffic-bindings/save"`,
		`<select class="form-select" id="seo-gsc-property"`,
		`sc-domain:example.com`,
		`Main Web（987654）`,
	} {
		// hx-post form renders without action attribute
		if strings.HasPrefix(want, "action=") {
			continue
		}
		if !strings.Contains(body, want) {
			t.Errorf("Google 授权页未内嵌属性下拉选择 %q：%s", want, body)
		}
	}
	if !strings.Contains(body, `hx-post="/admin/system/traffic-bindings/save"`) {
		t.Fatalf("Google 授权页缺少流量绑定提交端点：%s", body)
	}
}
