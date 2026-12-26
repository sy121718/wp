package analyticshttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	"go_wp/pkg/web"
)

type collectStub struct {
	analyticscontract.AnalyticsService
	called int
	last   *analyticsdto.CollectReq
}

func (s *collectStub) Collect(_ context.Context, req *analyticsdto.CollectReq) error {
	s.called++
	s.last = req
	return nil
}

func TestCollectDropsWithoutTrustedSiteScope(t *testing.T) {
	stub := &collectStub{}
	r := web.New(nil)
	setupAnalyticsRoutes(r, nil, nil, stub, nil, nil, nil)

	form := url.Values{
		"projectId": {"spoofed-project"},
		"path":      {"/product"},
	}
	req := httptest.NewRequest(http.MethodPost, "/analytics/collect", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("want 204, got %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("want Cache-Control=no-store, got %q", cc)
	}
	if stub.called != 0 {
		t.Fatalf("svc.Collect must not be called without trusted site scope, called=%d last=%+v", stub.called, stub.last)
	}
}

func TestCollectUsesTrustedSiteScopeOverBody(t *testing.T) {
	stub := &collectStub{}
	r := web.New(nil)
	injectScope := func(c *web.Ctx) {
		c.Set(builtin.SiteProjectIDKey, "proj-trusted")
		c.Set(builtin.SiteIDKey, "site-trusted")
		c.Set(builtin.SiteDomainKey, "shop.example.com")
		c.Set(builtin.SiteSalesModeKey, "commerce")
		c.Next()
	}
	setupAnalyticsRoutes(r, nil, nil, stub, nil, nil, []web.Middleware{injectScope})

	form := url.Values{
		"projectId": {"spoofed-project"},
		"path":      {"/product"},
	}
	req := httptest.NewRequest(http.MethodPost, "/analytics/collect", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("want 204, got %d", rec.Code)
	}
	if stub.called != 1 || stub.last == nil {
		t.Fatalf("want svc.Collect called once, got called=%d", stub.called)
	}
	if stub.last.ProjectID != "proj-trusted" || stub.last.SiteID != "site-trusted" {
		t.Fatalf("want trusted scope (proj-trusted, site-trusted), got (%q, %q)", stub.last.ProjectID, stub.last.SiteID)
	}
}

func TestCollectNoStoreBeforeVisitorGuard(t *testing.T) {
	stub := &collectStub{}
	r := web.New(nil)
	setupAnalyticsRoutes(r, nil, nil, stub, nil, nil, []web.Middleware{func(c *web.Ctx) {
		c.WriteHeader(http.StatusForbidden)
		c.Abort()
	}})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/analytics/collect", nil))
	if rec.Code != http.StatusForbidden || rec.Result().Header.Get("Cache-Control") != "no-store" || stub.called != 0 {
		t.Fatalf("访客守卫提前拒绝应禁止缓存且不打点，实际 %d %v 调用 %d 次", rec.Code, rec.Result().Header, stub.called)
	}
}
