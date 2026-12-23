package adminctx

import (
	admincontract "go_wp/internal/module/admin/contract"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

const NavTreeKey = view.NavTreeKey

// Navigation 只为后台完整页面准备当前用户可见的资源，片段直接使用 canAccess。
func Navigation(authz admincontract.AuthzContextService) web.Middleware {
	return func(c *web.Ctx) {
		if uid := mw.GetUserID(c); uid > 0 && authz != nil && c.Protocol == web.ProtocolHTMLPage {
			tree, err := authz.BuildAuthorizedTree(c.Request().Context(), func(path, method string) bool { return view.CanAccess(c, path, method) })
			if err != nil {
				logger.Scene("dashboard").With("userId", uid).Error(err, "导航树构建失败，本页侧栏为空")
			} else {
				c.Set(NavTreeKey, tree)
			}
		}
		c.Next()
	}
}
