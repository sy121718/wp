package workbenchhttp

import (
	"errors"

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
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	workbenchcontract "go_wp/internal/module/workbench/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/wiring"
)

// Assemble 是工作台模块的装配入口：构造句柄、挂工作台页面组、交出句柄。
//
// 工作台的构造型依赖（页面、工程、块、插件、集合源、模板、实例、蓝图、商品数据源）
// 都在它之前装配，直接取用；概览端口（订单、访问统计）在它之后装配，
// 因此延迟绑定，两端口都到位后一次接线。
func Assemble(caps *wiring.Caps) {
	pages := wiring.Must[pagecontract.PageService](caps, pagecontract.CapPageService)
	dict := wiring.Must[sysconfigcontract.DictReader](caps, wiring.KeySysConfigDict)

	svc := SetupWorkbenchRoutes(
		wiring.RouteRegistry(caps),
		wiring.WorkbenchPages(caps),
		pages,
		wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService),
		wiring.Must[blockcontract.BlockService](caps, blockcontract.CapBlockService),
		wiring.Must[plugincontract.PluginService](caps, plugincontract.CapPluginService),
		wiring.Must[core.CollectionRegistry](caps, contentcontract.CapCollectionRegistry),
		wiring.Must[contenttemplatecontract.ContentTemplateService](caps, contenttemplatecontract.CapContentTemplateService),
		wiring.Must[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService),
		wiring.Must[blueprintcontract.BlueprintService](caps, blueprintcontract.CapBlueprintService),
		wiring.Must[productcontract.ProductDataSource](caps, productcontract.CapProductService),
		nil,
	)
	caps.Provide(workbenchcontract.CapWorkbenchHandle, svc)

	wiring.Require[navigationcontract.NavigationService](caps, navigationcontract.CapNavigationService,
		"工作台检查器需要导航选择器", func(nav navigationcontract.NavigationService) error {
			svc.SetNavigationPicker(nav)
			return nil
		})

	wiring.Require[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService,
		"工作台画布需要实例服务覆盖依赖", func(instances presentationcontract.PresentationService) error {
			svc.SetInstanceOverrideDeps(instances)
			return nil
		})

	// 概览端口：订单与访问统计都在工作台之后装配，两个都到位才接。
	var (
		orders    OverviewOrderPort
		analytics OverviewAnalyticsPort
	)
	wireOverview := func(pages pagecontract.PageService, dict sysconfigcontract.DictReader) error {
		if orders == nil || analytics == nil {
			return nil
		}
		svc.SetOverviewPorts(orders, analytics, pages, dict)
		return nil
	}
	wiring.Require[ordercontract.OrderService](caps, ordercontract.CapOrderService,
		"工作台概览需要订单指标", func(orderSvc ordercontract.OrderService) error {
			port, ok := orderSvc.(OverviewOrderPort)
			if !ok {
				return errors.New("订单模块未实现工作台概览指标（OverviewOrderPort）")
			}
			orders = port
			return wireOverview(pages, dict)
		})

	wiring.Require[analyticscontract.AnalyticsService](caps, analyticscontract.CapAnalyticsService,
		"工作台概览需要访问统计", func(analyticsSvc analyticscontract.AnalyticsService) error {
			port, ok := analyticsSvc.(OverviewAnalyticsPort)
			if !ok {
				return errors.New("访问统计模块未实现工作台概览指标（OverviewAnalyticsPort）")
			}
			analytics = port
			return wireOverview(pages, dict)
		})
}
