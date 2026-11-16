package workbenchhttp

import (
	"context"
	"errors"
	"net/http"

	mw "go_wp/pkg/middleware"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/builder/core"
	pageview "go_wp/pkg/view"

	analyticscontract "go_wp/internal/module/analytics/contract"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	ordercontract "go_wp/internal/module/order/contract"
	pagecontract "go_wp/internal/module/page/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	workbenchcontract "go_wp/internal/module/workbench/contract"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/i18n"
	"go_wp/pkg/wiring"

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

func New(pages pagecontract.PageService, projects projectcontract.ProjectService,
	blocks blockcontract.BlockService, plugins plugincontract.PluginService,
	collection core.CollectionResolver, contenttemplates contenttemplatecontract.ContentTemplateService,
	templatePreview TemplatePreviewPort) *Handle {

	svc := workbenchservice.New(pages, projects, blocks, contenttemplates, nil, nil)
	svc.SetPlugins(plugins)
	return &Handle{pages: pages, projects: projects, collection: collection,
		templatePreview: templatePreview, svc: svc}
}

func init() {
	wiring.Register[*Handle](workbenchcontract.CapWorkbenchHandle, SetupWorkbenchRoutes)
}

// SetupWorkbenchRoutes 是工作台模块唯一入口：取依赖、构造句柄、挂页面组与端口、交出句柄。
//
// 页面、工程、块、插件、集合源、模板、实例、蓝图、商品数据源都在取用时就地构造；
// 导航选择器与概览端口（订单、访问统计）可能在本模块之后才就位，只能延迟绑定。
func SetupWorkbenchRoutes(caps *wiring.Caps) *Handle {
	pages := wiring.Must[pagecontract.PageService](caps, pagecontract.CapPageService)
	dict := wiring.Must[sysconfigcontract.DictReader](caps, wiring.KeySysConfigDict)
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	blocks := wiring.Must[blockcontract.BlockService](caps, blockcontract.CapBlockService)
	plugins := wiring.Must[plugincontract.PluginService](caps, plugincontract.CapPluginService)
	collection := wiring.Must[core.CollectionRegistry](caps, contentcontract.CapCollectionRegistry)
	contenttemplates := wiring.Must[contenttemplatecontract.ContentTemplateService](caps, contenttemplatecontract.CapContentTemplateService)
	presentations := wiring.Must[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService)
	blueprints := wiring.Must[blueprintcontract.BlueprintService](caps, blueprintcontract.CapBlueprintService)
	products := wiring.Must[productcontract.ProductDataSource](caps, productcontract.CapProductService)
	var contentStore ContentTranslationPort

	h := &Handle{
		pages: pages, projects: projects,
		collection:      collection,
		templatePreview: presentations, blueprints: blueprints,
		contentStore: contentStore,
	}

	h.svc = workbenchservice.New(pages, projects, blocks, contenttemplates, products, nil)
	h.svc.SetPlugins(plugins)

	g := wiring.WorkbenchPages(caps)

	registerWorkbenchShellPages(wiring.RouteRegistry(caps), g, h)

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

	wiring.Require[navigationcontract.NavigationService](caps, navigationcontract.CapNavigationService,
		"工作台检查器需要导航选择器", func(nav navigationcontract.NavigationService) error {
			h.SetNavigationPicker(nav)
			return nil
		})

	wiring.Require[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService,
		"工作台画布需要实例服务覆盖依赖", func(instances presentationcontract.PresentationService) error {
			h.SetInstanceOverrideDeps(instances)
			return nil
		})

	// 概览端口：订单与访问统计可能在本模块之后才构造，两个都到位才接。
	var (
		orders    OverviewOrderPort
		analytics OverviewAnalyticsPort
	)
	wireOverview := func() error {
		if orders == nil || analytics == nil {
			return nil
		}
		h.SetOverviewPorts(orders, analytics, pages, dict)
		return nil
	}
	wiring.Require[ordercontract.OrderService](caps, ordercontract.CapOrderService,
		"工作台概览需要订单指标", func(orderSvc ordercontract.OrderService) error {
			port, ok := orderSvc.(OverviewOrderPort)
			if !ok {
				return errors.New("订单模块未实现工作台概览指标（OverviewOrderPort）")
			}
			orders = port
			return wireOverview()
		})

	wiring.Require[analyticscontract.AnalyticsService](caps, analyticscontract.CapAnalyticsService,
		"工作台概览需要访问统计", func(analyticsSvc analyticscontract.AnalyticsService) error {
			port, ok := analyticsSvc.(OverviewAnalyticsPort)
			if !ok {
				return errors.New("访问统计模块未实现工作台概览指标（OverviewAnalyticsPort）")
			}
			analytics = port
			return wireOverview()
		})

	caps.Provide(workbenchcontract.CapWorkbenchHandle, h)
	return h
}

const (
	DashboardPageTemplate = "admin/dashboard"

	CanvasLayoutTemplate = "workbench/layout"

	InspectorPanelTemplate = "fragments/inspector_panel"
	OutlineTreeTemplate    = "fragments/outline_tree"
)

// registerWorkbenchShellPages 注册首页与工作台两个后台页面 GET。
// 鉴权对象取页面列表：这是后台入口的最小读取权限，不读业务数据。
func registerWorkbenchShellPages(reg *mw.Registry, g *gin.RouterGroup, h *Handle) {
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
