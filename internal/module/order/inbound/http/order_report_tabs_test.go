package orderhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// orderEmptyProjects 是没有工程的站点列表：用于「未选工程」分支（该分支不碰服务）。
type orderEmptyProjects struct {
	projectcontract.ProjectService
}

func (orderEmptyProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return nil, nil
}

// 概览与已完结页都把多块表切进了 tabs_shell：断言面板 id、按钮、以及
// 空态文案不再串用（预估 / 滞销 各有各的句子）。
func TestOrderReportPagesUseTabsShell(t *testing.T) {
	cases := []struct {
		file   string
		active string
		panels []string
		keys   []string
	}{
		{
			file:   "../../../../templates/admin/order/order_overview.html",
			active: "oe-period",
			panels: []string{"oe-wf", "oe-period", "oe-risk", "oe-slow"},
			keys:   []string{"oeTabWf", "oeTabPeriod", "oeTabRisk", "oeTabSlow"},
		},
		{
			file:   "../../../../templates/admin/order/order_completed.html",
			active: "ow-period",
			panels: []string{"ow-period", "ow-products", "ow-orders"},
			keys:   []string{"owTabPeriod", "owTabProducts", "owTabOrders"},
		},
	}
	for _, tc := range cases {
		raw, err := os.ReadFile(tc.file)
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		body := string(raw)
		if !strings.Contains(body, `<div x-tabs active="`+tc.active+`"`) || !strings.Contains(body, `<div x-tab-list>`) {
			t.Fatalf("%s 未接入 tabs_shell", tc.file)
		}
		for _, panel := range tc.panels {
			if !strings.Contains(body, `<div x-tab-panel panel="`+panel+`"`) || !strings.Contains(body, `<button x-tab type="button" panel="`+panel+`"`) {
				t.Fatalf("%s 缺面板 %q", tc.file, panel)
			}
		}
		for _, key := range tc.keys {
			if !strings.Contains(body, `t="`+key+`"`) {
				t.Fatalf("%s 缺词条 %q", tc.file, key)
			}
		}
	}
}

// 预估利润与滞销榜已拆为按需懒加载组件，且不能借用「已结算订单」的空态句。
func TestOrderOverviewEmptyStatesAreSpecific(t *testing.T) {
	overviewRaw, err := os.ReadFile("../../../../templates/admin/order/order_overview.html")
	if err != nil {
		t.Fatalf("read overview: %v", err)
	}
	overview := string(overviewRaw)
	for _, want := range []string{
		"/admin/orders/overview/waterfall",
		"/admin/orders/overview/risk",
		"/admin/orders/overview/slow",
		`trigger="tab"`,
	} {
		if !strings.Contains(overview, want) {
			t.Fatalf("order_overview.html 缺少按需懒加载声明 %q", want)
		}
	}
	for _, tc := range []struct {
		file string
		want string
	}{
		{"../../../../templates/admin/order/components/order_overview_risk.html", `t="oeEstEmpty"`},
		{"../../../../templates/admin/order/components/order_overview_slow.html", `t="oeSlowEmpty"`},
	} {
		raw, rerr := os.ReadFile(tc.file)
		if rerr != nil {
			t.Fatalf("read %s: %v", tc.file, rerr)
		}
		body := string(raw)
		if !strings.Contains(body, tc.want) {
			t.Fatalf("%s 缺少专属空态词条 %q", tc.file, tc.want)
		}
		if strings.Contains(body, `"oeOvEmpty"`) {
			t.Fatalf("%s 仍在借用「已结算订单」的空态文案", tc.file)
		}
	}
}

// 未选工程时的承运商入口必须是真实路由，不能指向不存在的 /admin/carriers。
func TestOrderSettingsCarrierHrefExists(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == http.MethodGet && (path == "/admin/order-carriers")
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	rec := httptest.NewRecorder()
	renderer := &orderPaginationRender{delegate: templates.NewJetHTMLRender("../../../../templates", true)}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(renderer)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/admin/orders/settings", NewHandle(nil, OrderPagePorts{Projects: orderEmptyProjects{}}).OrderSettingsPage).Page("admin/order/order_settings.html")
	if err := r.Group("/admin/orders/settings").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, `"/admin/carriers`) {
		t.Fatal("承运商入口仍指向不存在的 /admin/carriers")
	}
	if !strings.Contains(body, "/admin/order-carriers") {
		t.Fatalf("未渲染真实承运商入口，body = %s", body)
	}
}
