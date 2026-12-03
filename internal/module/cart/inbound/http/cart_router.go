package carthttp

import (
	"strings"
	"time"

	"go_wp/config"
	"go_wp/internal/appcore"
	"go_wp/internal/module/cart/outbound/mockpaypal"
	cartservice "go_wp/internal/module/cart/service"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/auth"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

// ResolveSecrets 解析购物车自己的两个密钥；没配置就回退到会话密钥并告警
// （轮换 auth.session_secret 会同时让购物车 cookie 与支付回调验签失效）。
func ResolveSecrets() (cookieSecret, paymentCallbackSecret string) {
	sessionSecret := auth.SessionSecret()
	if strings.TrimSpace(sessionSecret) == "" {
		panic("会话密钥未初始化（auth 组件未 Init），购物车 cookie 无法签名")
	}
	return resolvePurposeSecret("cart.cookie_secret", "购物车 cookie 签名", sessionSecret),
		resolvePurposeSecret("cart.payment_callback_secret", "支付回调验签", sessionSecret)
}

// resolvePurposeSecret 取专用密钥；没配置就回退到会话密钥并留下装配告警。
//
// 回退不是等价物：轮换 auth.session_secret 会同时让购物车 cookie 与支付回调验签
// 失效，所以这里显式记一条建议单独配置密钥的日志。
func resolvePurposeSecret(configKey, purpose, sessionSecret string) string {
	configured := ""
	if snap, err := config.Current(); err == nil && snap != nil {
		switch configKey {
		case "cart.cookie_secret":
			configured = snap.Cart.CookieSecret
		case "cart.payment_callback_secret":
			configured = snap.Cart.PaymentCallbackSecret
		}
	}
	if configured == "" {
		if v, err := config.GetViper(); err == nil && v != nil {
			configured = strings.TrimSpace(v.GetString(configKey))
		}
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

// NewCartModule 构造 cart 服务；两个密钥由模块入口自行解析。
func NewCartModule(d CartDeps) *CartModule {
	cookieSecret, callbackSecret := ResolveSecrets()
	return &CartModule{
		Service: cartservice.NewService(
			d.Orders, d.Product, d.Availability,
			mockpaypal.New(callbackSecret), cookieSecret,
			d.Membership, d.ShippingPolicy,
		),
		Deps: d,
	}
}

// Setup 是 cart 模块唯一入口：访客公开面与支付回调都在这里挂。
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

	p.Router.POST("/payment/callback", NewCallbackHandle(m.Service).PaymentCallback)
}
