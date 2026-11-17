package pagehttp

import (
	"context"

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
	pageservice "go_wp/internal/module/page/service"
	plugincontract "go_wp/internal/module/plugin/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/internal/pipeline"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
	pageview "go_wp/pkg/view"
)

const RedirectPageTemplate = "admin/page/page_redirects.html"

const PagesListPageTemplate = "admin/page/pages"

const (
	PageHistoryListTemplate = "fragments/history_list"

	PageTranslationsTemplate = "admin/page/page_translations"

	PageTranslationMissesTemplate = "admin/page/page_translation_misses.html"
)

// SetupPageRoutes 只挂端点：页面服务与两个后台页组都由启动层交出。
func SetupPageRoutes(api *mw.RouteGroup, adminPages, workbenchPages *gin.RouterGroup,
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
	g.POST("/translations/save", pageview.HTMLFragment, pageview.UseRenderer(pageview.RenderBare), adminHandle.SavePageTranslations)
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
		adminPages.GET("/pages", mw.PageAuthz("/api/page/list"),
			pageview.UseRenderer(pageview.RenderPage), adminHandle.PagesList)

		adminPages.POST("/pages/create", builtin.CasbinMiddlewareForPath("/api/page/create"), pageview.HTMLFragment, adminHandle.CreatePage)

		adminPages.POST("/pages/delete", builtin.CasbinMiddlewareForPath("/api/page/delete"), pageview.HTMLFragment, adminHandle.DeletePage)

		adminPages.POST("/pages/bulk-delete", builtin.CasbinMiddlewareForPath("/api/page/delete"), pageview.HTMLFragment, adminHandle.PagesBulkDelete)

		adminPages.POST("/projects/create", builtin.CasbinMiddlewareForPath("/api/project/create"), pageview.HTMLFragment, adminHandle.CreateProject)

		if workbenchPages != nil {
			workbenchPages.POST("/workbench/history", builtin.CasbinMiddlewareForPath("/api/page/draft/save"),
				pageview.UseRenderer(pageview.RenderBare), adminHandle.HistoryPanel)

			workbenchPages.POST("/workbench/history/restore", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), adminHandle.HistoryRestore)
		}

		adminPages.POST("/page-langs/exclude", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.PageLangExclude)

		adminPages.POST("/page-langs/restore", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.PageLangRestore)

		adminPages.POST("/page-langs/republish", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.PageLangRepublish)

		adminPages.GET("/pages/translations", mw.PageAuthz("/api/page/list"),
			pageview.UseRenderer(pageview.RenderPage), adminHandle.PageTranslations)

		adminPages.GET("/page-translation-misses", builtin.CasbinMiddlewareForPath("/api/page/list"),
			pageview.UseRenderer(pageview.RenderPage), adminHandle.TranslationMissesPage)

		adminPages.POST("/page-translation-misses/cancel", builtin.CasbinMiddlewareForPath("/api/page/publish"), pageview.HTMLFragment, adminHandle.TranslationMissCancel)

		g.GET("/redirect",
			pageview.UseRenderer(pageview.RenderPage),
			handle.RedirectPage)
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

// BackgroundTasks 交出页面模块的后台循环（保留原有顺序），启动与停止归启动层。
func BackgroundTasks(svc *pageservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "page.retention", Start: func(ctx context.Context) func() {
			return pageservice.StartPageRetentionScheduler(ctx, svc)
		}},
		{Name: "page.receipt_convergence", Start: func(ctx context.Context) func() {
			return pageservice.StartPendingReceiptConvergenceScheduler(ctx, svc)
		}},
		// 启动期一次：比对组件注册版本，把受影响页面标记待重建并异步重建。
		{Name: "page.registry-version", Start: func(ctx context.Context) func() {
			if marked, err := svc.MarkStaleByRegistryVersion(ctx, builder.RegistryVersion()); err != nil {
				logger.Scene("init").Error(err, "组件版本比对失败（不阻断启动）")
			} else if len(marked) > 0 {
				logger.Scene("init").With("count", len(marked)).With("registryVersion", builder.RegistryVersion()).
					Info("检测到组件已更新：相关页面已标记待重建并开始自动重建")
				publish.RebuildAsync("init", svc, marked)
			}
			return nil
		}},
	}
}

// PageModuleConfig 是 page 模块构造自身所需的依赖。
type PageModuleConfig struct {
	DB *gorm.DB

	Artifacts    artifactcontract.ArtifactService
	Publications pubcontract.PublicationService
	Projects     projectcontract.ProjectService
	Blocks       blockcontract.BlockService
	Plugins      plugincontract.PluginService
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
		c.Plugins, c.Collections, c.Navigation, c.Media)
	svc.SetBlueprints(c.Blueprints)
	svc.SetBuildQueue(c.BuildQueue)
	svc.SetProductDataSource(c.Products)
	svc.SetStructureTemplatePort(c.StructureTemplate)
	svc.SetCheckoutCountries(c.CheckoutCountries)
	return &PageModule{
		Service:  svc,
		tasks:    BackgroundTasks(svc),
		projects: c.Projects,
		blocks:   c.Blocks,
	}
}

// LinkPage 由 page 定义、由 presentation 在构造完成后调用，
// 把实例侧端口回接到 page；这是 page ↔ presentation 真环的晚接边。
func (m *PageModule) LinkPage() presentationcontract.PageLink {
	return func(presentation presentationcontract.PageLinkPeer) {
		m.Service.SetExternalArtifactOwners(presentation.ListArtifactHashes)
		m.Service.SetPublishedInstanceLocator(presentation)
		m.Service.SetBlockStaleInstances(presentation)
		m.Service.SetI18nStalePeer(presentation)
	}
}

// PageSetupDeps 是挂载 page 入口时需要的平台句柄。
type PageSetupDeps struct {
	API            *mw.RouteGroup
	AdminPages     *gin.RouterGroup
	WorkbenchPages *gin.RouterGroup
	Backlog        *readyz.Registry
	Fanout         *publish.Fanout
}

// Setup 挂载 page 的 HTTP 端点、readyz 观测与发布扇出。
func (m *PageModule) Setup(d PageSetupDeps) {
	SetupPageRoutes(d.API, d.AdminPages, d.WorkbenchPages, m.Service, m.projects, m.blocks)
	RegisterPageBacklog(m.Service, d.Backlog)
	RegisterPageFanout(m.Service, d.Fanout)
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
