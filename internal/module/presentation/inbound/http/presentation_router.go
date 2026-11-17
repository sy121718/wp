package presentationhttp

import (
	"context"

	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	mediacontract "go_wp/internal/module/media/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	pagecontract "go_wp/internal/module/page/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationservice "go_wp/internal/module/presentation/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
)

// SetupPresentationRoutes 只挂端点：广告实例服务由启动层构造后传入。
func SetupPresentationRoutes(api *mw.RouteGroup, svc *presentationservice.Service) {
	if api == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/presentation")
	g.POST("/create", handle.CreateInstance)
	g.POST("/rebuild", handle.Rebuild)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", handle.Delete)

	g.GET("/get-by-entity", handle.GetByEntity)

	g.POST("/preview", handle.Preview)

	g.POST("/update-url", handle.UpdateURL)
}

// RegisterPresentationBacklog 把实例的待收敛回执观测交给 /readyz；没有实现就留告警。
func RegisterPresentationBacklog(svc *presentationservice.Service, backlog *readyz.Registry) {
	if svc == nil || backlog == nil {
		return
	}
	if observed, ok := any(svc).(readyz.Backlog); ok {
		backlog.Register("presentation", observed)
		return
	}
	logger.Scene("readyz").Warn("自动发布模块未实现待收敛回执观测（PendingReceiptBacklog）：/readyz 不列出实例待收敛回执")
}

// RegisterPresentationFanout 把实例登记为发布依赖来源与重建执行体。
func RegisterPresentationFanout(svc *presentationservice.Service, fanout *publish.Fanout) {
	if svc == nil || fanout == nil {
		return
	}
	fanout.Register(publish.SourceTypePresentation, svc)
	rebuilder, ok := any(svc).(publish.StaleRebuilder)
	if !ok {
		logger.Scene("init").Warn("自动发布模块未实现依赖失效重建接口（publish.StaleRebuilder）")
		return
	}
	fanout.SetRebuilder(publish.SourceTypePresentation, rebuilder)
}

// BackgroundTasks 交出实例模块的后台循环（保留原有顺序），启动与停止归启动层。
func BackgroundTasks(svc *presentationservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "presentation.receipt_convergence", Start: func(ctx context.Context) func() {
			return presentationservice.StartPendingReceiptConvergenceScheduler(ctx, svc)
		}},
		// 启动期一次：比对组件注册版本，把受影响实例标记待重建并异步重建。
		{Name: "presentation.registry-version", Start: func(ctx context.Context) func() {
			if marked, err := svc.MarkStaleByRegistryVersion(ctx, builder.RegistryVersion()); err != nil {
				logger.Scene("init").Error(err, "自动发布实例组件版本比对失败（不阻断启动）")
			} else if len(marked) > 0 {
				logger.Scene("init").With("count", len(marked)).With("registryVersion", builder.RegistryVersion()).
					Info("检测到组件已更新：相关自动发布实例已标记待重建并开始自动重建")
				publish.RebuildAsync("init", svc, marked)
			}
			return nil
		}},
	}
}

// 编译期断言：实例服务满足对外契约，并保持对发布扇出的两个角色。
var _ presentationcontract.PresentationService = (*presentationservice.Service)(nil)

// PresentationModuleConfig 是 presentation 模块构造自身所需的依赖。
type PresentationModuleConfig struct {
	DB *gorm.DB

	Templates    contenttemplatecontract.ContentTemplateService
	Entities     core.EntitySourceRegistry
	Projects     projectcontract.ProjectService
	Blocks       blockcontract.BlockService
	Publications pubcontract.PublicationService

	// Page 是 presentation 对 page 的前向读口；LinkPage 是 page 对 presentation 的回边。
	// 两者都必须由组合根显式给出，缺一个都不构成完整的环。
	Page     pagecontract.PublishedPageLocator
	LinkPage presentationcontract.PageLink

	BuildQueue        presentationcontract.BuildQueueEnqueuer
	MediaProbe        func(ctx context.Context, url string) []mediacontract.VariantRef
	CheckoutCountries func(ctx context.Context, lang string) []core.CheckoutCountry
	Collections       core.CollectionResolver
	ContentStore      i18n.ContentStore
	Products          productcontract.ProductDataSource
	Navigation        navigationcontract.NavigationService
	Plugins           plugincontract.PluginService
}

// PresentationModule 是 presentation 模块的装配结果：Service 供其他模块共享，Tasks 交启动层。
type PresentationModule struct {
	Service *presentationservice.Service

	tasks []lifecycle.BackgroundTask
}

// NewPresentationModule 构造 presentation 服务，并在构造完成后调用 page 的回边。
func NewPresentationModule(c PresentationModuleConfig) *PresentationModule {
	if c.LinkPage == nil {
		panic("presentation.NewPresentationModule 缺少 LinkPage：page ↔ presentation 是构造环，必须显式回接")
	}
	if c.ContentStore == nil {
		c.ContentStore = i18n.NewDBContentStore(c.DB)
	}
	svc := presentationservice.NewService(c.DB, c.Templates, c.Entities,
		c.Projects, c.Blocks, c.Publications)
	svc.Link(presentationservice.PresentationLinkDeps{
		BuildQueue:        c.BuildQueue,
		MediaProbe:        c.MediaProbe,
		Page:              c.Page,
		CheckoutCountries: c.CheckoutCountries,
		Collections:       c.Collections,
		ContentStore:      c.ContentStore,
		Products:          c.Products,
		Navigation:        c.Navigation,
		Plugins:           c.Plugins,
	})
	c.LinkPage(svc)
	return &PresentationModule{
		Service: svc,
		tasks:   BackgroundTasks(svc),
	}
}

// PresentationSetupDeps 是挂载 presentation 入口时需要的平台句柄。
type PresentationSetupDeps struct {
	*platform.Platform
}

// Setup 挂载 presentation 的 HTTP 端点、readyz 观测与发布扇出。
func (m *PresentationModule) Setup(d PresentationSetupDeps) {
	SetupPresentationRoutes(d.API, m.Service)
	RegisterPresentationBacklog(m.Service, d.Backlog)
	RegisterPresentationFanout(m.Service, d.Fanout)
}

// Tasks 交出 presentation 的后台循环，启动与停止仍由应用启动层负责。
func (m *PresentationModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
