package presentationhttp

import (
	"context"
	"errors"

	blockcontract "go_wp/internal/module/block/contract"
	buildcontract "go_wp/internal/module/build/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	mediacontract "go_wp/internal/module/media/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	pagecontract "go_wp/internal/module/page/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationmodel "go_wp/internal/module/presentation/model"
	presentationservice "go_wp/internal/module/presentation/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/internal/module/sysconfig/outbound/checkoutcountries"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[presentationcontract.PresentationService](presentationcontract.CapPresentationService, SetupPresentationRoutes)
}

// SetupPresentationRoutes 是自动发布模块唯一入口：取依赖、构造服务、挂路由、交出能力。
//
// 内容模板、实体源注册表、工程、块、集合源注册表、发布在函数里按需取用；
// 站点装配（导航 / 媒体探针 / 插件）、构建队列、结算国家、上线路由解析与商品侧
// 注入点都在本模块之后才可能就位，只能等构造完成后由 Resolve 注入。
func SetupPresentationRoutes(caps *wiring.Caps) presentationcontract.PresentationService {
	templates := wiring.Must[contenttemplatecontract.ContentTemplateService](caps, contenttemplatecontract.CapContentTemplateService)
	registry := wiring.Must[core.EntitySourceRegistry](caps, contentcontract.CapEntitySourceRegistry)
	project := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)
	blocks := wiring.Must[blockcontract.BlockService](caps, blockcontract.CapBlockService)
	collections := wiring.Must[core.CollectionRegistry](caps, contentcontract.CapCollectionRegistry)
	publication := wiring.Must[pubcontract.PublicationService](caps, pubcontract.CapPublicationService)

	concrete := presentationservice.NewService(presentationmodel.NewModel(wiring.DB(caps)), templates, registry, project, blocks, publication)
	concrete.SetCollectionResolver(collections)
	var svc presentationcontract.PresentationService = concrete
	handle := NewHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/presentation")
	g.POST("/create", handle.CreateInstance)
	g.POST("/rebuild", handle.Rebuild)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", handle.Delete)

	g.GET("/get-by-entity", handle.GetByEntity)

	g.POST("/preview", handle.Preview)

	g.POST("/update-url", handle.UpdateURL)

	caps.AddTasks(lifecycle.BackgroundTask{Name: "presentation.receipt_convergence", Start: func(ctx context.Context) func() {
		return presentationservice.StartPendingReceiptConvergenceScheduler(ctx, concrete)
	}})

	// 待收敛回执观测：实现了观测口就交给 /readyz 的只读快照，没有就跳过。
	if observed, ok := svc.(readyz.Backlog); ok {
		wiring.Must[*readyz.Registry](caps, wiring.KeyReadyzRegistry).Register("presentation", observed)
	} else {
		logger.Scene("readyz").Warn("自动发布模块未实现待收敛回执观测（PendingReceiptBacklog）：/readyz 不列出实例待收敛回执")
	}

	// 依赖失效扇出：本模块是发布来源之一，重建执行体由实例服务实现。
	fanout := wiring.Must[*publish.Fanout](caps, wiring.KeyPublishFanout)
	fanout.Register(publish.SourceTypePresentation, svc)
	presentationRebuilder, ok := svc.(publish.StaleRebuilder)
	if !ok {
		panic("自动发布模块未实现依赖失效重建接口（publish.StaleRebuilder）")
	}
	fanout.SetRebuilder(publish.SourceTypePresentation, presentationRebuilder)

	// 启动期一次：比对组件注册版本，把受影响实例标记待重建并异步重建。
	caps.AddTasks(lifecycle.BackgroundTask{Name: "presentation.registry-version", Start: func(ctx context.Context) func() {
		if marked, err := svc.MarkStaleByRegistryVersion(ctx, builder.RegistryVersion()); err != nil {
			logger.Scene("init").Error(err, "自动发布实例组件版本比对失败（不阻断启动）")
		} else if len(marked) > 0 {
			logger.Scene("init").With("count", len(marked)).With("registryVersion", builder.RegistryVersion()).
				Info("检测到组件已更新：相关自动发布实例已标记待重建并开始自动重建")
			publish.RebuildAsync("init", presentationRebuilder, marked)
		}
		return nil
	}})

	// 构建队列：实例重建任务入队；执行体（RegisterExecutor("presentation")）由构建模块拉取注册。
	wiring.Require[presentationcontract.BuildQueueEnqueuer](caps, buildcontract.CapBuildService,
		"实例重建需要构建队列", func(queue presentationcontract.BuildQueueEnqueuer) error {
			setter, ok := svc.(interface {
				SetBuildQueue(presentationcontract.BuildQueueEnqueuer)
			})
			if !ok {
				return errors.New("自动发布实例模块未提供构建队列注入点（SetBuildQueue）")
			}
			setter.SetBuildQueue(queue)
			return nil
		})

	// 站点装配：导航取数、媒体变体探测、插件挂点。
	wiring.Require[navigationcontract.NavigationService](caps, navigationcontract.CapNavigationService,
		"实例构建需要导航取数", func(nav navigationcontract.NavigationService) error {
			setter, ok := svc.(interface {
				SetNavigationService(navigationcontract.NavigationService)
			})
			if !ok {
				return errors.New("发布实例模块未提供站点装配注入点（SetNavigationService）")
			}
			setter.SetNavigationService(nav)
			return nil
		})
	wiring.Require[mediacontract.MediaService](caps, mediacontract.CapMediaService,
		"实例构建需要媒体变体探测", func(media mediacontract.MediaService) error {
			setter, ok := svc.(interface {
				SetMediaProbe(func(context.Context, string) []mediacontract.VariantRef)
			})
			if !ok {
				return errors.New("发布实例模块未提供站点装配注入点（SetMediaProbe）")
			}
			setter.SetMediaProbe(media.ProbeImageVariants)
			return nil
		})
	wiring.Require[plugincontract.PluginService](caps, plugincontract.CapPluginService,
		"实例构建需要插件挂点", func(plugins plugincontract.PluginService) error {
			setter, ok := svc.(interface {
				SetPluginService(plugincontract.PluginService)
			})
			if !ok {
				return errors.New("发布实例模块未提供站点装配注入点（SetPluginService）")
			}
			setter.SetPluginService(plugins)
			return nil
		})

	// 商品数据源与结算国家：页面与实例共用同一份事实。
	wiring.Require[productcontract.ProductDataSource](caps, productcontract.CapProductService,
		"实例构建需要商品数据源", func(ds productcontract.ProductDataSource) error {
			setter, ok := svc.(interface {
				SetProductDataSource(productcontract.ProductDataSource)
			})
			if !ok {
				return errors.New("发布实例模块未提供商品数据源注入点（SetProductDataSource）")
			}
			setter.SetProductDataSource(ds)
			return nil
		})
	checkoutCountries := checkoutcountries.New(wiring.Must[sysconfigcontract.DictReader](caps, wiring.KeySysConfigDict))
	if setter, ok := svc.(interface {
		SetCheckoutCountries(func(ctx context.Context, lang string) []core.CheckoutCountry)
	}); ok {
		setter.SetCheckoutCountries(checkoutCountries.Countries)
	} else {
		panic("发布实例模块未提供结算国家清单注入点（SetCheckoutCountries）")
	}

	// 发布动作目标解析：实例侧解析页面已上线路径，页面侧解析实例路径，互为反向端口。
	wiring.Require[pagecontract.PublishedPageLocator](caps, pagecontract.CapPageService,
		"发布动作需要解析页面已上线路径", func(locator pagecontract.PublishedPageLocator) error {
			setter, ok := svc.(interface {
				SetPublishedPageLocator(pagecontract.PublishedPageLocator)
			})
			if !ok {
				return errors.New("自动发布实例模块未提供页面路径解析注入点（SetPublishedPageLocator）")
			}
			setter.SetPublishedPageLocator(locator)
			return nil
		})

	// 商品侧：已上线路径解析端口与归档页创建端口由本模块实现，注入商品服务。
	wiring.Require[productcontract.ProductService](caps, productcontract.CapProductService,
		"商品目录/归档页需要实例侧解析与创建", func(productSvc productcontract.ProductService) error {
			locator, ok := svc.(presentationcontract.PublishedEntityLocator)
			if !ok {
				return errors.New("自动发布模块未实现已上线路径解析端口（PublishedEntityLocator）")
			}
			locatorSetter, ok := productSvc.(interface {
				SetPublishedEntityLocator(presentationcontract.PublishedEntityLocator)
			})
			if !ok {
				return errors.New("商品模块未提供已上线路径解析注入点（SetPublishedEntityLocator）")
			}
			locatorSetter.SetPublishedEntityLocator(locator)

			ensurer, ok := productSvc.(interface {
				SetArchiveInstanceEnsurer(presentationcontract.ArchiveInstanceEnsurer)
			})
			if !ok {
				return errors.New("商品模块未提供归档页创建注入点（SetArchiveInstanceEnsurer）")
			}
			ensurer.SetArchiveInstanceEnsurer(svc)
			return nil
		})

	caps.Provide(presentationcontract.CapPresentationService, svc)
	return svc
}
