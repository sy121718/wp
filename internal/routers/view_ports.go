package routers

import (
	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/adminctx"
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	pageview "go_wp/pkg/view"
	jetpkg "go_wp/pkg/view/jet"
)

// wireViewPorts 把渲染与后台页面需要的应用侧事实交给共享视图出口。
//
// pkg 不能 import internal：CSRF 签发、授权菜单树、Jet 请求取词都属于应用侧能力，
// 因此由这里在装配期注入，pkg/view 只持有函数值。
func wireViewPorts() {
	jetpkg.InstallRenderScope()
	pageview.SetAdminPort(pageview.AdminPort{
		CSRFToken: func(c *gin.Context) string {
			tok, err := builtin.EnsureCSRFToken(c)
			if err != nil {
				return ""
			}
			return tok
		},
		NavTree: func(c *gin.Context) []pageview.AdminNavNode {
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
	})
}

// adminNavNodes 把授权菜单树投影成渲染事实（隐藏项在这里就剔除，模板不再判）。
func adminNavNodes(nodes []admincontract.MenuTreeNode) []pageview.AdminNavNode {
	out := make([]pageview.AdminNavNode, 0, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		out = append(out, pageview.AdminNavNode{
			ID: n.ID, Title: n.Title, TitleKey: n.TitleKey,
			Path: n.Path, Icon: n.Icon,
			Hidden:   n.IsHidden == 1,
			Children: adminNavNodes(n.Children),
		})
	}
	return out
}
