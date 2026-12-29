package masterdatahttp

import (
	masterdataenums "go_wp/internal/module/masterdata/enums"
	masterdataservice "go_wp/internal/module/masterdata/service"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// MasterDataDeps 是 masterdata 模块构造与挂载所需的依赖。
type MasterDataDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader
}

// MasterDataModule 是 masterdata 模块的装配结果。
type MasterDataModule struct {
	Service *masterdataservice.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
}

// NewMasterDataModule 构造 masterdata 服务。
func NewMasterDataModule(d MasterDataDeps) *MasterDataModule {
	return &MasterDataModule{
		Service:  masterdataservice.NewService(d.Platform.DB, d.Projects),
		platform: d.Platform, projects: d.Projects,
	}
}

// Setup 是 masterdata 模块唯一入口：API 与后台页面都在这里一次挂完。
//
// 主数据只依赖工程（构造型），没有跨模块注入点，也没有 MCP 工具与后台任务。
func (m *MasterDataModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupMasterDataRoutes(p.API, p.AdminPages, m.Service, m.projects)
}

// setupMasterDataRoutes 只建 Handle 并注册路由：服务由模块入口构造后传入。
func setupMasterDataRoutes(api *web.Router, adminPages *web.Router,
	svc *masterdataservice.Service, project projectcontract.ProjectLister) {
	if api == nil {
		return
	}
	handle := NewHandle(svc, project)

	g := api.Group("/masterdata").Scene(masterDataErrScene).JSON()

	g.GET("/change/list", handle.ListChanges).OnSuccess(masterdataenums.MsgListSuccess)
	g.GET("/change/count", handle.CountChanges).OnSuccess(masterdataenums.MsgListSuccess)
	g.GET("/change/entities", handle.ListEntities).OnSuccess(masterdataenums.MsgListSuccess)
	g.GET("/change/entity", handle.EntityTimeline).OnSuccess(masterdataenums.MsgListSuccess)

	setupMasterDataPages(adminPages, svc, project)
}

// setupMasterDataPages 挂载主数据后台页面；它只由 setupMasterDataRoutes 调用。
func setupMasterDataPages(pages *web.Router, svc *masterdataservice.Service,
	project projectcontract.ProjectLister) {
	if pages == nil {
		return
	}
	handle := NewHandle(svc, project)

	pages.Scene(masterDataErrScene).GET("/masterdata/changes",
		mw.PageAuthz("/api/masterdata/change/list"),
		handle.MasterDataChangesPage).Name("admin.masterdata.changes")
	mw.GuardFragment(pages.Scene(masterDataErrScene).GET("/masterdata/changes/timeline",
		handle.EntityTimeline).Fragment().Name("admin.masterdata.timeline"), "/api/masterdata/change/entity")
}

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name:       "masterdata",
		Tables:     []string{"master_data_changes", "master_data_changes_default"},
		I18nShards: []string{"masterdata"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *MasterDataModule) ModuleManifest() modulekit.Manifest { return Manifest() }
