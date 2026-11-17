package commenthttp

import (
	"github.com/gin-gonic/gin"

	commentcontract "go_wp/internal/module/comment/contract"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupCommentRoutes 只建 Handle 并注册路由：服务由启动层构造后传入。
//
// 实体类型表、商品侧差异化规则、MCP 工具都由启动层显式交给 service / 工具注册处。
func SetupCommentRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup,
	svc commentcontract.CommentService, projects projectcontract.ProjectService) {
	if api == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/comment")

	g.GET("/list", handle.AdminList)

	g.POST("/review", pageview.HTMLFragment, handle.Review)

	SetupCommentPages(adminPages, svc, projects)
}
