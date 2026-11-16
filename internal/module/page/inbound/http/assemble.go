package pagehttp

import (
	"context"
	"errors"

	artifactcontract "go_wp/internal/module/artifact/contract"
	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	buildcontract "go_wp/internal/module/build/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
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
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/internal/module/sysconfig/outbound/checkoutcountries"
	"go_wp/internal/pipeline"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
	"go_wp/pkg/wiring"
)

// Assemble 是页面模块的装配入口：构造页面服务、挂路由与 MCP 工具、交出能力。
//
// 构造型依赖（产物、发布、工程、块、插件、集合源注册表、导航、媒体）都在本模块
// 之前装配，直接取用；其余都是注入型依赖——页面与实例互为反向端口（块失效传播、
// 发布动作目标解析、i18n 失效、媒体换图失效），构建/商品/蓝图/模板/工程侧端口
// 也可能在 Resolve 期间才到位，因此一律延迟绑定。
func Assemble(caps *wiring.Caps) {
	svc, tasks := SetupPageRoutes(
		wiring.AuthorizedAPI(caps),
		wiring.DB(caps),
		wiring.Must[artifactcontract.ArtifactService](caps, artifactcontract.CapArtifactService),
		wiring.Must[pubcontract.PublicationService](caps, pubcontract.CapPublicationService),
		wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService),
		wiring.Must[blockcontract.BlockService](caps, blockcontract.CapBlockService),
		wiring.Must[plugincontract.PluginService](caps, plugincontract.CapPluginService),
		wiring.Must[core.CollectionRegistry](caps, contentcontract.CapCollectionRegistry),
		wiring.Must[navigationcontract.NavigationService](caps, navigationcontract.CapNavigationService),
		wiring.Must[mediacontract.MediaService](caps, mediacontract.CapMediaService),
		wiring.AdminPages(caps),
		wiring.WorkbenchPages(caps),
	)
	caps.Provide(pagecontract.CapPageService, svc)
	caps.AddTasks(tasks...)

	if pageTools, err := pagemcp.Tools(svc); err != nil {
		panic("页面工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(pageTools...); err != nil {
		panic("页面工具注册失败：" + err.Error())
	}
	if pageWriteTools, err := pagemcp.WriteTools(svc); err != nil {
		panic("页面写工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(pageWriteTools...); err != nil {
		panic("页面写工具注册失败：" + err.Error())
	}

	// 待收敛回执观测：实现了观测口就交给 /readyz 的只读快照，没有就跳过。
	if observed, ok := svc.(readyz.Backlog); ok {
		wiring.Must[*readyz.Registry](caps, wiring.KeyReadyzRegistry).Register("page", observed)
	} else {
		logger.Scene("readyz").Warn("页面模块未实现待收敛回执观测（PendingReceiptBacklog）：/readyz 不列出页面待收敛回执")
	}

	// 依赖失效扇出：本模块既是发布来源，也是重建执行体。
	fanout := wiring.Must[*publish.Fanout](caps, wiring.KeyPublishFanout)
	fanout.Register(publish.SourceTypePage, svc)
	pageRebuilder, ok := svc.(publish.StaleRebuilder)
	if !ok {
		panic("页面模块未实现依赖失效重建接口（publish.StaleRebuilder）")
	}
	fanout.SetRebuilder(publish.SourceTypePage, pageRebuilder)

	// 启动期一次：比对组件注册版本，把受影响页面标记待重建并异步重建。
	caps.AddTasks(lifecycle.BackgroundTask{Name: "page.registry-version", Start: func(ctx context.Context) func() {
		if marked, err := svc.MarkStaleByRegistryVersion(ctx, builder.RegistryVersion()); err != nil {
			logger.Scene("init").Error(err, "组件版本比对失败（不阻断启动）")
		} else if len(marked) > 0 {
			logger.Scene("init").With("count", len(marked)).With("registryVersion", builder.RegistryVersion()).
				Info("检测到组件已更新：相关页面已标记待重建并开始自动重建")
			publish.RebuildAsync("init", svc, marked)
		}
		return nil
	}})

	// 发布动作的显式目标引用：四个发布源的读口合并成一份，页面与实例都收下。
	wiring.Require[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService,
		"发布动作目标引用需要实例侧读口", func(instances presentationcontract.PresentationService) error {
			return wireActionTargetReferences(svc,
				wiring.Must[blockcontract.BlockService](caps, blockcontract.CapBlockService),
				wiring.Must[contenttemplatecontract.ContentTemplateService](caps, contenttemplatecontract.CapContentTemplateService),
				instances, fanout)
		})

	// 结构模板：预览与编译按 ID 解析模板文档；适配器由内容模板模块实现并按端口键交出。
	wiring.Require[pipeline.StructureTemplatePort](caps, contenttemplatecontract.CapStructureTemplatePort,
		"页面预览与编译需要解析结构模板", func(port pipeline.StructureTemplatePort) error {
			setter, ok := svc.(interface {
				SetStructureTemplatePort(pipeline.StructureTemplatePort)
			})
			if !ok {
				return errors.New("page 模块未提供结构模板端口注入点（SetStructureTemplatePort）")
			}
			setter.SetStructureTemplatePort(port)
			return nil
		})

	// 页面产物只读视图：页面侧只读产物清单，用于 GC 与重建比对。
	wiring.Require[artifactcontract.ArtifactService](caps, artifactcontract.CapArtifactService,
		"页面需要产物只读视图", func(artifacts artifactcontract.ArtifactService) error {
			reader, ok := artifacts.(artifactcontract.PageArtifactReader)
			if !ok {
				return errors.New("产物模块未实现页面产物只读视图（PageArtifactReader）")
			}
			setter, ok := svc.(interface {
				SetPageArtifacts(artifactcontract.PageArtifactReader)
			})
			if !ok {
				return errors.New("页面模块未提供页面产物只读视图注入点（SetPageArtifacts）")
			}
			setter.SetPageArtifacts(reader)
			return nil
		})

	// 产物属主：自动发布实例持有的产物不能被页面 GC 掉。
	wiring.Require[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService,
		"页面 GC 需要排除实例产物", func(instances presentationcontract.PresentationService) error {
			setter, ok := svc.(interface {
				SetExternalArtifactOwners(func(ctx context.Context) ([]string, error))
			})
			if !ok {
				return errors.New("页面模块未提供产物属主注入点（SetExternalArtifactOwners）")
			}
			setter.SetExternalArtifactOwners(instances.ListArtifactHashes)
			return nil
		})

	// 蓝图：页面构建期解析蓝图结构。
	wiring.Require[blueprintcontract.BlueprintService](caps, blueprintcontract.CapBlueprintService,
		"页面构建需要蓝图", func(blueprints blueprintcontract.BlueprintService) error {
			setter, ok := svc.(interface {
				SetBlueprints(blueprintcontract.BlueprintService)
			})
			if !ok {
				return errors.New("页面模块未提供蓝图注入点（SetBlueprints）")
			}
			setter.SetBlueprints(blueprints)
			return nil
		})
	// 构建队列：页面重建任务入队；执行体（RegisterExecutor("page")）由构建模块拉取注册。
	wiring.Require[pagecontract.BuildQueueEnqueuer](caps, buildcontract.CapBuildService,
		"页面重建需要构建队列", func(queue pagecontract.BuildQueueEnqueuer) error {
			setter, ok := svc.(interface {
				SetBuildQueue(pagecontract.BuildQueueEnqueuer)
			})
			if !ok {
				return errors.New("页面模块未提供构建队列注入点（SetBuildQueue）")
			}
			setter.SetBuildQueue(queue)
			return nil
		})

	// 商品数据源与结算国家：页面构建期取商品数据与国家清单。
	wiring.Require[productcontract.ProductDataSource](caps, productcontract.CapProductService,
		"页面构建需要商品数据源", func(ds productcontract.ProductDataSource) error {
			setter, ok := svc.(interface {
				SetProductDataSource(productcontract.ProductDataSource)
			})
			if !ok {
				return errors.New("页面模块未提供商品数据源注入点（SetProductDataSource）")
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
		panic("页面模块未提供结算国家清单注入点（SetCheckoutCountries）")
	}

	// 发布动作目标解析：页面侧解析实例路径，实例侧解析页面路径（见 presentation）。
	wiring.Require[presentationcontract.PublishedInstanceLocator](caps, presentationcontract.CapPresentationService,
		"发布动作需要解析实例已上线路径", func(locator presentationcontract.PublishedInstanceLocator) error {
			setter, ok := svc.(interface {
				SetPublishedInstanceLocator(presentationcontract.PublishedInstanceLocator)
			})
			if !ok {
				return errors.New("页面模块未提供实例路径解析注入点（SetPublishedInstanceLocator）")
			}
			setter.SetPublishedInstanceLocator(locator)
			return nil
		})

	// i18n 失效：译文 / 词条变更要传导到本模块的页面。
	wiring.Require[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService,
		"译文/词条变更需要传导到自动发布实例", func(instances presentationcontract.PresentationService) error {
			peer, ok := instances.(pageservice.I18nStalePeer)
			if !ok {
				return errors.New("自动发布模块未实现 i18n 失效端口（I18nStalePeer）：译文 / 词条变更不会传导到自动发布实例")
			}
			setter, ok := svc.(interface {
				SetI18nStalePeer(pageservice.I18nStalePeer)
			})
			if !ok {
				return errors.New("page 模块未暴露 SetI18nStalePeer（i18n 失效扇出的接线点）")
			}
			setter.SetI18nStalePeer(peer)
			return nil
		})

	// 块失效传播：本模块是传播入口的一端（另一端的 SetStalePropagator 由区块模块自己接）。
	wiring.Require[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService,
		"页面块失效传播需要实例服务", func(instances presentationcontract.PresentationService) error {
			stalePort, ok := svc.(interface {
				SetBlockStaleInstances(presentationcontract.PresentationService)
				PropagateBlockStale(ctx context.Context, blockID string) error
			})
			if !ok {
				return errors.New("页面模块未提供块失效传播入口（SetBlockStaleInstances + PropagateBlockStale）")
			}
			stalePort.SetBlockStaleInstances(instances)
			return nil
		})
	// 语言下线：工程侧据本模块与实例的更新面判断影响并执行下线。
	wiring.Require[projectcontract.ProjectService](caps, projectcontract.CapProjectService,
		"语言下线需要页面侧联动", func(projects projectcontract.ProjectService) error {
			retire, ok := svc.(projectcontract.LocaleRetirePort)
			if !ok {
				return errors.New("页面模块未实现语言下线端口（LocaleRetirePort）")
			}
			projects.SetLocaleRetirePort(retire)
			return nil
		})

	// 媒体换图失效：页面与实例各一个标记口，两者齐全才接线。
	var (
		mediaSvc           mediacontract.MediaService
		presentationMarker mediacontract.StaleMarker
	)
	wireStaleMarkers := func() error {
		if mediaSvc == nil || presentationMarker == nil {
			return nil
		}
		pageMarker, ok := svc.(mediacontract.StaleMarker)
		if !ok {
			return errors.New("页面模块未实现媒体换图失效端口（mediacontract.StaleMarker）：换图后已发布页面永不更新")
		}
		setter, ok := mediaSvc.(interface {
			SetStaleMarkers(...mediacontract.StaleMarker)
		})
		if !ok {
			return errors.New("媒体模块未提供换图失效通知注入点（SetStaleMarkers）")
		}
		setter.SetStaleMarkers(pageMarker, presentationMarker)
		return nil
	}
	wiring.Require[mediacontract.MediaService](caps, mediacontract.CapMediaService,
		"媒体换图需要通知已发布页面", func(media mediacontract.MediaService) error {
			mediaSvc = media
			return wireStaleMarkers()
		})
	wiring.Require[presentationcontract.PresentationService](caps, presentationcontract.CapPresentationService,
		"媒体换图需要通知自动发布实例", func(instances presentationcontract.PresentationService) error {
			marker, ok := instances.(mediacontract.StaleMarker)
			if !ok {
				return errors.New("发布实例模块未实现媒体换图失效端口（mediacontract.StaleMarker）：换图后自动发布详情页永不更新")
			}
			presentationMarker = marker
			return wireStaleMarkers()
		})
}
