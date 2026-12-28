package subscriptionhttp

import (
	"context"
	"go_wp/internal/middleware/builtin"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	dto "go_wp/internal/module/subscription/dto"
	enums "go_wp/internal/module/subscription/enums"
	service "go_wp/internal/module/subscription/service"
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

type SubscriptionDeps struct {
	Products         productcontract.VariantSnapshotPort
	Payments         paymentcontract.ManualPaymentReader
	Platform         *platform.Platform
	Orders           ordercontract.LifecycleOrderPort
	Projects         service.ProjectPort
	Sites            projectcontract.SiteReader
	PublicMiddleware []web.Middleware
}
type SubscriptionModule struct {
	Service *service.Service
	deps    SubscriptionDeps
}

func NewSubscriptionModule(d SubscriptionDeps) *SubscriptionModule {
	return &SubscriptionModule{Service: service.NewService(d.Platform.DB, d.Orders, d.Sites, d.Projects, d.Payments, d.Products), deps: d}
}
func (m *SubscriptionModule) Setup() {
	p := m.deps.Platform
	h := &Handle{svc: m.Service}
	p.AdminPages.Scene("subscription").GET("/subscriptions", mw.PageAuthz("/admin/subscriptions"), h.Admin).Page("admin/subscription/index.html")
	p.AdminPages.Scene("subscription").GET("/subscriptions/plans/edit", mw.PageAuthzAs("/admin/subscriptions/plans/save", "POST"), mw.PageAuthz("/admin/subscriptions"), h.Plan).Fragment("admin/subscription/drawers/plan_edit.html")
	p.AdminPages.Scene("subscription").POST("/subscriptions/plans/save", mw.CasbinMiddlewareForPath("/admin/subscriptions/plans/save"), h.SavePlan)
	g := p.Router.Scene("subscription").Group("/api/site/subscription", m.deps.PublicMiddleware...).Group("", web.NoStore, mw.OperationRateLimitMiddleware(60, time.Minute)).Fragment()
	g.GET("/card", h.Card).Fragment("site/subscription_card.html")
	g.POST("/enroll", h.Enroll).Fragment("site/subscription_card.html")
	g.POST("/control", h.Control).Fragment("site/subscription_card.html")
}
func (m *SubscriptionModule) Tasks() []lifecycle.BackgroundTask {
	return []lifecycle.BackgroundTask{{Name: "subscription.renewal", Start: func(ctx context.Context) func() {
		return lifecycle.PeriodicTask{Interval: time.Minute, Timeout: 50 * time.Second, Round: func(ctx context.Context) {
			projects, err := m.deps.Projects.ListProjectIDs(ctx)
			if err != nil {
				logger.Scene("subscription").Error(err, "读取订阅工程失败")
				return
			}
			for _, p := range projects {
				if err = m.Service.RunDue(ctx, p); err != nil {
					logger.Scene("subscription").Error(err, "处理订阅续费失败")
				}
			}
		}}.Start(ctx)
	}}}
}
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "subscription", Tables: []string{"subscription_plans", "subscription_contracts", "subscription_periods"}, I18nShards: []string{"subscription"}, Requires: []string{"order", "project", "payment", "product"}}
}
func (m *SubscriptionModule) ModuleManifest() modulekit.Manifest { return Manifest() }

type Handle struct{ svc *service.Service }

func (h *Handle) Admin(c *web.Ctx) (any, error) {
	r, e := binding.Query[dto.ListReq](c)
	if e != nil {
		return nil, e
	}
	return h.svc.Admin(c.Context(), r)
}
func (h *Handle) Plan(c *web.Ctx) (any, error) {
	req, err := binding.Query[dto.PlanQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.Plan(c.Context(), req)
}
func (h *Handle) SavePlan(c *web.Ctx) error {
	r, e := binding.Form[dto.PlanSaveReq](c)
	if e != nil {
		return e
	}
	return h.svc.SavePlan(c.Context(), r)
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
func (h *Handle) Enroll(c *web.Ctx) (any, error) {
	r, e := binding.Form[dto.EnrollReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.Enroll(c.Context(), r)
}
func (h *Handle) Control(c *web.Ctx) (any, error) {
	r, e := binding.Form[dto.ControlReq](c)
	if e != nil {
		return nil, e
	}
	r.Scope, e = scope(c)
	if e != nil {
		return nil, e
	}
	return h.svc.Control(c.Context(), r)
}
