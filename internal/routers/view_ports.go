package routers

import (
	"context"
	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	"go_wp/internal/templates"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	jetpkg "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqscope"
)

// wireViewPorts 把渲染与后台页面需要的应用侧事实交给共享视图出口。
//
// pkg 不能 import internal：CSRF 签发、授权菜单树、Jet 请求取词都属于应用侧能力，
// 因此由这里在装配期注入，pkg/view 只持有函数值。
func wireViewPorts(router *web.Router, debug bool) {
	jetpkg.InstallRenderScope()
	// 模板 route() 的反查端口：只拿 Router.URL 这个只读函数值，不把路由表交给模板层。
	jetpkg.SetRoutePort(router.URL, debug)
	canAccess := routeAuthorizer(router, true)
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(c *web.Ctx, path, method string) *pageview.Resource {
			route, ok := router.LookupRoute(method, path)
			if !ok {
				return nil
			}
			// 复合守卫入口不单独授予。CanAccess 已核验全部目标，这里只取主目标的名称和图标。
			path = route.Pattern
			if route.Meta(mw.AdditionalAuthzKey) != nil {
				target, valid := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget)
				if !valid {
					return nil
				}
				// API 组的空目标表示按当前路由自身授权，与 resourceRoutes 的解析一致。
				if target.Obj != "" {
					path = target.Obj
				}
				if target.Act != "" {
					method = target.Act
				}
			}
			item, ok := adminctx.ResourceLabel(c, path, method)
			if !ok {
				return nil
			}
			return &pageview.Resource{Title: item.Title, TitleKey: item.TitleKey, Icon: item.Icon}
		},
		AssetVersion:     templates.StaticJSVersion,
		InteractionDebug: debug,
		CSRFToken: func(c *web.Ctx) string {
			tok, err := builtin.EnsureCSRFToken(c)
			if err != nil {
				return ""
			}
			return tok
		},
		NavTree: func(c *web.Ctx) []pageview.AdminNavNode {
			v, ok := c.Get(adminctx.NavTreeKey)
			if !ok {
				return nil
			}
			tree, ok := v.([]admincontract.MenuTreeNode)
			if !ok {
				return nil
			}
			return adminNavNodes(tree)
		},
		CanAccess: func(c *web.Ctx, path, method string) bool {
			ok, err := canAccess(c.Context(), mw.GetUserID(c), path, method)
			return err == nil && ok
		},
	})
}

// adminNavNodes 把授权菜单树投影成渲染事实（隐藏项在这里就剔除，模板不再判）。
func adminNavNodes(nodes []admincontract.MenuTreeNode) []pageview.AdminNavNode {
	out := make([]pageview.AdminNavNode, 0, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		out = append(out, pageview.AdminNavNode{
			Placeholder: n.Placeholder, ID: n.ID, Title: n.Title, TitleKey: n.TitleKey,
			Path: n.Path, Icon: n.Icon,
			Hidden:   n.IsHidden == 1,
			Children: adminNavNodes(n.Children),
		})
	}
	return out
}

// routeAuthorizer 由视图和助手共用同一路由目标解析。助手跨轮调用时始终重查授权。
func routeAuthorizer(router *web.Router, memoize bool) func(context.Context, int64, string, string) (bool, error) {
	// 只复用同一请求、同一身份和同一授权目标的视图判断。实际请求的守卫始终独立执行。
	type decision struct {
		uid          int64
		path, method string
	}
	enforce := func(_ context.Context, k decision) (bool, error) { return mw.EnforceForUser(k.uid, k.path, k.method) }
	if memoize {
		enforce = reqscope.OnceFor(enforce)
	}

	return func(ctx context.Context, uid int64, path, method string) (bool, error) {
		if uid <= 0 {
			return false, nil
		}
		// 单一来源：按当前 Router 实例的路由索引归一化到模式（覆盖动态参数路径），
		// 并直接读取该路由挂载期由 mw.Guard* 写入的授权目标元数据（无全局别名表）。
		if route, ok := router.LookupRoute(method, path); ok {
			if raw := route.Meta(mw.AdditionalAuthzKey); raw != nil {
				extras, valid := raw.(*[]mw.AuthzTarget)
				if !valid || extras == nil {
					return false, nil
				}
				for _, extra := range *extras {
					if allowed, err := enforce(ctx, decision{uid, extra.Obj, extra.Act}); err != nil || !allowed {
						return false, err
					}
				}
			}
			if target, has := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget); has && target.Obj != "" {
				path, method = target.Obj, target.Act
			} else {
				path = route.Pattern
			}
		}
		return enforce(ctx, decision{uid, path, method})
	}
}
