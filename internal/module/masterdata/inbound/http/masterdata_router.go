package masterdatahttp

import (
	"github.com/gin-gonic/gin"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
)

// SetupMasterDataRoutes 只建 Handle 并注册路由：服务由启动层构造后传入。
//
// 主数据只依赖工程（构造型），没有跨模块注入点，也没有 MCP 工具与后台任务。
func SetupMasterDataRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup,
	svc masterdatacontract.MasterDataService, project projectcontract.ProjectService) {
	if api == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/masterdata")

	g.GET("/change/list", handle.ListChanges)
	g.GET("/change/count", handle.CountChanges)
	g.GET("/change/entities", handle.ListEntities)
	g.GET("/change/entity", handle.EntityTimeline)

	SetupMasterDataPages(adminPages, svc, project)
}
