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
	// 仅限代调的入口按真实后台目标授权，不能作为单独的授权项。
	delegated := make(map[web.APITarget]bool)
	for _, r := range router.APIEntries() {
		if r.Meta.ActingAsOnly {
			delegated[web.APITarget{Method: r.Method, Path: r.Pattern}] = true
		}
	}
	var out []admincontract.ResourceRoute
	for _, r := range router.Routes() {
		if delegated[web.APITarget{Method: r.Method, Path: r.Path}] {
			continue
		}
		raw, ok := router.RouteMeta(r.Method, r.Path, mw.RouteAuthzMetaKey)
		if !ok {
			continue
		}
		t, ok := raw.(mw.AuthzTarget)
		if !ok {
			continue
		}
		if t.Obj == "" {
			t.Obj = r.Path
		}
		if t.Act == "" {
			t.Act = r.Method
		}
		navigable := r.Protocol == web.ProtocolHTMLPage && r.Method == http.MethodGet && !strings.ContainsAny(r.Path, "{*:")
		// 复合入口仅登记以自身为主权限的固定页面。代理入口仍由各目标分别授权。
		// 导航与实际请求都会校验全部附加权限，单独授予页面读取不能绕过它们。
		if _, multiple := router.RouteMeta(r.Method, r.Path, mw.AdditionalAuthzKey); multiple &&
			(!navigable || t.Obj != r.Path || t.Act != r.Method) {
			continue
		}
		out = append(out, admincontract.ResourceRoute{Path: r.Path, Method: r.Method, APIPath: t.Obj, APIMethod: t.Act, Navigable: navigable})
	}
	return out
}
