package routers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/internal/middleware/builtin"
	projectcontract "go_wp/internal/module/project/contract"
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

func TestHostScopeMiddlewarePassesThroughUnknownHost(t *testing.T) {
	resolver := stubHostResolver{bindings: map[string]projectcontract.HostBinding{}}

	var gotOK bool
	r := web.New(nil)
	r.POST("/analytics/collect", HostScopeMiddleware(resolver), func(c *web.Ctx) {
		_, _, _, _, gotOK = builtin.SiteScopeFromCtx(c)
		c.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/analytics/collect", nil)
	req.Host = "unknown.example.com"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("want 204 pass-through, got %d", rec.Code)
	}
	if gotOK {
		t.Fatalf("unknown host must not populate trusted site scope")
	}
}
