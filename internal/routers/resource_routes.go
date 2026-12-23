package routers

import (
	admincontract "go_wp/internal/module/admin/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"net/http"
	"strings"
)

// 在所有模块挂载后采集。只有明确挂载后台授权的入口可以成为可授予资源。
func resourceRoutes(router *web.Router) []admincontract.ResourceRoute {
	var out []admincontract.ResourceRoute
	for _, r := range router.Routes() {
		raw, ok := router.RouteMeta(r.Method, r.Path, mw.RouteAuthzMetaKey)
		if !ok {
			continue
		}
		t, ok := raw.(mw.AuthzTarget)
		if !ok {
			continue
		}
		// 复合守卫的各个目标分别授权，不能将一个入口授予为任意单项。
		if _, multiple := router.RouteMeta(r.Method, r.Path, mw.AdditionalAuthzKey); multiple && t.Obj != "" {
			continue
		}
		if t.Obj == "" {
			t.Obj = r.Path
		}
		if t.Act == "" {
			t.Act = r.Method
		}
		out = append(out, admincontract.ResourceRoute{Path: r.Path, Method: r.Method, APIPath: t.Obj, APIMethod: t.Act,
			Navigable: r.Protocol == web.ProtocolHTMLPage && r.Method == http.MethodGet && !strings.ContainsAny(r.Path, "{*:")})
	}
	return out
}
