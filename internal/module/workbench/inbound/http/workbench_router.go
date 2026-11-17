package workbenchhttp

import (
	"context"
	"net/http"

	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

type Handle struct {
	pages pagecontract.PageService

	projects projectcontract.ProjectService

	collection core.CollectionResolver

	templatePreview TemplatePreviewPort

	instances presentationcontract.PresentationService

	blueprints blueprintcontract.BlueprintService

	contentStore ContentTranslationPort

	svc *workbenchservice.Service

	overviewOrders     OverviewOrderPort
	overviewAnalytics  OverviewAnalyticsPort
	overviewPageKinds  OverviewPageKindPort
	overviewCurrencies OverviewCurrencyPort
}

type TemplatePreviewPort interface {
	PreviewInstance(ctx context.Context, req *presentationdto.PreviewInstanceReq) (res *presentationdto.PreviewInstanceResp, err error)
}

type ContentTranslationPort interface {
	LoadDetails(ctx context.Context, lang string, hashes []string) (map[string]i18n.ContentTargetInfo, error)
	LoadDetailsForProject(ctx context.Context, projectID, lang string, hashes []string) (map[string]i18n.ContentTargetInfo, error)
	LoadTargets(ctx context.Context, lang string, hashes []string) (map[string]string, error)
	LoadTargetsForProject(ctx context.Context, projectID, lang string, hashes []string) (map[string]string, error)
	Upsert(ctx context.Context, items []i18n.ContentWriteItem) (written int, err error)
}

// New 组装工作台句柄：业务服务由启动层构造后交出，页面级读口在这里只做持有。
func New(svc *workbenchservice.Service, pages pagecontract.PageService,
	projects projectcontract.ProjectService, collection core.CollectionResolver,
	templatePreview TemplatePreviewPort, blueprints blueprintcontract.BlueprintService) *Handle {
	return &Handle{pages: pages, projects: projects, collection: collection,
		templatePreview: templatePreview, blueprints: blueprints, svc: svc}
}

// SetupWorkbenchRoutes 只挂端点：工作台页组与成品句柄都由启动层交出。
func SetupWorkbenchRoutes(g *gin.RouterGroup, h *Handle) {
	if g == nil || h == nil {
		return
	}

	registerWorkbenchShellPages(g, h)

	g.GET("/workbench/preview", builtin.CasbinMiddlewareForPathAs("/api/page/draft/save", http.MethodPost), previewContext, h.Preview)

	g.POST("/workbench/preview", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), previewContext, h.PreviewDraft)

	g.POST("/workbench/inspector", builtin.CasbinMiddlewareForPath("/api/page/draft/save"),
		pageview.UseRenderer(pageview.RenderBare), h.InspectorPanel)

	g.POST("/workbench/outline", builtin.CasbinMiddlewareForPath("/api/page/draft/save"),
		pageview.UseRenderer(pageview.RenderBare), h.OutlineTree)

	g.POST("/workbench/seo-score", builtin.CasbinMiddlewareForPath("/api/page/draft/save"), h.SEOScore)

	g.GET("/workbench/block/preview", builtin.CasbinMiddlewareForPathAs("/api/block/update", http.MethodPost), previewContext, h.BlockPreview)

	g.POST("/workbench/block/preview", builtin.CasbinMiddlewareForPath("/api/block/update"), previewContext, h.BlockPreviewDraft)

	g.GET("/workbench/template/preview", builtin.CasbinMiddlewareForPathAs("/api/contenttemplate/update", http.MethodPost), previewContext, h.TemplatePreview)

	g.POST("/workbench/template/preview", builtin.CasbinMiddlewareForPath("/api/contenttemplate/update"), previewContext, h.TemplatePreviewDraft)

	g.POST("/workbench/instance/save", builtin.CasbinMiddlewareForPath("/api/presentation/rebuild"), h.InstanceSave)

	g.POST("/workbench/navigation/create", builtin.CasbinMiddlewareForPath("/api/navigation/create"), h.InspectorNavigationCreate)
}

const (
	DashboardPageTemplate = "admin/dashboard"

	CanvasLayoutTemplate = "workbench/layout"

	InspectorPanelTemplate = "fragments/inspector_panel"
	OutlineTreeTemplate    = "fragments/outline_tree"
)

// registerWorkbenchShellPages 注册首页与工作台两个后台页面 GET。
// 鉴权对象取页面列表：这是后台入口的最小读取权限，不读业务数据。
func registerWorkbenchShellPages(g *gin.RouterGroup, h *Handle) {
	shell := []struct {
		path    string
		handler gin.HandlerFunc
	}{
		{"/admin", h.Dashboard},
		{"/workbench", h.Workbench},
	}
	for _, page := range shell {
		g.GET(page.path, builtin.CasbinMiddlewareForPath("/api/page/list"),
			pageview.UseRenderer(pageview.RenderPage), page.handler)
	}
}

// WorkbenchConfig 是 workbench 模块构造自身所需的依赖。
type WorkbenchConfig struct {
	Pages       pagecontract.PageService
	Projects    projectcontract.ProjectService
	Blocks      blockcontract.BlockService
	Templates   contenttemplatecontract.ContentTemplateService
	Products    productcontract.ProductDataSource
	Collections core.CollectionResolver
	Instances   presentationcontract.PresentationService
	Blueprints  blueprintcontract.BlueprintService
}

// WorkbenchModule 是 workbench 模块的装配结果。
type WorkbenchModule struct {
	Service *workbenchservice.Service

	handle *Handle
}

// NewWorkbenchModule 构造 workbench 服务与页面句柄。
func NewWorkbenchModule(c WorkbenchConfig) *WorkbenchModule {
	svc := workbenchservice.New(c.Pages, c.Projects, c.Blocks, c.Templates, c.Products)
	h := New(svc, c.Pages, c.Projects, c.Collections, c.Instances, c.Blueprints)
	h.SetInstanceOverrideDeps(c.Instances)
	return &WorkbenchModule{Service: svc, handle: h}
}

// WorkbenchLinkDeps 是 workbench 模块的晚接依赖。
type WorkbenchLinkDeps struct {
	Navigation NavigationPickerPort
	Plugins    plugincontract.PluginService
}

// Link 接齐工作台的导航选择器与插件端口。
func (m *WorkbenchModule) Link(d WorkbenchLinkDeps) {
	m.Service.SetNavigationPicker(d.Navigation)
	m.Service.SetPlugins(d.Plugins)
	m.handle.SetNavigationPicker(d.Navigation)
}

// WorkbenchSetupDeps 是挂载工作台入口时需要的平台句柄与概览读口。
type WorkbenchSetupDeps struct {
	*platform.Platform

	Orders     OverviewOrderPort
	Analytics  OverviewAnalyticsPort
	PageKinds  OverviewPageKindPort
	Currencies OverviewCurrencyPort
}

// Setup 挂载工作台页面。
func (m *WorkbenchModule) Setup(d WorkbenchSetupDeps) {
	m.handle.SetOverviewPorts(d.Orders, d.Analytics, d.PageKinds, d.Currencies)
	SetupWorkbenchRoutes(d.WorkbenchPages, m.handle)
}
