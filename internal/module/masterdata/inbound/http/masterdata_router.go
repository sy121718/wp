package masterdatahttp

import (
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdatamodel "go_wp/internal/module/masterdata/model"
	masterdataservice "go_wp/internal/module/masterdata/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[masterdatacontract.MasterDataService](masterdatacontract.CapMasterDataService, SetupMasterDataRoutes)
}

// SetupMasterDataRoutes 是主数据模块唯一入口：取依赖、构造服务、挂后台 API 与页面组、
// 交出主数据能力。
//
// 主数据只依赖工程（构造型），没有跨模块注入点，也没有 MCP 工具。
func SetupMasterDataRoutes(caps *wiring.Caps) masterdatacontract.MasterDataService {
	db := wiring.DB(caps)
	project := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc := masterdataservice.NewService(masterdatamodel.NewModel(db), project)
	handle := NewHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/masterdata")

	g.GET("/change/list", handle.ListChanges)
	g.GET("/change/count", handle.CountChanges)
	g.GET("/change/entities", handle.ListEntities)
	g.GET("/change/entity", handle.EntityTimeline)

	SetupMasterDataPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc, project)

	caps.Provide(masterdatacontract.CapMasterDataService, svc)
	return svc
}
