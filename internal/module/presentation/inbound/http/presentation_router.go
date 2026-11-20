package presentationhttp

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	mediacontract "go_wp/internal/module/media/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationtasks "go_wp/internal/module/presentation/inbound/tasks"
	presentationservice "go_wp/internal/module/presentation/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
	pageview "go_wp/pkg/view"
)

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
	Page     presentationcontract.PublishedFormPages
	LinkPage presentationcontract.PageLink

	BuildQueue        presentationcontract.BuildQueueEnqueuer
	MediaProbe        func(ctx context.Context, url string) []mediacontract.VariantRef
	CheckoutCountries func(ctx context.Context, lang string) []core.CheckoutCountry
	Collections       core.CollectionResolver
	ContentStore      i18n.ContentStore
	Products          productcontract.ProductDataSource
	Navigation        navigationcontract.NavigationService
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
	})
	c.LinkPage(svc)
	return &PresentationModule{
		Service: svc,
		tasks:   presentationtasks.Tasks(svc),
	}
}

// PresentationSetupDeps 是挂载 presentation 入口时需要的平台句柄。
type PresentationSetupDeps struct {
	*platform.Platform

	// SiteMiddleware 是站点访客面（/api/site/form）的中间件链：访客身份、CSRF。
	// 由组合根给出（与 orders 的 PublicMiddleware 同模式）；为空不挂站点面。
	SiteMiddleware []gin.HandlerFunc

	// SiteFormPepper 是站点表单提交的来源 IP 哈希盐（与 analytics 口径一致）。
	SiteFormPepper string
}

// Setup 是 presentation 模块唯一入口：HTTP 端点、readyz 观测与发布扇出都在这里接。
func (m *PresentationModule) Setup(d PresentationSetupDeps) {
	if d.Platform == nil || m == nil || m.Service == nil {
		return
	}
	if d.API != nil {
		handle := NewHandle(m.Service)
		g := d.API.Group("/presentation")
		g.POST("/create", handle.CreateInstance)
		g.POST("/rebuild", handle.Rebuild)
		g.GET("/get", handle.Get)
		g.GET("/list", handle.List)
		g.POST("/delete", handle.Delete)
		g.GET("/get-by-entity", handle.GetByEntity)
		g.POST("/preview", handle.Preview)
		g.POST("/update-url", handle.UpdateURL)
	}
	if d.AdminPages != nil {
		d.AdminPages.GET("/pages/form-inbox", mw.PageAuthz("/admin/pages/form-inbox"), builtin.DataRuleContextMiddleware(), NewHandle(m.Service).FormInbox)
	}
	// 站点表单提交（core.form 收件）：访客面，独立于后台 /api/presentation 组。
	// 模板里的提交地址是常量 /api/site/form/submit（components/form 的 SubmitPath）。
	if d.Router != nil && len(d.SiteMiddleware) > 0 {
		siteForm := d.Router.Group("/api/site/form", d.SiteMiddleware...)
		siteForm.POST("/submit", pageview.HTMLFragment, NewSiteFormHandle(m.Service, d.SiteFormPepper).Submit)
	}
	RegisterPresentationBacklog(m.Service, d.Backlog)
	RegisterPresentationFanout(m.Service, d.Fanout)
}

// Tasks 交出 presentation 的后台循环，启动与停止仍由应用启动层负责。
func (m *PresentationModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
