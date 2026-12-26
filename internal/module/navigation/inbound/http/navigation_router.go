package navigationhttp

import (
	l10ncontract "go_wp/internal/module/l10n/contract"
	navigationenums "go_wp/internal/module/navigation/enums"
	"net/http"

	blockcontract "go_wp/internal/module/block/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationrender "go_wp/internal/module/navigation/render"
	navigationservice "go_wp/internal/module/navigation/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// NavigationDeps 是 navigation 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type NavigationDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader
	Sites    projectcontract.SiteReader

	Pages     navigationservice.PageSourceReader
	Instances presentationcontract.PresentationService
	Blocks    blockcontract.BlockService
	Entities  []navigationcontract.EntitySource

	// WritePorts 直接接收强类型同事务菜单失效写端口（无反射/类型断言包装）。
	PageStalePort         navigationcontract.PageStalePort
	PresentationStalePort navigationcontract.PresentationStalePort
	MenuStaleEnqueuePort  navigationcontract.MenuStaleEnqueuePort

	// ExtraSources 允许组合根注入跨域导航来源（例如商品），保持 navigation 不反向依赖业务模块。
	ExtraSources map[string]navigationservice.SourceKindProvider
}

// NavigationModule 是 navigation 模块的装配结果。
type NavigationModule struct {
	Service *navigationservice.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
	sites    projectcontract.SiteReader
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
	svc := navigationservice.NewService(d.Platform.DB, d.Projects)
	svc.Link(navigationservice.NavigationLinkDeps{
		Sites:    d.Sites,
		Renderer: navigationrender.Renderer{},
	})
	return &NavigationModule{
		Service:  svc,
		platform: d.Platform, projects: d.Projects, sites: d.Sites,
	}
}

// Link 接齐导航的失效派发、来源解析与写端口。
func (m *NavigationModule) Link(d NavigationDeps) error {
	if d.Blocks != nil {
		m.blocks = d.Blocks
	}
	if d.Sites != nil {
		m.sites = d.Sites
	}
	reg := navigationservice.NewSourceResolver(d.Pages, d.Entities, d.Instances, d.Blocks)
	for kind, provider := range d.ExtraSources {
		if provider != nil {
			reg.Register(kind, provider)
		}
	}
	m.Service.Link(navigationservice.NavigationLinkDeps{
		Sites:  d.Sites,
		Blocks: d.Blocks,
		Source: reg,
		WritePorts: navigationservice.NavigationWriteDeps{
			Pages:     d.PageStalePort,
			Instances: d.PresentationStalePort,
			Queue:     d.MenuStaleEnqueuePort,
		},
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
	setupNavigationOpenAPI(p.OpenAPI, m.Service)
	setupNavigationPages(p.AdminPages, m.Service, m.projects, m.sites, m.blocks, m.l10n)
}

func setupNavigationOpenAPI(api *web.Router, svc navigationcontract.NavigationService) {
	if api == nil || svc == nil {
		return
	}
	h := &navigationOpenAPIHandle{svc: svc}
	g := api.Group("/navigations")
	g.GET("", h.ListNavigations).OpenAPI(web.APIMeta{Domain: "navigation", ActingAs: []web.APITarget{{Path: "/api/navigation/list", Method: "GET"}}, Summary: "列出工程导航菜单树", Query: navigationdto.ListReq{}})
	g.POST("", h.CreateNavigation).OpenAPI(web.APIMeta{Domain: "navigation", ActingAs: []web.APITarget{{Path: "/api/navigation/create", Method: "POST"}}, Summary: "新增导航菜单项（支持 ?dryRun=true）", Req: navigationdto.CreateReq{}, SupportsDryRun: true, RequiresIdem: true})
}

// setupNavigationAPI 挂导航 API 端点；它只由 Setup 调用。
//
// 一个端点一种确定协议：普通界面是标准表单。
func setupNavigationAPI(api *web.Router, svc navigationcontract.NavigationService) {
	if api == nil || svc == nil {
		return
	}
	g := api.Group("/navigation").Scene(navigationErrScene)
	handle := NewHandle(svc, nil, nil)
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)
	g.POST("/move", handle.Move)
	g.POST("/sources", handle.CreateFromSource)
	g.JSON().GET("/get", handle.Get).OnSuccess(navigationenums.MsgDetailSuccess)
	g.JSON().GET("/list", handle.List).OnSuccess(navigationenums.MsgListSuccess)
	g.POST("/delete", handle.Delete)
	g.POST("/delete-bulk", handle.DeleteBulk)
}

// setupNavigationPages 挂导航后台页面组；它只由 Setup 调用。
func setupNavigationPages(adminPages *web.Router, navigations navigationcontract.NavigationService,
	projects projectcontract.ProjectLister, sites projectcontract.SiteReader, blocks blockcontract.BlockService,
	l10nEditor l10ncontract.EditReader) {
	if adminPages == nil {
		return
	}
	adminPages = adminPages.Scene(navigationErrScene)
	pageHandle := NewHandle(navigations, projects, blocks)
	pageHandle.sites = sites
	pageHandle.l10n = l10nEditor
	adminPages.GET("/navigations",
		mw.PageAuthz("/api/navigation/list"),
		pageHandle.NavigationsPage).Name("admin.navigation.navigations")

	adminPages.GET("/navigations/new",
		mw.CasbinMiddlewareForPathAs("/api/navigation/create", http.MethodPost),
		pageHandle.NavigationNewPage).Name("admin.navigation.navigationsNew")

	adminPages.GET("/navigations/edit",
		mw.CasbinMiddlewareForPathAs("/api/navigation/update", http.MethodPost),
		pageHandle.NavigationEditPage).Name("admin.navigation.navigationsEdit")

	// 这三个是抽屉内的局部写：失败只进宿主声明的错误区（HTML 片段），
	// 不整页跳转、不返回 JSON，状态码保留真实语义。
	adminPages.SuccessFragment().POST("/navigations/panel",
		mw.CasbinMiddlewareForPath("/api/navigation/update"), pageHandle.PanelSet).OnSuccess(navigationenums.ActionDone, "操作已完成").Name("admin.navigation.navigationsPanel")

	adminPages.Fragment().POST("/navigations/panel/create",
		mw.CasbinMiddlewareForPath("/api/block/create"), pageHandle.PanelCreate).Name("admin.navigation.navigationsPanelCreate")

	adminPages.SuccessFragment().POST("/navigations/update",
		mw.CasbinMiddlewareForPath("/api/navigation/update"), pageHandle.NavigationUpdate).OnSuccess(navigationenums.ActionDone, "操作已完成").Name("admin.navigation.navigationsUpdate")

}
