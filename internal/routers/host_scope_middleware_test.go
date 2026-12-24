package routers

import (
	paymenthttp "go_wp/internal/module/payment/inbound/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/platform"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type stubHostResolver struct {
	bindings map[string]projectcontract.HostBinding
}

func (s stubHostResolver) ResolveHost(host string) (projectcontract.HostBinding, bool) {
	b, ok := s.bindings[host]
	return b, ok
}

func TestHostScopeMiddlewareSetsTrustedScope(t *testing.T) {
	resolver := stubHostResolver{
		bindings: map[string]projectcontract.HostBinding{
			"shop.example.com:8080": {
				ProjectID:   "proj-1",
				SiteID:      "site-1",
				PrimaryHost: "primary.example.com",
				SalesMode:   "commerce",
			},
		},
	}

	var (
		gotProject, gotSite, gotDomain, gotSalesMode string
		gotOK, gotBindingOK, gotSpaceRoot            bool
		gotBinding                                   projectcontract.HostBinding
	)

	r := web.New(nil)
	r.POST("/api/site/cart/add", HostScopeMiddleware(resolver), func(c *web.Ctx) {
		gotProject, gotSite, gotDomain, gotSalesMode, gotOK = builtin.SiteScopeFromCtx(c)
		gotBinding, gotBindingOK = HostBindingFromCtx(c)
		_, gotSpaceRoot = c.Get(builtin.SiteSpaceRootKey)
		c.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/site/cart/add", nil)
	req.Host = "shop.example.com:8080"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if !gotOK || gotProject != "proj-1" || gotSite != "site-1" || gotDomain != "shop.example.com" || gotSalesMode != "commerce" {
		t.Fatalf("unexpected site scope: ok=%v project=%q site=%q domain=%q salesMode=%q",
			gotOK, gotProject, gotSite, gotDomain, gotSalesMode)
	}
	if !gotBindingOK || gotBinding.SiteID != "site-1" {
		t.Fatalf("unexpected host binding: ok=%v binding=%+v", gotBindingOK, gotBinding)
	}
	if gotSpaceRoot {
		t.Fatalf("HostScopeMiddleware must not set %s", builtin.SiteSpaceRootKey)
	}
}

func TestHostScopeMiddlewareRejectsUnknownHost(t *testing.T) {
	for name, resolver := range map[string]projectcontract.HostResolver{
		"missing":       nil,
		"uninitialized": projectservice.NewHostRegistry(),
		"unknown":       stubHostResolver{},
		"incomplete":    stubHostResolver{bindings: map[string]projectcontract.HostBinding{"unknown.example.com": {ProjectID: "project"}}},
	} {
		t.Run(name, func(t *testing.T) {
			r := web.New(nil)
			invoked := false
			handler := func(c *web.Ctx) { invoked = true; c.WriteHeader(http.StatusOK) }
			r.Group("").JSON().POST("/api/site/cart/add", HostScopeMiddleware(resolver), handler)
			r.POST("/analytics/collect", collectHostScopeMiddleware(resolver), handler)
			for path, want := range map[string]int{"/api/site/cart/add": 404, "/analytics/collect": 204} {
				req := httptest.NewRequest(http.MethodPost, path+"?projectId=other&siteId=other", nil)
				req.Host = "unknown.example.com"
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				if rec.Code != want || invoked {
					t.Fatalf("%s %d 业务调用=%v", path, rec.Code, invoked)
				}
				if want == 204 && rec.Body.Len() != 0 {
					t.Fatal(rec.Body.String())
				}
				if want == 404 && !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
					t.Fatalf("缺少 JSON 响应: %v", rec.Header())
				}
			}
		})
	}
}

func TestHostScopeMiddlewarePaymentProtocol(t *testing.T) {
	r := web.New(nil)
	view.InstallOnRouter(r)
	paymenthttp.NewPaymentModule(paymenthttp.PaymentDeps{Platform: &platform.Platform{Router: r}, PublicMiddleware: []web.Middleware{HostScopeMiddleware(stubHostResolver{})}}).Setup()
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/site/checkout/payment-methods", nil))
	if rec.Code != 404 {
		t.Fatalf("站点支付方式必须先校验 Host，实际 %d", rec.Code)
	}
	// 超过回调体积上限，进入支付接收器即返回 413，不进入账务。
	for _, path := range []string{"/api/site/payments/webhook/project/channel", "/api/site/payments/external/report"} {
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("x", 65537))))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("%s 未按回调协议处理 %d", path, rec.Code)
		}
	}
}
