package feature

import (
	"context"
	"errors"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	orderhttp "go_wp/internal/module/order/inbound/http"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

const orderPageLoadErrText = `pq: relation "projects" does not exist (SQLSTATE 42P01)`

var orderPageLeakMarkers = []string{"SQLSTATE", "42P01", "pq:", `relation "`}

const orderPageLoadFailedTitle = "这一页的数据没能读出来"

const orderPageInternalText = "系统内部错误，请稍后重试"

type fakeOrderProjectService struct {
	projectcontract.ProjectService
	err error
}

func (f *fakeOrderProjectService) List(context.Context) ([]projectdto.ProjectResp, error) {
	if f.err != nil {
		return nil, f.err
	}
	return nil, nil
}

func newOrderPageEngine(t *testing.T, projects projectcontract.ProjectService) *web.Router {
	t.Helper()
	orders := orderhttp.NewHandle(nil, orderhttp.OrderPagePorts{Projects: projects, Dict: nil})
	coupons := orderhttp.NewHandle(nil, orderhttp.OrderPagePorts{CouponProjects: projects})
	workbench := orderhttp.NewWorkbenchHandle(nil, projects)

	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath:     support.NewComponentTestConfig(t),
		InitComponents: true,
		RouteRegistrar: func(e *web.Router) {
			pageview.InstallOnRouter(e)
			e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
			e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
			text.SetRoutePort(e.URL, false)

			e.GET("/admin/orders", orders.OrdersPage)
			e.POST("/admin/orders/bulk-finish", func(*web.Ctx) (any, error) { return nil, nil }).Fragment()
			e.GET("/admin/coupons", coupons.CouponsPage)
			e.GET("/admin/returns", workbench.AftersaleWorkbench).Name("admin.order.returns")
			for _, prefix := range []string{"/admin/orders", "/admin/coupons", "/admin/returns"} {
				if err := e.Group(prefix).BindViews(); err != nil {
					t.Fatal(err)
				}
			}
		},
	})
	if err != nil {
		t.Fatalf("隔离依赖已就绪，组件初始化失败: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	return engine
}

func fetchOrderPage(t *testing.T, engine *web.Router, path, rawQuery string) string {
	t.Helper()
	target := path
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s 状态码 %d（降级渲染必须仍是 200）: %s", target, recorder.Code, recorder.Body.String())
	}
	return recorder.Body.String()
}

func orderPageAlert(body string) string {
	const marker = `role="alert">`
	i := strings.Index(body, marker)
	if i < 0 {
		return ""
	}
	rest := body[i+len(marker):]
	if j := strings.Index(rest, "</p>"); j >= 0 {
		return rest[:j]
	}
	return rest
}

func assertOrderPageNoLeak(t *testing.T, where, body string) {
	t.Helper()
	for _, marker := range orderPageLeakMarkers {
		if strings.Contains(body, marker) {
			t.Errorf("%s 泄漏内部细节 %q", where, marker)
		}
	}
}

var orderPageCases = []struct{ name, path string }{
	{"订单", "/admin/orders"},
	{"优惠码", "/admin/coupons"},
}

func TestAftersaleWorkbenchLoadFailureReturnsSanitized500HTML(t *testing.T) {
	engine := newOrderPageEngine(t, &fakeOrderProjectService{err: errors.New(orderPageLoadErrText)})
	stale := "订单不存在"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/returns?err="+url.QueryEscape(stale), nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("售后工作台装载失败应返回 500 脱敏错误页，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "</html>") || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("售后工作台错误响应必须是完整 HTML 页")
	}
	if !strings.Contains(body, orderPageInternalText) {
		t.Errorf("错误页应包含归口文案 %q，实际 %s", orderPageInternalText, body)
	}
	if strings.Contains(body, stale) {
		t.Errorf("错误页不得回显伪造的 ?err= 参数 %q", stale)
	}
	for _, misleading := range misdirectingEmptyTexts {
		if strings.Contains(body, misleading) {
			t.Errorf("装载失败不得误导为 %q", misleading)
		}
	}
	assertOrderPageNoLeak(t, "/admin/returns 装载失败", body)
}

func TestAftersaleWorkbenchEmptyStateWhenLoadSucceeds(t *testing.T) {
	engine := newOrderPageEngine(t, &fakeOrderProjectService{})
	body := fetchOrderPage(t, engine, "/admin/returns", "")
	if !strings.Contains(body, "没有符合条件的售后单") {
		t.Errorf("售后工作台无数据时应显示空态文案")
	}
	if strings.Contains(body, orderPageLoadFailedTitle) {
		t.Errorf("装载成功时不得显示装载失败空态")
	}
	if orderPageAlert(body) != "" {
		t.Errorf("装载成功时不应有提示条，got %q", orderPageAlert(body))
	}
}

var misdirectingEmptyTexts = []string{"还没有站点工程", "这个工程还没有"}

func TestOrderPageLoadFailureDegradesToFullPage(t *testing.T) {
	engine := newOrderPageEngine(t, &fakeOrderProjectService{err: errors.New(orderPageLoadErrText)})

	for _, tc := range orderPageCases {
		t.Run(tc.name, func(t *testing.T) {
			body := fetchOrderPage(t, engine, tc.path, "")

			if !strings.Contains(body, "</html>") {
				t.Fatalf("%s 装载失败未渲染完整页面（缺 </html>）—— 页壳被整块吃掉", tc.path)
			}

			for _, marker := range []string{`list-card-head`, `class="card list-card"`, "<thead>"} {
				if !strings.Contains(body, marker) {
					t.Errorf("%s 装载失败后页面骨架必须还在（缺 %s）", tc.path, marker)
				}
			}

			alert := orderPageAlert(body)
			if !strings.Contains(alert, orderPageInternalText) {
				t.Errorf("%s 提示条应是归口文案 %q，got %q", tc.path, orderPageInternalText, alert)
			}
			assertOrderPageNoLeak(t, tc.path+" 装载失败", body)
		})
	}
}

func TestOrderPageLoadFailureKeepsEmptyStateHonest(t *testing.T) {
	engine := newOrderPageEngine(t, &fakeOrderProjectService{err: errors.New(orderPageLoadErrText)})

	for _, tc := range orderPageCases {
		t.Run(tc.name, func(t *testing.T) {
			body := fetchOrderPage(t, engine, tc.path, "")

			if !strings.Contains(body, orderPageLoadFailedTitle) {
				t.Errorf("%s 装载失败时空态应显示 %q", tc.path, orderPageLoadFailedTitle)
			}
			for _, misleading := range misdirectingEmptyTexts {
				if strings.Contains(body, misleading) {
					t.Errorf("%s 装载失败时空态出现了误导文案 %q（把「没读出来」说成「没有数据」）",
						tc.path, misleading)
				}
			}

			if strings.Contains(body, `href="/admin/pages"`) {
				t.Errorf("%s 装载失败时空态不应给出「去页面管理建工程」的引导", tc.path)
			}
		})
	}
}

func TestOrderPageLoadFailureIgnoresStaleErrParam(t *testing.T) {
	engine := newOrderPageEngine(t, &fakeOrderProjectService{err: errors.New(orderPageLoadErrText)})

	stale := "订单不存在"
	for _, tc := range orderPageCases {
		t.Run(tc.name, func(t *testing.T) {
			body := fetchOrderPage(t, engine, tc.path, "err="+url.QueryEscape(stale))

			alert := orderPageAlert(body)
			if !strings.Contains(alert, orderPageInternalText) {
				t.Errorf("%s 装载失败应显示归口文案，got %q", tc.path, alert)
			}

			if strings.Contains(body, stale) {
				t.Errorf("%s 正文里出现了伪造的 ?err= 文案 %q —— 页面不应再读取该参数", tc.path, stale)
			}
		})
	}
}

func TestOrderPageEmptyStateStillShownWhenLoadSucceeds(t *testing.T) {
	engine := newOrderPageEngine(t, &fakeOrderProjectService{})

	for _, tc := range orderPageCases {
		t.Run(tc.name, func(t *testing.T) {
			body := fetchOrderPage(t, engine, tc.path, "")

			if !strings.Contains(body, "还没有站点工程") {
				t.Errorf("%s 无工程时应显示「还没有站点工程」空态", tc.path)
			}
			if strings.Contains(body, orderPageLoadFailedTitle) {
				t.Errorf("%s 装载成功时不得显示装载失败空态", tc.path)
			}

			if orderPageAlert(body) != "" {
				t.Errorf("%s 装载成功时不应有提示条，got %q", tc.path, orderPageAlert(body))
			}
		})
	}
}
