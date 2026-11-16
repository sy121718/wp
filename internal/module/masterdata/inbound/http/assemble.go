package masterdatahttp

import (
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是主数据模块的装配入口：构造服务、挂 API 与后台页面组，交出主数据能力。
//
// 主数据只依赖工程（构造型），没有跨模块注入点，也没有 MCP 工具。
func Assemble(caps *wiring.Caps) {
	project := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc := SetupMasterDataRoutes(wiring.AuthorizedAPI(caps), wiring.AdminPages(caps), wiring.DB(caps), project)

	caps.Provide(masterdatacontract.CapMasterDataService, svc)
}
