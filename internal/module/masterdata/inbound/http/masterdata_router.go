package masterdatahttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataservice "go_wp/internal/module/masterdata/service"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// MasterDataProjectPort 是主数据模块所需的最小工程端口（构造校验 + 页面选择器）。
type MasterDataProjectPort interface {
	projectcontract.ProjectResolver
	projectcontract.ProjectLister
}

// MasterDataConfig 是 masterdata 模块构造自身所需的依赖。
type MasterDataConfig struct {
	DB       *gorm.DB
	Projects MasterDataProjectPort
}

// MasterDataModule 是 masterdata 模块的装配结果。
type MasterDataModule struct {
	Service *masterdataservice.Service

	projects projectcontract.ProjectLister
}

// NewMasterDataModule 构造 masterdata 服务。
func NewMasterDataModule(c MasterDataConfig) *MasterDataModule {
	return &MasterDataModule{
		Service:  masterdataservice.NewService(c.DB, c.Projects),
		projects: c.Projects,
	}
}

// Setup 是 masterdata 模块唯一入口：API 与后台页面都在这里一次挂完。
//
// 主数据只依赖工程（构造型），没有跨模块注入点，也没有 MCP 工具与后台任务。
func (m *MasterDataModule) Setup(p *platform.Platform) {
	if p == nil || m == nil || m.Service == nil {
		return
	}
	setupMasterDataRoutes(p.API, p.AdminPages, m.Service, m.projects)
}

// setupMasterDataRoutes 只建 Handle 并注册路由：服务由模块入口构造后传入。
func setupMasterDataRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup,
	svc masterdatacontract.MasterDataService, project projectcontract.ProjectLister) {
	if api == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/masterdata")

	g.GET("/change/list", handle.ListChanges)
	g.GET("/change/count", handle.CountChanges)
	g.GET("/change/entities", handle.ListEntities)
	g.GET("/change/entity", handle.EntityTimeline)

	setupMasterDataPages(adminPages, svc, project)
}

// setupMasterDataPages 挂载主数据后台页面；它只由 setupMasterDataRoutes 调用。
func setupMasterDataPages(pages *gin.RouterGroup, svc masterdatacontract.MasterDataService,
	project projectcontract.ProjectLister) {
	if pages == nil {
		return
	}
	changePages := NewMasterDataChangePageHandle(svc, project)

	pages.GET("/masterdata/changes",
		mw.PageAuthz("/api/masterdata/change/list"),
		changePages.MasterDataChangesPage)
}
