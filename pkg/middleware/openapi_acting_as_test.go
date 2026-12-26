package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/casbin"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestOpenAPIActingAsPermissions(t *testing.T) {
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	change := func(ok bool, err error) {
		t.Helper()
		if !ok || err != nil {
			t.Fatalf("策略修改失败 %v", err)
		}
	}
	const role = "editor"
	change(enforcer.AddRoleForUser("51", role))
	change(enforcer.AddNamedGroupingPolicy("g2", role, "active"))
	change(enforcer.AddPolicy(role, "/admin/assist", "POST", "assist"))
	change(enforcer.AddPolicy(role, "/admin/read", "GET", "read"))
	change(enforcer.AddPolicy(role, "/admin/approve", "POST", "approve"))
	change(enforcer.AddPolicy("1", "/api/v1/entries", "GET", "read"))
	change(enforcer.AddPolicy("1", "/api/v1/entries/{id}", "PATCH", "edit"))
	verifier := stubVerifier{tokens: map[string]*OpenAPIIdentity{
		"agent":    {Kind: "acting_as", UserID: 51, Scopes: []string{"*"}, Delegate: AuthzTarget{Obj: "/admin/assist", Act: "POST"}},
		"external": {Kind: "pat", UserID: 51, Scopes: []string{"*"}},
		"limited":  {Kind: "pat", UserID: 51, Scopes: []string{"read"}},
	}}
	r := web.New(nil)
	view.InstallOnRouter(r)
	auth := OpenAPIAuthMiddleware(routeVerifier{verifier})
	root := r.Group("/api/v1", auth).JSON()
	api := root.Group("", CasbinMiddleware())
	handler := func(c *web.Ctx) { c.JSON(200, map[string]bool{"ok": true}) }
	api.GET("/entries", handler).OpenAPI(web.APIMeta{Domain: "entries", ActingAs: []web.APITarget{{Path: "/admin/read", Method: "GET"}}})
	api.PATCH("/entries/{id}", handler).OpenAPI(web.APIMeta{Domain: "entries", ActingAs: []web.APITarget{{Path: "/admin/edit", Method: "POST"}}})
	api.POST("/review", handler).OpenAPI(web.APIMeta{Domain: "entries", ActingAs: []web.APITarget{{Path: "/admin/approve", Method: "POST"}, {Path: "/admin/reject", Method: "POST"}}})
	api.POST("/drafts", handler).OpenAPI(web.APIMeta{Domain: "entries", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/admin/read", Method: "GET"}, {Path: "/admin/edit", Method: "POST"}}})
	api.GET("/private", handler).OpenAPI(web.APIMeta{Domain: "entries"})
	_, discovery := OpenAPIDiscoveryHandlers(r.APIEntries())
	root.GET("/openapi/{file...}", discovery)
	call := func(token, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1"+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	verify := func(token, method, path string, allow bool) {
		t.Helper()
		expected := http.StatusForbidden
		if allow {
			expected = http.StatusOK
		}
		resp := call(token, method, strings.Replace(path, "{id}", "7", 1))
		if resp.Code != expected {
			t.Fatalf("%s %s %s 状态 %d，预期 %d，%s", token, method, path, resp.Code, expected, resp.Body.String())
		}
		doc := call(token, "GET", "/openapi/entries.json")
		visible := strings.Contains(doc.Body.String(), `"path":"/api/v1`+path+`"`)
		if visible != allow {
			t.Fatalf("发现与实际授权不符 %s %s %s %s", token, method, path, doc.Body.String())
		}
	}
	verify("agent", "GET", "/entries", true)
	verify("agent", "GET", "/private", false)
	verify("external", "GET", "/entries", false)
	verify("agent", "PATCH", "/entries/{id}", false)
	change(enforcer.AddPolicy(role, "/admin/edit", "POST", "edit"))
	verify("agent", "PATCH", "/entries/{id}", true)
	verify("agent", "POST", "/drafts", true)
	verify("agent", "POST", "/review", false)
	change(enforcer.AddPolicy(role, "/admin/reject", "POST", "reject"))
	verify("agent", "POST", "/review", true)
	change(enforcer.RemovePolicy(role, "/admin/approve", "POST", "approve"))
	verify("agent", "POST", "/review", false)
	change(enforcer.RemoveNamedGroupingPolicy("g2", role, "active"))
	verify("agent", "GET", "/entries", false)
	change(enforcer.AddNamedGroupingPolicy("g2", role, "active"))
	change(enforcer.RemovePolicy(role, "/admin/edit", "POST", "edit"))
	verify("agent", "PATCH", "/entries/{id}", false)
	change(enforcer.AddPolicy("51", "/api/v1/entries/{id}", "PATCH", "edit"))
	change(enforcer.AddPolicy("51", "/api/v1/drafts", "POST", "edit"))
	verify("agent", "POST", "/drafts", false)
	verify("external", "POST", "/drafts", false)
	verify("agent", "PATCH", "/entries/{id}", true)
	verify("external", "PATCH", "/entries/{id}", true)
	verify("limited", "PATCH", "/entries/{id}", false)
	change(enforcer.RemovePolicy(role, "/admin/assist", "POST", "assist"))
	verify("agent", "PATCH", "/entries/{id}", false)
	verify("external", "PATCH", "/entries/{id}", true)
}

type routeVerifier struct{ stubVerifier }

func (routeVerifier) RoutePerms(path, method string) []string {
	return OpenAPICasbinRoutePerms(path, method)
}
