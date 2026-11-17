package membershiphttp

import (
	"github.com/gin-gonic/gin"

	membershipcontract "go_wp/internal/module/membership/contract"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupMembershipRoutes 只建 Handle 并注册路由：服务由启动层构造后传入。
//
// 消费额来源（订单模块）是构造型依赖、日结循环由启动层统一登记、MCP 工具由启动层注册。
func SetupMembershipRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup,
	member membershipcontract.MembershipService, projects projectcontract.ProjectService) {
	if api == nil {
		return
	}
	handle := NewHandle(member)

	g := api.Group("/membership")

	g.GET("/tier/list", handle.ListTiers)
	g.GET("/tier/get", handle.GetTier)
	g.POST("/tier/create", pageview.HTMLFragment, handle.CreateTier)
	g.POST("/tier/update", pageview.HTMLFragment, handle.UpdateTier)
	g.POST("/tier/delete", pageview.HTMLFragment, handle.DeleteTier)
	g.POST("/entitlement/save", pageview.HTMLFragment, handle.SaveEntitlements)

	g.GET("/assign/list", handle.ListAssignments)
	g.POST("/assign/set", pageview.HTMLFragment, handle.AssignSet)
	g.POST("/assign/unlock", pageview.HTMLFragment, handle.AssignUnlock)

	g.GET("/resolve", handle.Resolve)

	g.POST("/recalc", pageview.HTMLFragment, handle.Recalc)

	SetupMembershipPages(adminPages, member, projects)
}
