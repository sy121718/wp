package workbenchhttp

import (
	"context"
	"net/http"

	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// Handle 持有工作台各业务域的依赖：页面、项目、预览与呈现实例端口共同服务编辑器页面。
type Handle struct {
	pages workbenchservice.PagePreviewPort

	projects projectcontract.ProjectReader

	collection core.CollectionResolver

	templatePreview TemplatePreviewPort

	instances presentationcontract.PresentationService

	blueprints blueprintcontract.BlueprintService

	svc *workbenchservice.Service

	overviewOrders     OverviewOrderPort
	overviewAnalytics  OverviewAnalyticsPort
	overviewPageKinds  OverviewPageKindPort
	overviewCurrencies OverviewCurrencyPort
}

// TemplatePreviewPort 是模板与实例预览所需的能力端口。
type TemplatePreviewPort interface {
	PreviewInstance(ctx context.Context, req *presentationdto.PreviewInstanceReq) (res *presentationdto.PreviewInstanceResp, err error)
}

// New 组装工作台句柄：业务服务由启动层构造后交出，页面级读口在这里只做持有。
func New(svc *workbenchservice.Service, pages workbenchservice.PagePreviewPort,
	projects projectcontract.ProjectReader, collection core.CollectionResolver,
	templatePreview TemplatePreviewPort, blueprints blueprintcontract.BlueprintService) *Handle {
	return &Handle{pages: pages, projects: projects, collection: collection,
		templatePreview: templatePreview, blueprints: blueprints, svc: svc}
}

// setupWorkbenchRoutes 只挂端点：工作台页组与成品句柄都由启动层交出。
func setupWorkbenchRoutes(g *web.Router, h *Handle) {
	if g == nil || h == nil {
		return
	}

	registerWorkbenchShellPages(g, h)

	// 预览在新标签或画布 iframe 中打开；成功直接写编译文档，失败也是独立文档。
	g.Group("").Page().GET("/workbench/preview", builtin.CasbinMiddlewareForPathAs("/api/page/draft/save", http.MethodPost), PreviewContext, h.Preview)

	g.Group("").Page().POST("/workbench/preview", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), PreviewContext, h.PreviewDraft)

	g.Group("").Fragment().POST("/workbench/inspector", builtin.CasbinMiddlewareForPath("/api/page/draft/save"),
		h.InspectorPanel)

	g.Group("").Fragment().POST("/workbench/outline", builtin.CasbinMiddlewareForPath("/api/page/draft/save"),
		h.OutlineTree)

	// 只读诊断清单：读的是编辑器当前文档，守卫与保存同权；不写库、不建第二套文档格式。
	g.Group("").Fragment().POST("/workbench/diagnostics", builtin.CasbinMiddlewareForPath("/api/page/draft/save"),
		h.Diagnostics)

	g.POST("/workbench/seo-score", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), h.SEOScore)

	g.Group("").Page().GET("/workbench/block/preview", builtin.CasbinMiddlewareForPathAs("/api/block/update", http.MethodPost), PreviewContext, h.BlockPreview)

	g.Group("").Page().POST("/workbench/block/preview", builtin.CasbinMiddlewareForPath("/api/block/update"), PreviewContext, h.BlockPreviewDraft)

	g.Group("").Page().GET("/workbench/template/preview", builtin.CasbinMiddlewareForPathAs("/api/contenttemplate/update", http.MethodPost), PreviewContext, h.TemplatePreview)

	g.Group("").Page().POST("/workbench/template/preview", builtin.CasbinMiddlewareForPath("/api/contenttemplate/update"), PreviewContext, h.TemplatePreviewDraft)

	g.POST("/workbench/instance/save", builtin.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.InstanceSave)
	g.Group("").Scene(workbenchErrScene).JSON().POST("/workbench/instance/reapply", builtin.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.InstanceReapply)

	g.POST("/workbench/navigation/create", builtin.CasbinMiddlewareForPath("/api/navigation/create"), h.InspectorNavigationCreate)

	// 检查器「指定文章」选择器的标题搜索：只读文章标题，守卫与保存同权。
	g.POST("/workbench/article-search", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), h.ArticleSearch)

	// 检查器动态绑定与预览切换器的商品搜索：只读商品基础信息，守卫与保存同权。
	g.POST("/workbench/product-search", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), h.ProductSearch)
}

// registerWorkbenchShellPages 注册首页与工作台两个后台页面 GET。
// 鉴权对象取页面列表：这是后台入口的最小读取权限，不读业务数据。
func registerWorkbenchShellPages(g *web.Router, h *Handle) {
	shell := []struct {
		path    string
		handler func(*web.Ctx)
	}{
		{"/admin", h.Dashboard},
		{"/workbench", h.Workbench},
	}
	for _, page := range shell {
		g.Group("").Page().GET(page.path, builtin.CasbinMiddlewareForPath("/api/page/list"), page.handler)
	}
}

// WorkbenchDeps 是 workbench 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type WorkbenchDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Pages       workbenchservice.PagePreviewPort
	Blocks      blockcontract.BlockService
	Templates   contenttemplatecontract.ContentTemplateService
	Products    productcontract.ProductDataSource
	Collections core.CollectionResolver
	Instances   presentationcontract.PresentationService
	Blueprints  blueprintcontract.BlueprintService
	// Articles 是文章选择器的读口（content 模块交出的能力）。
	Articles      contentcontract.ArticleOptionPort
	ProductSearch productcontract.SearchPort

	Orders     OverviewOrderPort
	Analytics  OverviewAnalyticsPort
	PageKinds  OverviewPageKindPort
	Currencies OverviewCurrencyPort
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
	svc := workbenchservice.New(d.Pages, projects, d.Blocks, d.Templates, d.Products)
	svc.Link(workbenchservice.WorkbenchLinkDeps{Articles: d.Articles, ProductSearch: d.ProductSearch})
	h := New(svc, d.Pages, projects, d.Collections, d.Instances, d.Blueprints)
	h.SetInstanceOverrideDeps(d.Instances)
	h.SetOverviewPorts(d.Orders, d.Analytics, d.PageKinds, d.Currencies)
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
}
