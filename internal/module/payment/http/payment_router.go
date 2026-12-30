package paymenthttp

import (
	"go_wp/config"
	giftcardcontract "go_wp/internal/module/giftcard/contract"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/internal/module/payment/outbound/drivers"
	"go_wp/internal/module/payment/service"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"time"
)

// PaymentDeps 定义支付模块的装配依赖。
type PaymentDeps struct {
	GiftCards        giftcardcontract.Reader
	Platform         *platform.Platform
	Projects         projectcontract.ProjectReader
	CipherSecret     string `wire:"secret"`
	Orders           ordercontract.PaymentLedger
	PublicMiddleware []web.Middleware `wire:"visitorIdentity"`
}

// PaymentModule 包含支付服务和入口依赖。
type PaymentModule struct {
	Service *paymentservice.Service
	Deps    PaymentDeps
}

// NewPaymentModule 构造按工程隔离的支付服务。
func NewPaymentModule(d PaymentDeps) *PaymentModule {
	mode := ""
	if snap, err := config.Current(); err == nil && snap != nil {
		mode = snap.Server.Mode
	}
	return &PaymentModule{Service: paymentservice.NewService(d.Platform.DB, d.Orders, drivers.AllForMode(mode), d.CipherSecret), Deps: d}
}

// Setup 挂载公开支付入口与后台运营页面。
func (m *PaymentModule) Setup() {
	p := m.Deps.Platform
	h := &paymentHandle{giftCards: m.Deps.GiftCards, service: m.Service, projects: m.Deps.Projects}
	limit := mw.RequestRateLimitMiddleware(90, time.Minute)
	g := p.Router.Group("/api/site").Scene("payment")
	checkout := g.Group("", web.NoStore)
	visitor := checkout.Group("", m.Deps.PublicMiddleware...)
	visitor.JSON().GET("/checkout/payment-methods", limit, h.Methods)
	visitor.Page().GET("/payments/mock/:projectId/:channelCode", limit, h.MockCashier)
	visitor.Page().POST("/payments/mock/complete", limit, h.MockComplete)
	checkout.Page().GET("/payments/return/:projectId/:channelCode", limit, h.Return)
	g.JSON().POST("/payments/webhook/:projectId/:channelCode", limit, h.Webhook)
	g.JSON().POST("/payments/external/report", limit, h.Report)
	if p.AdminPages != nil {
		setupAdmin(p.AdminPages, h)
	}
}

func setupAdmin(group *web.Router, h *paymentHandle) {
	group = group.Scene("payment")
	group.GET("/payments/settings", mw.PageAuthz("/admin/payments/settings"), h.page("settings"))
	group.Fragment().GET("/payments/settings/form", mw.PageAuthzAs("/admin/payments/settings/save", "POST"), mw.PageAuthz("/admin/payments/settings"), h.page("form"))
	group.GET("/payments/transactions", mw.PageAuthz("/admin/payments/transactions"), h.page("transactions"))
	group.GET("/payments/webhooks", mw.PageAuthz("/admin/payments/webhooks"), h.page("webhooks"))
	// 只读详情抽屉：复用各自列表页的鉴权对象，不新造权限码。
	group.Fragment().GET("/payments/transactions/detail", mw.PageAuthz("/admin/payments/transactions"), h.detail("transaction"))
	group.Fragment().GET("/payments/webhooks/detail", mw.PageAuthz("/admin/payments/webhooks"), h.detail("webhook"))
	group.POST("/payments/settings/save", mw.CasbinMiddlewareForPath("/admin/payments/settings/save"), h.Save)
	group.POST("/payments/settings/test", mw.CasbinMiddlewareForPath("/admin/payments/settings/test"), h.Test)
}
