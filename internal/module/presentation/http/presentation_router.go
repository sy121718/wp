package presentationhttp

import (
	presentationenums "go_wp/internal/module/presentation/enums"
	"net/http"
	"time"

	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationservice "go_wp/internal/module/presentation/service"
	presentationtasks "go_wp/internal/module/presentation/tasks"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
	"go_wp/pkg/web/readyz"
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

// PresentationDeps 是 presentation 模块构造与挂载入口所需的全部依赖。
type PresentationDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Templates    contenttemplatecontract.ContentTemplateService
	Entities     core.EntitySourceRegistry
	Blocks       blockcontract.BlockService
	Publications pubcontract.PublicationService

	// LinkPage 是 page 对 presentation 的回边，必须由组合根显式给出。
	LinkPage presentationcontract.PageLink

	presentationservice.PresentationLinkDeps

	// SiteMiddleware 是站点访客面（/api/site/form）的中间件链：访客身份、CSRF。
	// 由组合根给出（与 orders 的 PublicMiddleware 同模式）；为空不挂站点面。
	SiteMiddleware []web.Middleware `wire:"visitorWrites"`

	// SiteFormPepper 是站点表单提交的来源 IP 哈希盐（与 analytics 口径一致）。
	SiteFormPepper string `wire:"secret"`
}

// PresentationModule 是 presentation 模块的装配结果：Service 供其他模块共享，Tasks 交启动层。
type PresentationModule struct {
	Service *presentationservice.Service
	Targets *presentationservice.PublishTargetService

	platform       *platform.Platform
	tasks          []lifecycle.BackgroundTask
	siteMiddleware []web.Middleware
	siteFormPepper string
}

// NewPresentationModule 构造 presentation 服务，并在构造完成后调用 page 的回边。
func NewPresentationModule(d PresentationDeps) *PresentationModule {
	if d.LinkPage == nil {
		panic("presentation.NewPresentationModule 缺少 LinkPage：page ↔ presentation 是构造环，必须显式回接")
	}
	svc := presentationservice.NewService(d.Platform.DB, d.Templates, d.Entities,
		d.Projects, d.Blocks, d.Publications)
	linkDeps := d.PresentationLinkDeps
	if linkDeps.ActionInvalidator == nil && d.Platform != nil && d.Platform.Fanout != nil {
		linkDeps.ActionInvalidator = d.Platform.Fanout
	}
	svc.Link(linkDeps)
	d.LinkPage(svc)
	targets := presentationservice.NewPublishTargetService(d.Platform.DB)
	targets.Link(presentationservice.PublishTargetLinkDeps{
		Routes:     d.Publications,
		Projects:   d.Projects,
		PathLocker: publish.DefaultPathLocker(),
	})
	svc.Link(presentationservice.PresentationLinkDeps{Targets: targets})
	return &PresentationModule{
		Service:        svc,
		Targets:        targets,
		platform:       d.Platform,
		tasks:          presentationtasks.Tasks(svc),
		siteMiddleware: d.SiteMiddleware,
		siteFormPepper: d.SiteFormPepper,
	}
}

// Setup 是 presentation 模块唯一入口：HTTP 端点、readyz 观测与发布扇出都在这里接。
func (m *PresentationModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	if p.API != nil {
		handle := NewHandle(m.Service)
		g := p.API.Group("/presentation").Scene("presentation").JSON()
		g.POST("/create", handle.CreateInstance).OnSuccess(presentationenums.MsgCreateSuccess)
		g.POST("/rebuild", handle.Rebuild).OnSuccess(presentationenums.MsgRebuildSuccess)
		g.GET("/get", handle.Get).OnSuccess(presentationenums.MsgDetailSuccess)
		g.GET("/list", handle.List).OnSuccess(presentationenums.MsgListSuccess)
		g.POST("/delete", handle.Delete).OnSuccess(presentationenums.MsgDeleteSuccess)
		g.GET("/get-by-entity", handle.GetByEntity).OnSuccess(presentationenums.MsgDetailSuccess)
		g.POST("/preview", handle.Preview).OnSuccess(presentationenums.MsgPreviewSuccess)
		g.POST("/update-url", handle.UpdateURL).OnSuccess(presentationenums.MsgUpdateURLSuccess)
	}
	if p.AdminPages != nil {
		formHandle := NewHandle(m.Service)
		adminPages := p.AdminPages.Scene("presentation")
		inbox := adminPages.Group("", web.NoStore)
		inbox.GET("/pages/form-inbox", mw.PageAuthz("/admin/pages/form-inbox"), builtin.DataRuleContextMiddleware(), formHandle.FormInbox)
		adminPages.SuccessFragment().POST("/pages/form-inbox/status", mw.CasbinMiddlewareForPath("/admin/pages/form-inbox/status"), builtin.DataRuleContextMiddleware(), formHandle.FormInboxUpdateStatus).OnSuccess("formStUpdated", "收件状态已更新")
		adminPages.SuccessFragment().POST("/pages/form-inbox/bulk-status", mw.CasbinMiddlewareForPath("/admin/pages/form-inbox/status"), builtin.DataRuleContextMiddleware(), formHandle.FormInboxBulkStatus).OnSuccess("formStUpdated", "收件状态已更新")
		adminPages.POST("/pages/form-inbox/notification-retry", mw.CasbinMiddlewareForPath("/admin/pages/form-inbox/notification-retry"), mw.CasbinMiddlewareForPathAs("/admin/pages/form-inbox", http.MethodGet), builtin.DataRuleContextMiddleware(), formHandle.FormNotificationRetry)
		inbox.GET("/pages/form-inbox/export", mw.PageAuthz("/api/page/form-inbox/export"), builtin.DataRuleContextMiddleware(), formHandle.FormInboxExport)
		adminPages.SuccessFragment().POST("/pages/form-inbox/bulk-delete", mw.CasbinMiddlewareForPath("/api/page/delete"), builtin.DataRuleContextMiddleware(), formHandle.FormInboxBulkDelete).OnSuccess("MsgDeleteOk", "已删除")
	}
	// 站点表单提交（core.form 收件）：访客面，独立于后台 /api/presentation 组。
	// 模板里的提交地址是常量 /api/site/form/submit（components/form 的 SubmitPath）。
	if p.Router != nil && len(m.siteMiddleware) > 0 {
		siteForm := p.Router.Group("/api/site/form", m.siteMiddleware...).Scene("presentation")
		siteForm.Fragment().POST("/submit", mw.RequestRateLimitMiddleware(10, time.Minute), NewSiteFormHandle(m.Service, m.siteFormPepper).Submit)
	}
	if p.API != nil && m.Targets != nil {
		pth := NewPublishTargetHandle(m.Targets)
		tg := p.API.Group("/presentation/targets", mw.SessionAuthMiddleware()).Scene("presentation")
		tg.JSON().POST("/set", pth.Set)
		tg.JSON().POST("/replace", pth.Replace)
		tg.JSON().GET("/list", pth.ListByEntity)
	}
	RegisterPresentationBacklog(m.Service, p.Backlog)
	RegisterPresentationFanout(m.Service, p.Fanout)
}

// Tasks 交出 presentation 的后台循环，启动与停止仍由应用启动层负责。
func (m *PresentationModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
