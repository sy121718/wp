package navigationhttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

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
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
)

// SetupNavigationRoutes 挂导航端点：服务由应用启动层构造（库表与工程都在构造函数
// 里给齐），失效派发、来源解析、写端口与译文写服务同样在启动层显式注入。
func SetupNavigationRoutes(api *mw.RouteGroup, svc navigationcontract.NavigationService,
	writerSvc navigationcontract.TranslationWriteService) {
	if api == nil || svc == nil {
		return
	}
	RegisterNavigationRoutes(api.Group("/navigation"), NewHandle(svc, writerSvc))
}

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

// RegisterNavigationRoutes 把导航端点挂到给定的路由组上：一个端点一种确定协议，
// 普通界面是标准表单，译文行是明确的 JSON 对象。装配入口与集成测试共用这一段。
func RegisterNavigationRoutes(g *mw.RouteGroup, handle *Handle) {
	if g == nil || handle == nil {
		panic("导航路由注册缺少路由组或入口句柄（装配缺陷）")
	}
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
	m.Service.SetMenuStaleDispatcher(pipeline.NewMenuStaleAdapter(d.Fanout))
	m.Service.SetSourceResolver(navsource.New(d.Pages, d.Contents, d.Instances, d.Blocks))
	m.Service.SetWritePorts(navigationservice.NewWriteDepsFromServices(d.Pages, d.Instances, d.Builds))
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
	API        *mw.RouteGroup
	Registry   *mw.Registry
	AdminPages *gin.RouterGroup
	Blocks     blockcontract.BlockService
}

// Setup 挂载 navigation 的 API 与后台页面。
func (m *NavigationModule) Setup(d NavigationSetupDeps) {
	SetupNavigationRoutes(d.API, m.Service, m.writer)
	SetupNavigationPages(d.Registry, d.AdminPages, m.Service, m.projects, d.Blocks)
}

// RegisterTools 把 navigation 的 MCP 工具注册到应用工具表。
func (m *NavigationModule) RegisterTools(reg *mcp.Registry) {
	RegisterNavigationTools(reg, m.Service)
}
