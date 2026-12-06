package navigationhttp

import (
	l10ncontract "go_wp/internal/module/l10n/contract"
	"net/http"

	"go_wp/internal/builder/publish"
	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	buildcontract "go_wp/internal/module/build/contract"
	contentcontract "go_wp/internal/module/content/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationmcp "go_wp/internal/module/navigation/inbound/mcp"
	navsource "go_wp/internal/module/navigation/outbound/source"
	navigationservice "go_wp/internal/module/navigation/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// RegisterNavigationTools 注册导航工具（读 + 写）。
func RegisterNavigationTools(tools *mcp.Registry, svc navigationcontract.NavigationService) {
	if tools == nil || svc == nil {
		return
	}
	navTools, err := navigationmcp.Tools(svc, svc)
	if err != nil {
		panic("导航工具装配失败：" + err.Error())
	}
	if err := tools.RegisterAll(navTools...); err != nil {
		panic("导航工具注册失败：" + err.Error())
	}
}

// NavigationDeps 是 navigation 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type NavigationDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Fanout    *publish.Fanout
	Pages     navsource.PageSourceReader
	Instances presentationcontract.PresentationService
	Blocks    blockcontract.BlockService
	Contents  contentcontract.ContentService
	Builds    buildcontract.BuildService
}

// NavigationModule 是 navigation 模块的装配结果。
type NavigationModule struct {
	Service *navigationservice.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
	blocks   blockcontract.BlockService

	// l10n 是编辑页的本地化读口（组合根注入）。
	l10n l10ncontract.EditReader
}

// SetEditReader 接编辑页的本地化读口；由组合根在依赖就位后注入。
func (m *NavigationModule) SetEditReader(r l10ncontract.EditReader) {
	if m == nil {
		return
	}
	m.l10n = r
}

// NewNavigationModule 构造 navigation 服务。
func NewNavigationModule(d NavigationDeps) *NavigationModule {
	return &NavigationModule{
		Service:  navigationservice.NewService(d.Platform.DB, d.Projects),
		platform: d.Platform, projects: d.Projects,
	}
}

// Link 接齐导航的失效派发、来源解析与写端口。
func (m *NavigationModule) Link(d NavigationDeps) error {
	if d.Blocks != nil {
		m.blocks = d.Blocks
	}
	m.Service.Link(navigationservice.NavigationLinkDeps{
		StaleMenu:  pipeline.NewMenuStaleAdapter(d.Fanout),
		Source:     navsource.New(d.Pages, d.Contents, d.Instances, d.Blocks),
		WritePorts: navigationservice.NewWriteDepsFromServices(d.Pages, d.Instances, d.Builds),
	})
	return nil
}

// Setup 是 navigation 模块唯一入口：API、后台页面与工具都从这里挂。
func (m *NavigationModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupNavigationAPI(p.API, m.Service)
	setupNavigationPages(p.AdminPages, m.Service, m.projects, m.blocks, m.l10n)
	if p.Tools != nil {
		m.RegisterTools(p.Tools)
	}
}

// setupNavigationAPI 挂导航 API 端点；它只由 Setup 调用。
//
// 一个端点一种确定协议：普通界面是标准表单。
func setupNavigationAPI(api *mw.RouteGroup, svc navigationcontract.NavigationService) {
	if api == nil || svc == nil {
		return
	}
	g := api.Group("/navigation")
	handle := NewHandle(svc)
	g.POST("/create", pageview.HTMLFragment, handle.Create)
	g.POST("/update", pageview.HTMLFragment, handle.Update)
	g.POST("/move", pageview.HTMLFragment, handle.Move)
	g.POST("/sources", pageview.HTMLFragment, handle.CreateFromSource)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", pageview.HTMLFragment, handle.Delete)
	g.POST("/delete-bulk", pageview.HTMLFragment, handle.DeleteBulk)
}

// setupNavigationPages 挂导航后台页面组；它只由 Setup 调用。
func setupNavigationPages(adminPages *web.Router, navigations navigationcontract.NavigationService,
	projects projectcontract.ProjectLister, blocks blockcontract.BlockService,
	l10nEditor l10ncontract.EditReader) {
	if adminPages == nil {
		return
	}
	pageHandle := NewNavigationPageHandle(navigations, projects, blocks)
	pageHandle.l10n = l10nEditor
	adminPages.GET("/navigations",
		mw.PageAuthz("/api/navigation/list"),
		pageHandle.NavigationsPage).Name("admin.navigation.navigations")

	adminPages.GET("/navigations/new",
		builtin.CasbinMiddlewareForPathAs("/api/navigation/create", http.MethodPost),
		pageHandle.NavigationNewPage).Name("admin.navigation.navigationsNew")

	adminPages.GET("/navigations/edit",
		builtin.CasbinMiddlewareForPathAs("/api/navigation/update", http.MethodPost),
		pageHandle.NavigationEditPage).Name("admin.navigation.navigationsEdit")

	// 这三个是抽屉内的局部写：失败只进宿主声明的错误区（HTML 片段），
	// 不整页跳转、不返回 JSON，状态码保留真实语义。
	adminPages.POST("/navigations/panel",
		builtin.CasbinMiddlewareForPath("/api/navigation/update"), pageview.HTMLFragment, pageHandle.PanelSet).Name("admin.navigation.navigationsPanel")

	adminPages.POST("/navigations/panel/create",
		builtin.CasbinMiddlewareForPath("/api/block/create"), pageview.HTMLFragment, pageHandle.PanelCreate).Name("admin.navigation.navigationsPanelCreate")

	adminPages.POST("/navigations/update",
		builtin.CasbinMiddlewareForPath("/api/navigation/update"), pageview.HTMLFragment, pageHandle.NavigationUpdate).Name("admin.navigation.navigationsUpdate")

}

// RegisterTools 把 navigation 的 MCP 工具注册到应用工具表。
func (m *NavigationModule) RegisterTools(reg *mcp.Registry) {
	RegisterNavigationTools(reg, m.Service)
}
