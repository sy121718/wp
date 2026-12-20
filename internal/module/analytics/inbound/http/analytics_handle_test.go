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
	r.POST("/analytics/collect", NewHandle(stub, nil).Collect)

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
	r.POST("/analytics/collect", injectScope, NewHandle(stub, nil).Collect)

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
