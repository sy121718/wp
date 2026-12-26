package carthttp

import (
	"context"
	"strings"
	"time"

	"go_wp/config"
	cartservice "go_wp/internal/module/cart/service"
	mailcontract "go_wp/internal/module/mail/contract"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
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
	Platform *platform.Platform

	Orders           ordercontract.OrderService
	Payments         paymentcontract.CheckoutPort
	Product          productcontract.VariantSnapshotPort
	Membership       membershipcontract.Reader
	ShippingPolicy   projectcontract.ShippingPolicyReader
	ModuleSettings   projectcontract.ModuleSettingsPort
	Sites            projectcontract.SiteReader
	Projects         projectcontract.ProjectLister
	Mail             mailcontract.MailService
	UserEmail        func(ctx context.Context, userID uint64) (string, error)
	PublicMiddleware []web.Middleware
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
		d.Payments, cookieSecret,
		d.Membership, d.ShippingPolicy,
		d.Platform.DB, d.Mail,
	)
	svc.LinkModuleSettings(d.ModuleSettings)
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
	const requestsPerMinute = 90
	ui := g.Group("/ui").Fragment()
	data := g.JSON()
	data.GET("", web.NoStore, mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.View)
	// 后台「弃购购物车」列表页。
	if p.AdminPages != nil {
		ah := &CartAdminHandle{svc: m.Service, projects: m.Deps.Projects}
		adminPages := p.AdminPages.Scene("cart")
		adminPages.GET("/cart/abandoned", mw.PageAuthz("/admin/cart/abandoned"), ah.AbandonedCartsPage).Page().Name("admin.cart.abandoned")
		adminPages.SuccessFragment().POST("/cart/abandoned/settings/save", mw.CasbinMiddlewareForPath("/admin/cart/abandoned/settings/save"), ah.CartSettingsSave).Name("admin.cart.abandonedSettingsSave")
		adminPages.SuccessFragment().POST("/cart/abandoned/coupon", mw.CasbinMiddlewareForPath("/admin/cart/abandoned/coupon"), ah.RecoveryCoupon).Name("admin.cart.abandonedCoupon")
		adminPages.SuccessFragment().POST("/cart/abandoned/email", mw.CasbinMiddlewareForPath("/admin/cart/abandoned/email"), ah.RecoveryEmail).Name("admin.cart.abandonedEmail")
	}
	// 同一操作的两种响应共用原有每 IP 限额，不因增加界面路径而另开桶。
	post := func(path string, handler any) {
		limit := mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute)
		data.POST(path, limit, handler)
		ui.POST(path, limit, handler)
	}
	post("/add", h.Add)
	post("/quantity", h.SetQuantity)
	post("/clear", h.Clear)
	post("/checkout", h.Checkout)

}

// Tasks 交出购物车模块的后台定时任务（弃购自动挽回）。
func (m *CartModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil || m.Service == nil || m.Deps.Projects == nil {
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
					projects, err := m.Deps.Projects.List(ctx)
					if err != nil {
						logger.Scene("cart").Error(err, "弃购自动挽回：读取工程列表失败")
						return
					}
					m.Service.RunAbandonedRecovery(ctx, projects)
				},
			}.Start(ctx)
		},
	}}
}
