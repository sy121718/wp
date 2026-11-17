package masterdatahttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataservice "go_wp/internal/module/masterdata/service"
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

// MasterDataConfig 是 masterdata 模块构造自身所需的依赖。
type MasterDataConfig struct {
	DB       *gorm.DB
	Projects projectcontract.ProjectService
}

// MasterDataModule 是 masterdata 模块的装配结果。
type MasterDataModule struct {
	Service *masterdataservice.Service

	projects projectcontract.ProjectService
}

// NewMasterDataModule 构造 masterdata 服务。
func NewMasterDataModule(c MasterDataConfig) *MasterDataModule {
	return &MasterDataModule{
		Service:  masterdataservice.NewService(c.DB, c.Projects),
		projects: c.Projects,
	}
}

// Setup 挂载 masterdata 的 API 与后台页面。
func (m *MasterDataModule) Setup(api *mw.RouteGroup, adminPages *gin.RouterGroup) {
	SetupMasterDataRoutes(api, adminPages, m.Service, m.projects)
}
