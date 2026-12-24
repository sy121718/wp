package fxhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	fxcontract "go_wp/internal/module/fx/contract"
	fxdto "go_wp/internal/module/fx/dto"
	fxenums "go_wp/internal/module/fx/enums"
	fxservice "go_wp/internal/module/fx/service"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const fxPath = "/admin/system/fx"

func TestFxViewBindings(t *testing.T) {
	for _, dev := range []bool{true, false} {
		r := web.New(templates.NewJetHTMLRender("internal/templates", dev))
		m := FxModule{Service: new(fxservice.Service), platform: &platform.Platform{AdminPages: r.Group("/admin").Page()}}
		m.Setup()
		if err := r.Group(fxPath).BindViews(); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{fxPath: "admin/system/fx_settings.html", fxPath + "/rate-form": "admin/system/drawers/fx_rate_form.html"}
		for _, route := range r.Routes() {
			if route.Method == http.MethodGet {
				expected := web.ProtocolHTMLFragment
				if route.Path == fxPath {
					expected = web.ProtocolHTMLPage
				}
				if route.View.Template == "" || route.View.Template != want[route.Path] || route.Protocol != expected {
					t.Errorf("dev=%t 未正确绑定 %+v", dev, route)
				}
				delete(want, route.Path)
			} else if route.Protocol != web.ProtocolHTMLFragment || route.View.Template != "" {
				t.Errorf("写入应使用统一回执：%+v", route)
			}
		}
		if len(want) > 0 {
			t.Fatalf("未注册 %v", want)
		}
	}
}

type settingsService struct {
	PageService
	err   error
	saved any
}

func (s *settingsService) SettingsPageData(ctx context.Context, q *fxdto.SettingsQuery) (*fxdto.SettingsPageResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.PageService.SettingsPageData(ctx, q)
}

func (s *settingsService) SaveSettings(_ context.Context, req *fxcontract.SaveSettingsReq) (*fxcontract.Settings, error) {
	s.saved = *req
	return nil, s.err
}

func (s *settingsService) AddManualRate(_ context.Context, req *fxcontract.AddManualRateReq) (*fxcontract.Rate, error) {
	s.saved = *req
	return nil, s.err
}

func (s *settingsService) ResolvePending(_ context.Context, req *fxcontract.ResolvePendingReq) error {
	s.saved = *req
	return s.err
}

func TestFxSettingsHTTP(t *testing.T) {
	svc := &settingsService{PageService: new(fxservice.Service)}
	h := NewFxSettingsHandle(svc)
	r := web.New(templates.NewJetHTMLRender("internal/templates", false))
	pageview.InstallOnRouter(r)
	var key string
	// 真实出口接管渲染；控制器只交出结果或错误，不能抢先写入。
	checked := func(fn web.ResultHandler) web.ResultHandler {
		return func(c *web.Ctx) (web.Result, error) {
			result, err := fn(c)
			if c.Written() || (result == nil) == (err == nil) {
				t.Fatalf("%s 返回值或响应时机错误：%T, %v", c.Request().URL.Path, result, err)
			}
			if fact, ok := facing.FactOf(err); ok {
				key = fact.Key
			}
			return result, err
		}
	}
	g := r.Group(fxPath, func(c *web.Ctx) {
		c.Set("user_id", int64(7))
		c.Set("username", "tester")
		c.Next()
	}).Scene("fx")
	g.GET("", checked(h.FxSettingsPage)).Page()
	g.GET("/rate-form", checked(h.FxRateForm)).Fragment()
	g.Fragment().POST("/settings", checked(h.SaveSettings))
	g.Fragment().POST("/rate", checked(h.AddRate))
	g.Fragment().POST("/pending", checked(h.ResolvePending))
	if err := g.BindViews(); err != nil {
		t.Fatal(err)
	}
	check := func(method, path, body, contentType string, status int, want string) string {
		t.Helper()
		svc.saved, key = nil, ""
		req := httptest.NewRequest(method, fxPath+path, strings.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		got := w.Body.String()
		if w.Code != status || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(got, want) {
			t.Fatalf("%s %s 响应 %d，期望 %d 和 %q，收到 %.400s", method, path, w.Code, status, want, got)
		}
		return got
	}
	page := check("GET", "?base=EUR&quote=GBP", "", "", 200, "EUR → GBP")
	if !strings.Contains(page, `id="fx-pair-base"`) || strings.Contains(page, `id="fx-rate-form"`) {
		t.Fatal("汇率设置页标记错误")
	}
	drawer := check("GET", "/rate-form?project=p1&base=EUR&quote=GBP", "", "", 200, `id="fx-rate-form"`)
	for _, want := range []string{`name="projectId" value="p1"`, `name="baseCode" value="EUR"`, `name="quoteCode" value="GBP"`} {
		if !strings.Contains(drawer, want) {
			t.Errorf("抽屉缺少 %s", want)
		}
	}
	svc.err = errors.New("fx aggregate failed")
	if got := check("GET", "", "", "", 500, `data-ui-error`); strings.Contains(got, svc.err.Error()) {
		t.Error("泄露服务错误")
	}
	const form = "application/x-www-form-urlencoded"
	for _, tc := range []struct {
		path, body string
		want       any
	}{
		{"/settings", "projectId=p1&provider=ecb&autoSyncEnabled=1", fxcontract.SaveSettingsReq{ProjectID: "p1", Provider: "ecb", AutoSyncEnabled: true, DeviationThresholdPct: 20, StaleAlertDays: 3, OperatorID: "7", OperatorName: "tester"}},
		{"/rate", "projectId=p1&baseCode=EUR&quoteCode=GBP&rate=1.25", fxcontract.AddManualRateReq{ProjectID: "p1", Base: "EUR", Quote: "GBP", Rate: "1.25", OperatorID: "7", OperatorName: "tester"}},
		{"/pending", "projectId=p1&logId=01234567-89ab-4def-8401-234567890123&approve=1", fxcontract.ResolvePendingReq{ProjectID: "p1", LogID: "01234567-89ab-4def-8401-234567890123", Approve: true, OperatorID: "7", OperatorName: "tester"}},
	} {
		svc.err = nil
		check("POST", tc.path, tc.body, form, 200, `role="status"`)
		if svc.saved != tc.want {
			t.Errorf("%s 写入 %+v，应为 %+v", tc.path, svc.saved, tc.want)
		}
		check("POST", tc.path, "{}", "application/json", 400, `data-ui-error`)
		if svc.saved != nil || key != fxenums.ErrCodeInvalid {
			t.Fatalf("%s 非法请求写入 %+v，错误键 %s", tc.path, svc.saved, key)
		}
		svc.err = fxenums.Err(fxenums.ErrRateStale)
		check("POST", tc.path, tc.body, form, 422, `data-ui-error`)
		if key != fxenums.ErrRateStale {
			t.Fatalf("%s 错误键 %s", tc.path, key)
		}
	}
}
