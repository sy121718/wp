package funnelhttp

import (
	"context"
	"go_wp/internal/middleware/builtin"
	dto "go_wp/internal/module/funnel/dto"
	enums "go_wp/internal/module/funnel/enums"
	service "go_wp/internal/module/funnel/service"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"time"
)

type FunnelDeps struct {
	Payments         paymentcontract.ManualPaymentReader
	Platform         *platform.Platform
	Orders           ordercontract.LifecycleOrderPort
	Products         productcontract.PurchaseQuotePort
	Projects         service.ProjectPort
	Sites            projectcontract.SiteReader
	PublicMiddleware []web.Middleware
}
type FunnelModule struct {
	Service *service.Service
	deps    FunnelDeps
}

func NewFunnelModule(d FunnelDeps) *FunnelModule {
	return &FunnelModule{Service: service.NewService(d.Platform.DB, d.Orders, d.Products, d.Sites, d.Projects, d.Payments), deps: d}
}
func (m *FunnelModule) Setup() {
	p := m.deps.Platform
	h := &Handle{svc: m.Service}
	p.AdminPages.Scene("funnel").GET("/funnels", mw.PageAuthz("/admin/funnels"), h.Admin).Page("admin/funnel/index.html")
	p.AdminPages.Scene("funnel").POST("/funnels/save", mw.CasbinMiddlewareForPath("/admin/funnels/save"), h.Save)
	g := p.Router.Scene("funnel").Group("/api/site/funnel", m.deps.PublicMiddleware...).Group("", web.NoStore, mw.OperationRateLimitMiddleware(60, time.Minute)).Fragment()
	g.GET("/card", h.Card).Fragment("site/funnel_card.html")
	g.POST("/quote", h.Quote).Fragment("site/funnel_card.html")
	g.POST("/confirm", h.Confirm).Fragment("site/funnel_card.html")
	g.POST("/post-quote", h.PostQuote).Fragment("site/funnel_card.html")
	g.POST("/post-confirm", h.PostConfirm).Fragment("site/funnel_card.html")
	g.POST("/decline", h.Decline).Fragment("site/funnel_card.html")
}
func (m *FunnelModule) Tasks() []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{{Name: "funnel.conversions", Start: func(ctx context.Context) func() {
		return lifecycle.PeriodicTask{Interval: time.Minute, Timeout: 50 * time.Second, Round: func(ctx context.Context) {
			projects, err := m.deps.Projects.ListProjectIDs(ctx)
			if err != nil {
				logger.Scene("funnel").Error(err, "读取活动工程失败")
				return
			}
			for _, p := range projects {
				if err = m.Service.Reconcile(ctx, p); err != nil {
					logger.Scene("funnel").Error(err, "核对活动转化失败")
				}
			}
		}}.Start(ctx)
	}}}
}
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "funnel", Tables: []string{"funnel_campaigns", "funnel_versions", "funnel_runs"}, I18nShards: []string{"funnel"}, Requires: []string{"order", "product", "project", "payment"}}
}
func (m *FunnelModule) ModuleManifest() modulekit.Manifest { return Manifest() }

type Handle struct{ svc *service.Service }

func (h *Handle) Admin(c *web.Ctx) (any, error) {
	r, e := binding.Query[dto.ListReq](c)
	if e != nil {
		return nil, e
	}
	return h.svc.Admin(c.Context(), r)
}
func (h *Handle) Save(c *web.Ctx) error {
	r, e := binding.Form[dto.CampaignSaveReq](c)
	if e != nil {
		return e
	}
	return h.svc.SaveCampaign(c.Context(), r)
}
func scope(c *web.Ctx) (dto.Scope, error) {
	project, site, domain, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok || project == "" || site == "" {
		return dto.Scope{}, enums.Err(enums.ErrScope)
	}
	user := actor.VisitorID(c.Context())
	if user == 0 {
		return dto.Scope{}, enums.Err(enums.ErrAuth)
	}
	return dto.Scope{ProjectID: project, SiteID: site, Domain: domain, UserID: user}, nil
}
func (h *Handle) Card(c *web.Ctx) (any, error) {
	r, e := binding.Query[dto.ViewReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.View(c.Context(), r)
}
func (h *Handle) Quote(c *web.Ctx) (any, error) {
	r, e := binding.Form[dto.QuoteReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.Quote(c.Context(), r)
}
func (h *Handle) Confirm(c *web.Ctx) (any, error) {
	r, e := binding.Form[dto.AcceptReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.Confirm(c.Context(), r, false)
}
func (h *Handle) PostQuote(c *web.Ctx) (any, error) {
	r, e := binding.Form[dto.AcceptReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.PostQuote(c.Context(), r)
}
func (h *Handle) PostConfirm(c *web.Ctx) (any, error) {
	r, e := binding.Form[dto.AcceptReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.Confirm(c.Context(), r, true)
}
func (h *Handle) Decline(c *web.Ctx) (any, error) {
	r, e := binding.Form[dto.AcceptReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.Decline(c.Context(), r)
}
