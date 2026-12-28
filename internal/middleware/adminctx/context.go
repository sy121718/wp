package adminctx

import (
	admincontract "go_wp/internal/module/admin/contract"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"sync"
)

const NavTreeKey = view.NavTreeKey

// Navigation 为整页与片段按需提供资源名称，仅整页加载导航树。
func Navigation(authz admincontract.NavigationService) web.Middleware {
	return func(c *web.Ctx) {
		if c.Protocol != web.ProtocolHTMLPage && c.Protocol != web.ProtocolHTMLFragment {
			c.Next()
			return
		}
		if uid := mw.GetUserID(c); uid > 0 && authz != nil {
			load := sync.OnceValues(func() (map[admincontract.ResourceKey]admincontract.ResourceLabel, error) {
				labels, err := authz.ResourceLabels(c.Context())
				if err != nil {
					logger.Scene("dashboard").With("userId", uid).Error(err, "读取资源名称失败")
				}
				return labels, err
			})
			c.Set(resourceLabelsKey, load)
			if c.Protocol != web.ProtocolHTMLPage {
				c.Next()
				return
			}

			tree, err := authz.BuildAuthorizedTree(c.Context(), func(path, method string) bool { return view.CanAccess(c, path, method) })
			if err != nil {
				logger.Scene("dashboard").With("userId", uid).Error(err, "导航树构建失败，本页侧栏为空")
			} else {
				c.Set(NavTreeKey, tree)
			}
		}
		c.Next()
	}
}

const resourceLabelsKey = "admin.resourceLabels"

// ResourceLabel 仅在模板确实请求资源展示数据时加载，片段不构建侧栏。
func ResourceLabel(c *web.Ctx, path, method string) (admincontract.ResourceLabel, bool) {
	raw, _ := c.Get(resourceLabelsKey)
	load, ok := raw.(func() (map[admincontract.ResourceKey]admincontract.ResourceLabel, error))
	if !ok {
		return admincontract.ResourceLabel{}, false
	}
	labels, err := load()
	item, ok := labels[admincontract.ResourceKey{Path: path, Method: method}]
	return item, ok && err == nil
}
