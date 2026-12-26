package workbenchhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	ordercontract "go_wp/internal/module/order/contract"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type dashboardProjects struct{}

func (dashboardProjects) ListProjectIDs(context.Context) ([]string, error) {
	return []string{"a", "b"}, nil
}

type dashboardViews struct {
	requests []analyticscontract.SummaryReq
	broken   string
}

func (v *dashboardViews) Summary(_ context.Context, q *analyticscontract.SummaryReq) (*analyticscontract.SummaryResp, error) {
	v.requests = append(v.requests, *q)
	if v.broken == q.From {
		return nil, errors.New("private-db-error")
	}
	n := int64(0)
	if q.ProjectID == "b" {
		n = 333
	}
	if q.From == "2025-03-01" {
		n = 10
	}
	return &analyticscontract.SummaryResp{Total: n, Daily: []analyticscontract.DailyCount{{Day: q.From + "T18:00", Views: n}}}, nil
}
func (*dashboardViews) KindsOfPaths(context.Context, string, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

type brokenGrowth struct {
	ordercontract.OverviewReader
}

func (brokenGrowth) CustomerGrowthByRange(context.Context, *ordercontract.CustomerGrowthReq) (*ordercontract.CustomerGrowthResp, error) {
	return &ordercontract.CustomerGrowthResp{OrderingCustomers: 789}, nil
}
func (brokenGrowth) CustomerGrowthTrendByRange(context.Context, *ordercontract.CustomerGrowthTrendReq) (*ordercontract.CustomerGrowthTrendResp, error) {
	return nil, errors.New("private-db-error")
}

func TestDashboardScopeAndFailure(t *testing.T) {
	v := &dashboardViews{}
	h := &Handle{dashboard: workbenchservice.NewDashboard(dashboardProjects{}, nil, v, v, nil)}
	allowOrders, allowCustomers := false, false
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == "GET" && (path == "/api/analytics/summary" || allowCustomers && path == "/api/customer/list" || allowOrders && path == "/admin/orders/overview")
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	pageview.InstallOnRouter(e)
	e.Scene(workbenchErrScene).Page().GET("/admin", web.NoStore, h.Dashboard)
	if err := e.Group("/admin").BindViews(); err != nil {
		t.Fatal(err)
	}
	get := func(project string, status int) string {
		v.requests = nil
		r := httptest.NewRecorder()
		e.ServeHTTP(r, httptest.NewRequest("GET", "/admin?range=custom&from=2025-03-02&to=2025-03-02&project="+project, nil))
		if cc := r.Result().Header.Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("首页 %s 状态 %d 的 Cache-Control = %q", project, r.Code, cc)
		}
		if r.Code != status || strings.Contains(r.Body.String(), "private-db-error") {
			t.Fatalf("%s: %d %.180s", project, r.Code, r.Body.String())
		}
		return r.Body.String()
	}
	get("absent", 404)
	get("a&project=b", 400)
	if len(v.requests) != 0 {
		t.Fatal("未知工程不能读统计")
	}
	body := get("b", 200)
	if len(v.requests) != 2 || v.requests[0].From != "2025-03-01" || v.requests[1].From != "2025-03-02" || v.requests[0].ProjectID != "b" || v.requests[1].ProjectID != "b" {
		t.Fatalf("两期工程和窗口不符 %+v", v.requests)
	}
	for _, part := range []string{`name="project" value="b"`, `project=b`, `data-units="333"`, `data-prev-units="10"`, `data-label="18:00"`, "3230.0%"} {
		if !strings.Contains(body, part) {
			t.Errorf("缺少 %s", part)
		}
	}
	if strings.Contains(body, "dash-tab-sales") || strings.Contains(body, "private-db-error") {
		t.Fatal("未授权的订单统计不能出现")
	}
	if body = get("a", 200); !strings.Contains(body, `data-units="0"`) {
		t.Fatal("成功的零流量应显示")
	}
	allowOrders = true
	if body = get("b", 500); !strings.Contains(body, `data-units="333"`) || strings.Contains(body, "dash-tab-sales") || !strings.Contains(body, `role="alert"`) {
		t.Fatal("缺少订单数据源应独立报错")
	}
	allowOrders = false
	for _, v.broken = range []string{"2025-03-01", "2025-03-02"} {
		if body = get("b", 500); strings.Contains(body, "data-dash-count") || !strings.Contains(body, `role="alert"`) {
			t.Fatal("两期任一期失败不得展示伪统计")
		}
	}

	v.broken = ""
	allowCustomers = true
	h.dashboard = workbenchservice.NewDashboard(dashboardProjects{}, brokenGrowth{}, v, v, nil)
	if body = get("b", 500); !strings.Contains(body, `data-units="333"`) || strings.Contains(body, `data-dash-count>789`) || !strings.Contains(body, `role="alert"`) {
		t.Fatal("客户趋势失败须保留流量且隐藏不完整的客户统计")
	}
}

func TestDashboardAIHomeTabRequiresPostChatPermission(t *testing.T) {
	v := &dashboardViews{}
	h := &Handle{dashboard: workbenchservice.NewDashboard(dashboardProjects{}, nil, v, v, nil)}
	allowPostChat := false
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return allowPostChat && method == http.MethodPost && path == "/api/ai/chat"
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	pageview.InstallOnRouter(e)
	e.Scene(workbenchErrScene).Page().GET("/admin", web.NoStore, h.Dashboard)
	if err := e.Group("/admin").BindViews(); err != nil {
		t.Fatal(err)
	}

	get := func(target string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		e.ServeHTTP(r, httptest.NewRequest(http.MethodGet, target, nil))
		return r
	}

	// 无 POST /api/ai/chat 权限：不渲染 AI 工作台标签，直访 ?tab=ai 返回 403。
	r := get("/admin?project=a")
	if r.Code != http.StatusOK || strings.Contains(r.Body.String(), `data-home-tab="ai"`) {
		t.Fatalf("无 POST /api/ai/chat 权限不应渲染 AI 工作台标签: code=%d", r.Code)
	}
	if r = get("/admin?project=a&tab=ai"); r.Code != http.StatusForbidden {
		t.Fatalf("无 POST /api/ai/chat 权限直访 ?tab=ai 应返回 403: got %d", r.Code)
	}

	// 仅授予 POST /api/ai/chat（GET 为 false）：渲染 AI 工作台标签，直访 ?tab=ai 返回 200 并激活 ai。
	allowPostChat = true
	r = get("/admin?project=a")
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `data-home-tab="ai"`) {
		t.Fatalf("有 POST /api/ai/chat 权限应渲染 AI 工作台标签: code=%d", r.Code)
	}
	r = get("/admin?project=a&tab=ai")
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `data-active-tab="ai"`) {
		t.Fatalf("有 POST /api/ai/chat 权限直访 ?tab=ai 应返回 200 并激活 ai: code=%d", r.Code)
	}
}
