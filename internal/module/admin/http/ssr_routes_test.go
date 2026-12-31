package adminhttp

import (
	"testing"

	adminservice "go_wp/internal/module/admin/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

func TestAdminSSRRouteProtocolsAndTargets(t *testing.T) {
	r := web.New(nil)
	SetupRoutes(&platform.Platform{Router: r, BaseAPI: r.Group("/api"), API: r.Group("/api").WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}), AdminPages: r.Group("/admin").Page()}, adminservice.NewService(nil), false)
	registered := make(map[string]web.RouteInfo)
	for _, route := range r.Routes() {
		registered[route.Method+" "+route.Path] = route
	}
	check := func(method, path string, protocol web.Protocol, target mw.AuthzTarget) {
		t.Helper()
		route, ok := registered[method+" "+path]
		if !ok || route.Protocol != protocol {
			t.Errorf("%s %s 期望协议 %v，实际 %+v", method, path, protocol, route)
		}
		if auth, ok := r.RouteMeta(method, path, mw.RouteAuthzMetaKey); !ok || auth != target {
			t.Errorf("%s %s 授权目标应为 %+v，实际 %+v", method, path, target, auth)
		}
	}
	for _, tc := range []struct{ api, page, edit string }{
		{"admin", "administrators", "edit"},
		{"role", "roles", "update"},
		{"datarule", "datarules", "update"},
		{"menu", "menus", "update"},
	} {
		t.Run(tc.page, func(t *testing.T) {
			api, page := "/api/"+tc.api, "/admin/"+tc.page
			for _, action := range []string{"create", tc.edit, "delete"} {
				if _, ok := r.LookupRoute("POST", api+"/"+action); ok {
					t.Errorf("旧数据写入口仍存在 %s/%s", api, action)
				}
			}
			for _, action := range []string{"create", "update", "delete"} {
				check("POST", page+"/"+action, web.ProtocolAction, mw.AuthzTarget{})
			}
			if tc.api != "menu" {
				if _, ok := r.LookupRoute("GET", api+"/list"); ok {
					t.Errorf("旧数据列表仍存在 %s/list", api)
				}
				check("GET", page, web.ProtocolHTMLPage, mw.AuthzTarget{})
			} else {
				check("GET", api+"/tree", web.ProtocolJSON, mw.AuthzTarget{})
				check("GET", page, web.ProtocolHTMLPage, mw.AuthzTarget{Obj: api + "/tree", Act: "GET"})
			}
			check("GET", api+"/detail", web.ProtocolJSON, mw.AuthzTarget{})
			check("GET", page+"/new", web.ProtocolHTMLFragment, mw.AuthzTarget{Obj: page + "/create", Act: "POST"})
			check("GET", page+"/edit", web.ProtocolHTMLFragment, mw.AuthzTarget{Obj: page + "/update", Act: "POST"})
			check("POST", page+"/bulk-delete", web.ProtocolAction, mw.AuthzTarget{Obj: page + "/delete", Act: "POST"})
			if registered["POST "+page+"/bulk-delete"].Handler != registered["POST "+page+"/delete"].Handler {
				t.Error("同一删除契约应只用一个处理器")
			}
		})
	}
}
