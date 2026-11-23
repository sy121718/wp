package pagehttp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	artifactcontract "go_wp/internal/module/artifact/contract"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	mediacontract "go_wp/internal/module/media/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	pagecontract "go_wp/internal/module/page/contract"
	pagemcp "go_wp/internal/module/page/inbound/mcp"
	pagetasks "go_wp/internal/module/page/inbound/tasks"
	pageservice "go_wp/internal/module/page/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/internal/pipeline"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
	pageview "go_wp/pkg/view"
)

// setupPageRoutes 是 page 模块唯一的公开路由装配入口，只由 Setup 调用：
// 页面服务与两个后台页组都由启动层交出，模板选择与渲染交给各领域处理器。
func setupPageRoutes(api *mw.RouteGroup, adminPages, workbenchPages *gin.RouterGroup,
	svc *pageservice.Service, projects projectcontract.ProjectService,
	blocks blockcontract.BlockService) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)
	// 蓝图选项由页面服务自己解析；后台句柄不收蓝图读口，保持既有页面形态。
	adminHandle := NewPagesAdminHandle(svc, projects, blocks, nil)

	g := api.Group("/page", builtin.SessionAuthMiddleware())

	g.POST("/create", handle.Create)
	g.GET("/list", handle.List)
	g.GET("/detail", handle.Detail)
	g.POST("/draft/save", handle.SaveDraft)
	// 译文保存是 JSON 写出口：写基座只对接 /api/ 端点（data-write-url 的契约）。
	g.POST("/translations/save", pageview.HTMLFragment, adminHandle.SavePageTranslations)
	g.GET("/revision/list", handle.ListRevisions)
	g.POST("/build", handle.Build)
	g.POST("/publish", handle.Publish)
	g.POST("/rollback", handle.Rollback)
	g.POST("/url/update", handle.UpdateURL)
	g.POST("/delete", handle.Delete)

	g.POST("/artifact/rebuild", handle.RebuildArtifact)
	g.GET("/publication/audit", handle.AuditPublication)

	g.GET("/seo/patrol", handle.SEOPatrol)

	g.POST("/artifact/gc", handle.GarbageCollectArtifacts)

	if adminPages != nil {
		adminPages.GET("/pages", mw.PageAuthz("/api/page/list"), adminHandle.PagesList)

		adminPages.GET("/pages/new",
			builtin.CasbinMiddlewareForPathAs("/api/page/create", http.MethodPost),
			adminHandle.PageNewPage)

		adminPages.GET("/pages/detail", mw.PageAuthz("/api/page/detail"), adminHandle.PageDetailPage)

		adminPages.GET("/pages/stale", mw.PageAuthz("/api/page/list"), adminHandle.PagesStalePage)

		adminPages.GET("/projects/new",
			builtin.CasbinMiddlewareForPathAs("/api/project/create", http.MethodPost),
			adminHandle.ProjectNewPage)

		adminPages.POST("/pages/create", builtin.CasbinMiddlewareForPath("/api/page/create"), pageview.HTMLFragment, adminHandle.CreatePage)

		adminPages.POST("/pages/delete", builtin.CasbinMiddlewareForPath("/api/page/delete"), pageview.HTMLFragment, adminHandle.DeletePage)

		adminPages.POST("/pages/bulk-delete", builtin.CasbinMiddlewareForPath("/api/page/delete"), pageview.HTMLFragment, adminHandle.PagesBulkDelete)

		adminPages.POST("/projects/create", builtin.CasbinMiddlewareForPath("/api/project/create"), pageview.HTMLFragment, adminHandle.CreateProject)

		if workbenchPages != nil {
			workbenchPages.POST("/workbench/history", pageview.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/page/draft/save"),
				adminHandle.HistoryPanel)

			workbenchPages.POST("/workbench/history/restore", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), adminHandle.HistoryRestore)
		}

		adminPages.POST("/page-langs/exclude", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.PageLangExclude)

		adminPages.POST("/page-langs/restore", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.PageLangRestore)

		adminPages.POST("/page-langs/republish", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.PageLangRepublish)

		adminPages.GET("/pages/translations", mw.PageAuthz("/api/page/list"), adminHandle.PageTranslations)

		adminPages.GET("/page-translation-misses", builtin.CasbinMiddlewareForPath("/api/page/list"),
			adminHandle.TranslationMissesPage)

		adminPages.POST("/page-translation-misses/cancel", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.TranslationMissCancel)

		adminPages.GET("/page-redirects", mw.PageAuthz("/api/page/redirect"), handle.RedirectPage)

		adminPages.GET("/page-redirects/new",
			mw.PageAuthzAs("/api/page/redirect/create", "POST"),
			handle.RedirectNewPage)

		adminPages.POST("/page-redirects/create",
			builtin.CasbinMiddlewareForPath("/api/page/redirect/create"),
			pageview.HTMLFragment, handle.RedirectCreatePage)

		g.POST("/redirect/create", pageview.HTMLFragment, handle.RedirectCreate)
		g.POST("/redirect/delete", pageview.HTMLFragment, handle.RedirectDelete)
		g.POST("/redirect/merge", pageview.HTMLFragment, handle.RedirectMerge)

		adminPages.POST("/page-redirects/bulk-delete", builtin.CasbinMiddlewareForPath("/api/page/redirect/delete"), pageview.HTMLFragment, handle.RedirectBulkDelete)
	}
}

// MCPTools 交出页面模块的只读与写工具清单：注册动作归启动层（工具注册表由它持有）。
func MCPTools(svc *pageservice.Service) (tools []mcp.Tool, err error) {
	if svc == nil {
		return nil, nil
	}
	readTools, err := pagemcp.Tools(svc)
	if err != nil {
		return nil, err
	}
	writeTools, err := pagemcp.WriteTools(svc)
	if err != nil {
		return nil, err
	}
	return append(readTools, writeTools...), nil
}

// RegisterPageBacklog 把页面的待收敛回执观测交给 /readyz；没有实现就只留一条告警。
func RegisterPageBacklog(svc *pageservice.Service, backlog *readyz.Registry) {
	if svc == nil || backlog == nil {
		return
	}
	if observed, ok := any(svc).(readyz.Backlog); ok {
		backlog.Register("page", observed)
		return
	}
	logger.Scene("readyz").Warn("页面模块未实现待收敛回执观测（PendingReceiptBacklog）：/readyz 不列出页面待收敛回执")
}

// RegisterPageFanout 把页面登记为发布依赖来源与重建执行体。
func RegisterPageFanout(svc *pageservice.Service, fanout *publish.Fanout) {
	if svc == nil || fanout == nil {
		return
	}
	fanout.Register(publish.SourceTypePage, svc)
	rebuilder, ok := any(svc).(publish.StaleRebuilder)
	if !ok {
		logger.Scene("init").Warn("页面模块未实现依赖失效重建接口（publish.StaleRebuilder）")
		return
	}
	fanout.SetRebuilder(publish.SourceTypePage, rebuilder)
}

// PageModuleConfig 是 page 模块构造自身所需的依赖。
type PageModuleConfig struct {
	DB *gorm.DB

	Artifacts    artifactcontract.ArtifactService
	Publications pubcontract.PublicationService
	Projects     projectcontract.ProjectService
	Blocks       blockcontract.BlockService
	Collections  core.CollectionResolver
	Navigation   navigationcontract.NavigationService
	Media        mediacontract.MediaService

	Blueprints        blueprintcontract.BlueprintService
	BuildQueue        pagecontract.BuildQueueEnqueuer
	Products          productcontract.ProductDataSource
	StructureTemplate pipeline.StructureTemplatePort
	CheckoutCountries func(ctx context.Context, lang string) []core.CheckoutCountry
}

// PageModule 是 page 模块的装配结果：Service 供其他模块共享，Tasks 交启动层。
type PageModule struct {
	Service *pageservice.Service

	tasks    []lifecycle.BackgroundTask
	projects projectcontract.ProjectService
	blocks   blockcontract.BlockService
}

// NewPageModule 构造 page 服务；前向依赖在这里一次接齐。
func NewPageModule(c PageModuleConfig) *PageModule {
	svc := pageservice.NewService(c.DB, c.Artifacts, c.Publications, c.Projects, c.Blocks,
		c.Collections, c.Navigation, c.Media)
	svc.Link(pageservice.PageLinkDeps{
		Blueprints:        c.Blueprints,
		BuildQueue:        c.BuildQueue,
		Products:          c.Products,
		StructureTemplate: c.StructureTemplate,
		CheckoutCountries: c.CheckoutCountries,
	})
	return &PageModule{
		Service:  svc,
		tasks:    pagetasks.Tasks(svc),
		projects: c.Projects,
		blocks:   c.Blocks,
	}
}

// LinkPage 由 page 定义、由 presentation 在构造完成后调用，
// 把实例侧端口回接到 page；这是 page ↔ presentation 真环的晚接边。
func (m *PageModule) LinkPage() presentationcontract.PageLink {
	return func(presentation presentationcontract.PageLinkPeer) {
		m.Service.Link(pageservice.PageLinkDeps{Presentation: presentation})
	}
}

// PageSetupDeps 是挂载 page 入口时需要的平台句柄。
type PageSetupDeps struct {
	*platform.Platform
}

// Setup 挂载 page 的 HTTP 端点、readyz 观测与发布扇出。
func (m *PageModule) Setup(d PageSetupDeps) {
	setupPageRoutes(d.API, d.AdminPages, d.WorkbenchPages, m.Service, m.projects, m.blocks)
	RegisterPageBacklog(m.Service, d.Backlog)
	RegisterPageFanout(m.Service, d.Fanout)
	if d.Tools != nil {
		if err := m.RegisterTools(d.Tools); err != nil {
			panic("page 工具注册失败: " + err.Error())
		}
	}
}

// RegisterTools 把 page 的 MCP 工具注册到应用工具表。
func (m *PageModule) RegisterTools(reg *mcp.Registry) error {
	tools, err := MCPTools(m.Service)
	if err != nil {
		return err
	}
	return reg.RegisterAll(tools...)
}

// Tasks 交出 page 的后台循环，启动与停止仍由应用启动层负责。
func (m *PageModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
