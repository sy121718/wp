package routers

import (
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"testing"
)

func TestResourceRoutesUseRegisteredGuards(t *testing.T) {
	r := web.New(nil)
	h := func(c *web.Ctx) {}
	r.Page().GET("/admin/stock", mw.PageAuthzAs("/api/change", "POST"), h)
	r.Page().GET("/admin/items/{id}", mw.PageAuthz("/api/list"), h)
	r.Fragment().GET("/admin/drawer", mw.CasbinMiddlewareForPath("/api/list"), h)
	r.Page().GET("/public", h)
	r.Page().GET("/admin/detail", mw.PageAuthz("/a"), mw.PageAuthz("/b"), h)
	r.Group("/api", mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).POST("/change", h)
	routes := resourceRoutes(r)
	if len(routes) != 4 {
		t.Fatalf("仅应包含单一授权目标的后台路由: %+v", routes)
	}
	for _, rt := range routes {
		if rt.Navigable != (rt.Path == "/admin/stock") {
			t.Fatalf("导航资格错误: %+v", rt)
		}
		if rt.Path == "/admin/stock" && (rt.APIPath != "/api/change" || rt.APIMethod != "POST") {
			t.Fatalf("授权目标错误: %+v", rt)
		}
	}
}

var WireResourceViewForTest = wireViewPorts
var ResourceRoutesForTest = resourceRoutes
