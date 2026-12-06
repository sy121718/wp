package paymenthttp

import (
	"time"

	"go_wp/internal/middleware/builtin"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/internal/module/payment/outbound/drivers"
	"go_wp/internal/module/payment/service"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// PaymentDeps 定义支付模块的装配依赖。
type PaymentDeps struct {
	Platform     *platform.Platform
	Projects     projectcontract.ProjectReader
	CipherSecret string
	Orders       ordercontract.PaymentLedger
}

// PaymentModule 包含支付服务和入口依赖。
type PaymentModule struct {
	Service *paymentservice.Service
	Deps    PaymentDeps
}

// NewPaymentModule 构造按工程隔离的支付服务。
func NewPaymentModule(d PaymentDeps) *PaymentModule {
	return &PaymentModule{Service: paymentservice.NewService(d.Platform.DB, d.Orders, drivers.All(), d.CipherSecret), Deps: d}
}

// Setup 挂载公开支付入口与后台运营页面。
func (m *PaymentModule) Setup() {
	p := m.Deps.Platform
	h := &paymentHandle{service: m.Service, projects: m.Deps.Projects}
	limit := mw.RequestRateLimitMiddleware(90, time.Minute)
	g := mw.NewRouteGroupIn(p.Registry, p.Router.Group("/api/site"))
	g.GET("/checkout/payment-methods", limit, h.Methods)
	g.POST("/payments/webhook/:projectId/:channelCode", limit, h.Webhook)
	g.GET("/payments/return/:projectId/:channelCode", limit, view.HTMLPage, h.Return)
	g.POST("/payments/external/report", limit, h.Report)
	if p.AdminPages != nil {
		setupAdmin(p.AdminPages, h)
	}
}

func setupAdmin(group *web.Router, h *paymentHandle) {
	group.GET("/payments/settings", mw.PageAuthz("/admin/payments/settings"), h.page("settings"))
	group.GET("/payments/settings/form", mw.PageAuthz("/admin/payments/settings"), view.HTMLFragment, h.page("form"))
	group.GET("/payments/transactions", mw.PageAuthz("/admin/payments/transactions"), h.page("transactions"))
	group.GET("/payments/webhooks", mw.PageAuthz("/admin/payments/webhooks"), h.page("webhooks"))
	group.POST("/payments/settings/save", builtin.CasbinMiddlewareForPath("/admin/payments/settings/save"), view.HTMLFragment, h.Save)
	group.POST("/payments/settings/test", builtin.CasbinMiddlewareForPath("/admin/payments/settings/test"), view.HTMLFragment, h.Test)
}
