package carthttp

import (
	"strings"
	"time"

	"go_wp/config"
	"go_wp/internal/appcore"
	cartservice "go_wp/internal/module/cart/service"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/auth"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

// ResolveCookieSecret 解析购物车 Cookie 专用密钥。
func ResolveCookieSecret() string {
	sessionSecret := auth.SessionSecret()
	if strings.TrimSpace(sessionSecret) == "" {
		panic("会话密钥未初始化（auth 组件未 Init），购物车 cookie 无法签名")
	}
	return resolvePurposeSecret("cart.cookie_secret", "购物车 cookie 签名", sessionSecret)
}

func resolvePurposeSecret(configKey, purpose, sessionSecret string) string {
	configured := ""
	if v, err := config.GetViper(); err == nil && v != nil {
		configured = strings.TrimSpace(v.GetString(configKey))
	}
	if configured != "" {
		return configured
	}
	logger.Scene("init").Warn("未配置 " + configKey + "：" + purpose + "回退到会话密钥，轮换 auth.session_secret 会同时影响它；建议配置独立密钥（openssl rand -hex 32）")
	return sessionSecret
}

// CartDeps 是 cart 模块唯一的装配依赖声明。
type CartDeps struct {
	Core *appcore.Core

	Orders           ordercontract.OrderService
	Payments         paymentcontract.CheckoutPort
	Product          productcontract.VariantSnapshotPort
	Availability     productcontract.VariantAvailabilityLookupPort
	Membership       membershipcontract.Reader
	ShippingPolicy   projectcontract.ShippingPolicyReader
	PublicMiddleware []gin.HandlerFunc
}

// CartModule 是 cart 模块的装配结果。
type CartModule struct {
	Service *cartservice.Service
	Deps    CartDeps
}

// NewCartModule 构造购物车模块并注入支付端口。
func NewCartModule(d CartDeps) *CartModule {
	cookieSecret := ResolveCookieSecret()
	return &CartModule{
		Service: cartservice.NewService(
			d.Orders, d.Product, d.Availability,
			d.Payments, cookieSecret,
			d.Membership, d.ShippingPolicy,
		),
		Deps: d,
	}
}

// Setup 挂载访客购物车入口。
func (m *CartModule) Setup() {
	if m == nil || m.Service == nil || m.Deps.Core == nil || m.Deps.Core.Platform == nil || m.Deps.Core.Router == nil {
		return
	}
	p := m.Deps.Core.Platform
	g := mw.NewRouteGroupIn(p.Registry, p.Router.Group("/api/site/cart", m.Deps.PublicMiddleware...))
	h := NewCartPublicHandle(m.Service)
	const requestsPerMinute = 90
	g.GET("", mw.RequestRateLimitMiddleware(requestsPerMinute, time.Minute), h.View)
	ui := g.Group("/ui", view.HTMLFragment)
	// 同一操作的两种响应共用原有每 IP 限额，不因增加界面路径而另开桶。
	post := func(path string, handler gin.HandlerFunc) {
		limit := mw.OperationRateLimitMiddleware(requestsPerMinute, time.Minute)
		g.POST(path, limit, handler)
		ui.POST(path, limit, handler)
	}
	post("/add", h.Add)
	post("/quantity", h.SetQuantity)
	post("/clear", h.Clear)
	post("/checkout", h.Checkout)

}
