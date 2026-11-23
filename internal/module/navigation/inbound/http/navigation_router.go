package navigationhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	buildcontract "go_wp/internal/module/build/contract"
	contentcontract "go_wp/internal/module/content/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationmcp "go_wp/internal/module/navigation/inbound/mcp"
	navsource "go_wp/internal/module/navigation/outbound/source"
	navigationservice "go_wp/internal/module/navigation/service"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/pipeline"
	"go_wp/pkg/i18n"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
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

// NavigationConfig 是 navigation 模块构造自身所需的依赖。
type NavigationConfig struct {
	DB       *gorm.DB
	Projects projectcontract.ProjectService
}

// NavigationModule 是 navigation 模块的装配结果。
type NavigationModule struct {
	Service *navigationservice.Service

	db       *gorm.DB
	projects projectcontract.ProjectService
	writer   navigationcontract.TranslationWriteService
}

// NewNavigationModule 构造 navigation 服务。
func NewNavigationModule(c NavigationConfig) *NavigationModule {
	return &NavigationModule{
		Service:  navigationservice.NewService(c.DB, c.Projects),
		db:       c.DB,
		projects: c.Projects,
	}
}

// NavigationLinkDeps 是 navigation 模块的晚接依赖。
type NavigationLinkDeps struct {
	Fanout    *publish.Fanout
	Pages     pagecontract.PageService
	Instances presentationcontract.PresentationService
	Blocks    blockcontract.BlockService
	Contents  contentcontract.ContentService
	Builds    buildcontract.BuildService
}

// Link 接齐导航的失效派发、来源解析、写端口与译文写服务。
func (m *NavigationModule) Link(d NavigationLinkDeps) error {
	m.Service.Link(navigationservice.NavigationLinkDeps{
		StaleMenu:  pipeline.NewMenuStaleAdapter(d.Fanout),
		Source:     navsource.New(d.Pages, d.Contents, d.Instances, d.Blocks),
		WritePorts: navigationservice.NewWriteDepsFromServices(d.Pages, d.Instances, d.Builds),
	})
	writer, err := m.Service.NewTranslationWriterFor(navigationservice.TranslationWriterWiring{
		Pages:     d.Pages,
		Instances: d.Instances,
		Queue:     d.Builds,
		Content:   i18n.NewContentWriter(m.db),
	})
	if err != nil {
		return err
	}
	m.writer = writer
	return nil
}

// NavigationSetupDeps 是挂载 navigation 入口时需要的平台句柄。
type NavigationSetupDeps struct {
	*platform.Platform

	Blocks blockcontract.BlockService
}

// Setup 是 navigation 模块唯一入口：API、后台页面与工具都从这里挂。
func (m *NavigationModule) Setup(d NavigationSetupDeps) {
	setupNavigationAPI(d.API, m.Service, m.writer)
	setupNavigationPages(d.AdminPages, m.Service, m.projects, d.Blocks)
	if d.Tools != nil {
		m.RegisterTools(d.Tools)
	}
}

// setupNavigationAPI 挂导航 API 端点；它只由 Setup 调用。
//
// 一个端点一种确定协议：普通界面是标准表单，译文行是明确的 JSON 对象。
func setupNavigationAPI(api *mw.RouteGroup, svc navigationcontract.NavigationService,
	writerSvc navigationcontract.TranslationWriteService) {
	if api == nil || svc == nil {
		return
	}
	g := api.Group("/navigation")
	handle := NewHandle(svc, writerSvc)
	g.POST("/create", pageview.HTMLFragment, handle.Create)
	g.POST("/update", pageview.HTMLFragment, handle.Update)
	g.POST("/move", pageview.HTMLFragment, handle.Move)
	g.POST("/sources", pageview.HTMLFragment, handle.CreateFromSource)
	g.POST("/translations", pageview.HTMLFragment, handle.UpdateTranslations)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", pageview.HTMLFragment, handle.Delete)
	g.POST("/delete-bulk", pageview.HTMLFragment, handle.DeleteBulk)
}

// setupNavigationPages 挂导航后台页面组；它只由 Setup 调用。
func setupNavigationPages(adminPages *gin.RouterGroup, navigations navigationcontract.NavigationService,
	projects projectcontract.ProjectService, blocks blockcontract.BlockService) {
	if adminPages == nil {
		return
	}
	pageHandle := NewNavigationPageHandle(navigations, projects, blocks)
	adminPages.GET("/navigations",
		mw.PageAuthz("/api/navigation/list"),
		pageHandle.NavigationsPage)

	adminPages.GET("/navigations/new",
		builtin.CasbinMiddlewareForPathAs("/api/navigation/create", http.MethodPost),
		pageHandle.NavigationNewPage)

	adminPages.GET("/navigations/edit",
		builtin.CasbinMiddlewareForPathAs("/api/navigation/update", http.MethodPost),
		pageHandle.NavigationEditPage)

	// 这三个是抽屉内的局部写：失败只进宿主声明的错误区（HTML 片段），
	// 不整页跳转、不返回 JSON，状态码保留真实语义。
	adminPages.POST("/navigations/panel",
		builtin.CasbinMiddlewareForPath("/api/navigation/update"), pageview.HTMLFragment, pageHandle.PanelSet)

	adminPages.POST("/navigations/panel/create",
		builtin.CasbinMiddlewareForPath("/api/block/create"), pageview.HTMLFragment, pageHandle.PanelCreate)

	adminPages.POST("/navigations/update",
		builtin.CasbinMiddlewareForPath("/api/navigation/update"), pageview.HTMLFragment, pageHandle.NavigationUpdate)

	writer, _ := i18n.NewContentWriterDefault()
	translations := NewNavigationTranslationHandle(navigations, projects, writer)

	adminPages.GET("/navigations/translations",
		mw.PageAuthz("/api/navigation/list"),
		translations.NavigationTranslations)
}

// RegisterTools 把 navigation 的 MCP 工具注册到应用工具表。
func (m *NavigationModule) RegisterTools(reg *mcp.Registry) {
	RegisterNavigationTools(reg, m.Service)
}
