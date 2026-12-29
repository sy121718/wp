package workbenchhttp

import (
	admincontract "go_wp/internal/module/admin/contract"
	analyticscontract "go_wp/internal/module/analytics/contract"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	ordercontract "go_wp/internal/module/order/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/builder/core"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"net/http"
)

// Handle 持有工作台各业务域的依赖：页面、项目、预览与呈现实例端口共同服务编辑器页面。
type Handle struct {
	pages workbenchservice.PagePreviewPort

	projects projectcontract.ProjectReader

	collection core.CollectionResolver
	catalog    productcontract.PreviewCatalogReader

	templatePreview presentationcontract.InstancePreviewer

	instances presentationcontract.PresentationService

	blueprints blueprintcontract.BlueprintService

	svc *workbenchservice.Service

	dashboard *workbenchservice.Dashboard

	homePrefs admincontract.HomePrefPort
	aiConfig  sysconfigcontract.AIWorkbenchDefaultsReader
}

// New 组装工作台句柄：业务服务由启动层构造后交出，页面级读口在这里只做持有。
func New(svc *workbenchservice.Service, pages workbenchservice.PagePreviewPort,
	projects projectcontract.ProjectReader, collection core.CollectionResolver,
	templatePreview presentationcontract.InstancePreviewer, blueprints blueprintcontract.BlueprintService,
	instances ...presentationcontract.PresentationService) *Handle {
	h := &Handle{pages: pages, projects: projects, collection: collection,
		templatePreview: templatePreview, blueprints: blueprints, svc: svc}
	if len(instances) > 0 {
		h.instances = instances[0]
	}
	return h
}

// setupWorkbenchRoutes 只挂端点：工作台页组与成品句柄都由启动层交出。
func setupWorkbenchRoutes(g *web.Router, h *Handle) {
	if g == nil || h == nil {
		return
	}

	registerWorkbenchShellPages(g, h)

	// 预览在新标签或画布 iframe 中打开；成功直接写编译文档，失败也是独立文档。
	pages := g.Scene(workbenchErrScene).Page()
	pages.GET("/workbench/preview", mw.CasbinMiddlewareForPathAs("/api/page/draft/save", http.MethodPost), PreviewContext, h.Preview)
	pages.POST("/workbench/preview", mw.CasbinMiddlewareForPath("/api/page/draft/save"), PreviewContext, h.PreviewDraft)

	fragments := g.Scene(workbenchErrScene).Fragment()
	fragments.POST("/workbench/inspector", mw.CasbinMiddlewareForPath("/api/page/draft/save"),
		h.InspectorPanel)
	fragments.POST("/workbench/outline", mw.CasbinMiddlewareForPath("/api/page/draft/save"),
		h.OutlineTree)
	// 只读诊断清单：读的是编辑器当前文档，守卫与保存同权；不写库、不建第二套文档格式。
	fragments.POST("/workbench/diagnostics", mw.CasbinMiddlewareForPath("/api/page/draft/save"),
		h.Diagnostics)

	apis := g.Scene(workbenchErrScene).JSON()
	apis.GET("/workbench/preview/catalog", web.NoStore, mw.CasbinMiddlewareForPathAs("/api/page/draft/save", http.MethodPost), h.PreviewCatalog)
	apis.POST("/workbench/preview/node", mw.CasbinMiddlewareForPath("/api/page/draft/save"), h.NodePreview)
	apis.POST("/workbench/preview/candidate", mw.CasbinMiddlewareForPath("/api/page/draft/save"), h.PreviewCandidate)
	apis.POST("/workbench/seo-score", mw.CasbinMiddlewareForPath("/api/page/draft/save"), h.SEOScore)

	pages.GET("/workbench/block/preview", mw.CasbinMiddlewareForPathAs("/api/block/update", http.MethodPost), PreviewContext, h.BlockPreview)
	pages.POST("/workbench/block/preview", mw.CasbinMiddlewareForPath("/api/block/update"), PreviewContext, h.BlockPreviewDraft)

	pages.GET("/workbench/template/preview", mw.CasbinMiddlewareForPathAs("/api/contenttemplate/update", http.MethodPost), PreviewContext, h.TemplatePreview)
	pages.POST("/workbench/template/preview", mw.CasbinMiddlewareForPath("/api/contenttemplate/update"), PreviewContext, h.TemplatePreviewDraft)

	instances := g.Scene(workbenchErrScene).JSON()
	instances.POST("/workbench/instance/save", mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.InstanceSave)
	instances.POST("/workbench/instance/reapply", mw.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.InstanceReapply)

	apis.POST("/workbench/navigation/create", mw.CasbinMiddlewareForPath("/api/navigation/create"), h.InspectorNavigationCreate)

	// 检查器「指定文章」选择器的标题搜索：只读文章标题，守卫与保存同权。
	apis.POST("/workbench/article-search", mw.CasbinMiddlewareForPath("/api/page/draft/save"), h.ArticleSearch)

	// 检查器动态绑定与预览切换器的商品搜索：只读商品基础信息，守卫与保存同权。
	apis.POST("/workbench/product-search", mw.CasbinMiddlewareForPath("/api/page/draft/save"), h.ProductSearch)
}

// registerWorkbenchShellPages 注册首页与工作台两个后台页面 GET。
// 鉴权对象取页面列表：这是后台入口的最小读取权限，概览按各统计入口进一步收窄。
func registerWorkbenchShellPages(g *web.Router, h *Handle) {
	g.Scene(workbenchErrScene).Page().GET("/admin", web.NoStore, mw.CasbinMiddlewareForPath("/api/page/list"), h.Dashboard)
	g.Scene(workbenchErrScene).Page().GET("/workbench", mw.CasbinMiddlewareForPath("/api/page/list"), h.Workbench)

}

// WorkbenchDeps 是 workbench 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type WorkbenchDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader
	Sites    projectcontract.SiteReader

	Pages       workbenchservice.PagePreviewPort
	Blocks      blockcontract.BlockService
	Templates   contenttemplatecontract.ContentTemplateService
	Products    productcontract.ProductDataSource
	Catalog     productcontract.PreviewCatalogReader
	Collections core.CollectionResolver
	Instances   presentationcontract.PresentationService
	Blueprints  blueprintcontract.BlueprintService
	// Articles 是文章选择器的读口（content 模块交出的能力）。
	Articles contentcontract.ArticleOptionPort `wire:"content.Service"`

	Orders     ordercontract.OverviewReader
	Analytics  analyticscontract.TrafficReader
	PageKinds  workbenchservice.OverviewPageKindPort
	Currencies sysconfigcontract.DictOptionsReader

	HomePrefs admincontract.HomePrefPort
	AIConfig  sysconfigcontract.AIWorkbenchDefaultsReader
}

// WorkbenchModule 是 workbench 模块的装配结果。
type WorkbenchModule struct {
	Service *workbenchservice.Service

	platform *platform.Platform
	handle   *Handle
}

// NewWorkbenchModule 构造 workbench 服务与页面句柄。
func NewWorkbenchModule(d WorkbenchDeps) *WorkbenchModule {
	projects := d.Projects
	svc := workbenchservice.New(d.Pages, projects, d.Blocks, d.Templates, d.Products, d.Sites)
	svc.Link(workbenchservice.WorkbenchLinkDeps{Articles: d.Articles})
	h := New(svc, d.Pages, projects, d.Collections, d.Instances, d.Blueprints, d.Instances)
	h.catalog = d.Catalog
	h.dashboard = workbenchservice.NewDashboard(projects, d.Orders, d.Analytics, d.PageKinds, d.Currencies)
	h.homePrefs = d.HomePrefs
	h.aiConfig = d.AIConfig
	return &WorkbenchModule{Service: svc, platform: d.Platform, handle: h}
}

// Link 接齐工作台的导航选择器与插件端口。
func (m *WorkbenchModule) Link(d workbenchservice.WorkbenchLinkDeps) {
	m.Service.Link(d)
}

// Setup 是 workbench 模块唯一的公开装配入口：页面、预览与写端点都在这里一次挂完。
func (m *WorkbenchModule) Setup() {
	if m == nil || m.platform == nil {
		return
	}
	setupWorkbenchRoutes(m.platform.WorkbenchPages, m.handle)
	if api := m.platform.OpenAPI; api != nil {
		api.GET("/overview", m.handle.OpenOverview).OpenAPI(web.APIMeta{Domain: "overview", ActingAs: []web.APITarget{{Path: "/api/ai/chat", Method: "POST"}}, Summary: "读取已授权的经营指标", Query: workbenchdto.MetricsQuery{}})
	}
}
