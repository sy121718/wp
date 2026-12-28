package middleware

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go_wp/pkg/casbin"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestRouteAuthzUsesRegisteredPatternAndAllGuards(t *testing.T) {
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	r := web.New(nil)
	view.InstallOnRouter(r)
	admin := r.Group("/admin", func(c *web.Ctx) { c.Set("user_id", int64(51)); c.Next() })
	handler := func(c *web.Ctx) { c.String(200, "reached") }
	const pattern = "/admin/items/{id}"
	own := RouteAuthz()
	admin.Action().POST("/items/{id}", own, PageAuthz("/admin/read"), PageAuthzAs("/admin/approve", "POST"), handler)
	admin.Fragment().GET("/items/{id}", own, handler)
	for _, method := range []string{"GET", "POST"} {
		raw, ok := r.RouteMeta(method, pattern, RouteAuthzMetaKey)
		if !ok || raw != (AuthzTarget{Obj: pattern, Act: method}) {
			t.Fatalf("主守卫 %s %v", method, raw)
		}
	}
	raw, _ := r.RouteMeta("POST", pattern, AdditionalAuthzKey)
	extras, ok := raw.(*[]AuthzTarget)
	if !ok || extras == nil || !slices.Equal(*extras, []AuthzTarget{{Obj: "/admin/read", Act: "GET"}, {Obj: "/admin/approve", Act: "POST"}}) {
		t.Fatalf("附加守卫顺序有误 %v", raw)
	}
	verify := func(method string, allowed bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, "/admin/items/42", nil))
		if allowed {
			if rec.Code != 200 || rec.Body.String() != "reached" {
				t.Fatalf("%s 未放行 %d %s", method, rec.Code, rec.Body)
			}
			return
		}
		if rec.Code != 403 || strings.Contains(rec.Body.String(), "reached") ||
			method == "POST" && rec.Header().Get("X-UI-Action") != "1" ||
			method == "GET" && !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s 拒绝协议有误 %d %v %s", method, rec.Code, rec.Header(), rec.Body)
		}
	}
	allow := func(path, method string) {
		t.Helper()
		if ok, err := enforcer.AddPolicy("51", path, method, "test"); err != nil || !ok {
			t.Fatalf("添加权限失败 %v", err)
		}
	}
	allow("/admin/items/42", "GET")
	verify("GET", false)
	allow(pattern, "GET")
	verify("GET", true)
	verify("POST", false)
	allow(pattern, "POST")
	verify("POST", false)
	allow("/admin/read", "GET")
	verify("POST", false)
	allow("/admin/approve", "POST")
	verify("POST", true)
}
