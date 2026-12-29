package carthttp

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go_wp/config"
	cartservice "go_wp/internal/module/cart/service"
	mailcontract "go_wp/internal/module/mail/contract"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/auth"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/utils"

	"go_wp/pkg/web"
)

// ResolveCookieSecret 解析购物车 Cookie 专用密钥。
func ResolveCookieSecret() string {
	sessionSecret := auth.SessionSecret()
	if strings.TrimSpace(sessionSecret) == "" {
		panic("会话密钥未初始化（auth 组件未 Init），购物车 cookie 无法签名")
	}
	if snap, err := config.Current(); err == nil && snap.Cart.CookieSecret != "" {
		return snap.Cart.CookieSecret
	}
	logger.Scene("init").Warn("未配置 cart.cookie_secret：购物车 cookie 签名回退到会话密钥，轮换 auth.session_secret 会同时影响它；建议配置独立密钥（openssl rand -hex 32）")
	return sessionSecret
}

// CartDeps 是 cart 模块唯一的装配依赖声明。
type CartDeps struct {
	Features projectcontract.FeatureReader

	SavedLists usercontract.SavedLists
	Platform   *platform.Platform

	Orders           ordercontract.OrderService
	Payments         paymentcontract.CheckoutPort
	Product          productcontract.PurchaseProductPort
	ModuleSettings   projectcontract.ModuleSettingsPort
	Sites            projectcontract.SiteReader
	Projects         projectcontract.ProjectLister
	Mail             mailcontract.MailService
	UserEmail        func(ctx context.Context, userID uint64) (string, error)
	PublicMiddleware []web.Middleware `wire:"visitorWrites"`
}

// CartModule 是 cart 模块的装配结果。
type CartModule struct {
	Service *cartservice.Service
	Deps    CartDeps
}

// NewCartModule 构造购物车模块并注入支付端口。
func NewCartModule(d CartDeps) *CartModule {
	if d.Orders == nil {
		panic("cart.NewCartModule 缺少 Orders：结账必须有订单服务端口")
	}
	if d.Product == nil {
		panic("cart.NewCartModule 缺少 Product：结账必须有商品快照端口")
	}
	if d.Payments == nil {
		panic("cart.NewCartModule 缺少 Payments：订货模式结账必须有支付端口")
	}
	cookieSecret := ResolveCookieSecret()
	svc := cartservice.NewService(
		d.Orders, d.Product,
		d.Payments, cookieSecret, d.ModuleSettings,
		d.Platform.DB, d.Mail, d.Features)
	if d.Sites != nil {
		sites := d.Sites
		svc.LinkSiteDomain(func(ctx context.Context, projectID, siteID string) (string, error) {
			site, err := sites.GetSite(ctx, projectID, siteID)
			if err != nil || site == nil {
				return "", err
			}
			return site.PrimaryDomain, nil
		})
	}
	svc.LinkUserEmail(d.UserEmail)
	svc.RegisterRecoverySequenceHandler()
	return &CartModule{
		Service: svc,
		Deps:    d,
	}
}

// Setup 挂载访客购物车入口。
func (m *CartModule) Setup() {
	if m == nil || m.Service == nil || m.Deps.Platform == nil || m.Deps.Platform.Router == nil {
		return
	}
	p := m.Deps.Platform
	g := p.Router.Scene("cart").Group("/api/site/cart", m.Deps.PublicMiddleware...)
	h := NewCartPublicHandle(m.Service)
	h.saved = cartservice.NewSavedService(m.Deps.SavedLists, m.Deps.Product, m.Deps.Features)
	const requestsPerMinute = 90
	ui := g.Group("/ui").Fragment()
	data := g.JSON()
	ui.GET("", web.NoStore, mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.View).Fragment("site/cart_rows.html")
	ui.GET("/count", web.NoStore, mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.View).Fragment("site/cart_count.html")
	ui.GET("/state", web.NoStore, mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.View).Fragment("site/cart_state.html")
	ui.GET("/summary", web.NoStore, mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.View).Fragment("site/cart_summary.html")
	ui.POST("/reorder", web.NoStore, mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute), h.Reorder).Fragment("site/order_reordered.html")
	ui.POST("/recent", web.NoStore, mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute), h.Recent).Fragment("site/recent_products.html")
	ui.GET("/saved", web.NoStore, mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.Saved).Fragment("site/saved_products.html")
	g.POST("/ui/saved", web.NoStore, mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute), h.ChangeSaved)
	data.GET("", web.NoStore, mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.View)
	// 后台「弃购购物车」列表页。
	if p.AdminPages != nil {
		ah := &CartAdminHandle{svc: m.Service, projects: m.Deps.Projects}
		adminPages := p.AdminPages.Scene("cart")
		adminPages.GET("/cart/abandoned", mw.PageAuthz("/admin/cart/abandoned"), ah.AbandonedCartsPage).Page().Name("admin.cart.abandoned")
		adminPages.Fragment().GET("/cart/abandoned/logs", mw.CasbinMiddlewareForPathAs("/admin/cart/abandoned", http.MethodGet), ah.RecoveryLogsDrawer).Name("admin.cart.abandonedLogs")
		adminPages.POST("/cart/abandoned/note", mw.CasbinMiddlewareForPathAs("/admin/cart/abandoned/email", http.MethodPost), ah.RecoveryNote).Name("admin.cart.abandonedNote")
		adminPages.SuccessFragment().POST("/cart/abandoned/settings/save", mw.CasbinMiddlewareForPath("/admin/cart/abandoned/settings/save"), ah.CartSettingsSave).Name("admin.cart.abandonedSettingsSave")
		adminPages.SuccessFragment().POST("/cart/abandoned/coupon", mw.CasbinMiddlewareForPath("/admin/cart/abandoned/coupon"), ah.RecoveryCoupon).Name("admin.cart.abandonedCoupon")
		adminPages.POST("/cart/abandoned/email", mw.CasbinMiddlewareForPath("/admin/cart/abandoned/email"), mw.CasbinMiddlewareForPathAs("/admin/cart/abandoned", http.MethodGet), ah.RecoveryEmail).Name("admin.cart.abandonedEmail")
	}
	// 同一操作的两种响应共用原有每 IP 限额，不因增加界面路径而另开桶。
	post := func(path string, handler any) {
		limit := mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute)
		data.POST(path, limit, handler)
		ui.POST(path, limit, handler)
	}
	ui.POST("/quote", mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute), h.Quote).Fragment("site/product_purchase_quote.html")
	post("/add", h.Add)
	post("/quantity", h.SetQuantity)
	post("/clear", h.Clear)
	ui.POST("/checkout/quote", mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute), h.CheckoutQuote).Fragment("site/checkout_quote.html")
	post("/checkout", h.Checkout)

}

// Tasks 交出购物车模块的后台定时任务（弃购自动挽回）。
func (m *CartModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil || m.Service == nil || m.Deps.Features == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{
		Name: "cart.abandoned_recovery",
		Start: func(ctx context.Context) func() {
			if utils.IsTestProcess() {
				return func() {}
			}
			return lifecycle.PeriodicTask{
				Interval: 10 * time.Minute,
				Timeout:  2 * time.Minute,
				Round: func(ctx context.Context) {
					projects := m.Deps.Features.FeatureProjects(projectcontract.FeatureRecovery)
					m.Service.RunAbandonedRecovery(ctx, projects)
				},
			}.Start(ctx)
		},
	}}
}
