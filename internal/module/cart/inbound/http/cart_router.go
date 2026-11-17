package carthttp

import (
	"strings"
	"time"

	"go_wp/config"
	"go_wp/internal/middleware/builtin"
	"go_wp/internal/module/cart/outbound/mockpaypal"
	cartservice "go_wp/internal/module/cart/service"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/pkg/auth"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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
	if v, err := config.GetViper(); err == nil && v != nil {
		configured = strings.TrimSpace(v.GetString(configKey))
	}
	if configured != "" {
		return configured
	}
	logger.Scene("init").Warn("未配置 " + configKey + "：" + purpose + "回退到会话密钥，轮换 auth.session_secret 会同时影响它；建议配置独立密钥（openssl rand -hex 32）")
	return sessionSecret
}

// CartConfig 是 cart 模块构造自身所需的依赖。
type CartConfig struct {
	Orders         ordercontract.OrderService
	Product        productcontract.VariantSnapshotPort
	Availability   productcontract.VariantAvailabilityLookupPort
	Membership     membershipcontract.Reader
	ShippingPolicy projectcontract.ShippingPolicyReader
}

// CartModule 是 cart 模块的装配结果。
type CartModule struct {
	Service *cartservice.Service
}

// NewCartModule 构造 cart 服务；两个密钥由模块入口自行解析。
func NewCartModule(c CartConfig) *CartModule {
	cookieSecret, callbackSecret := ResolveSecrets()
	return &CartModule{Service: cartservice.NewService(
		c.Orders, c.Product, c.Availability,
		mockpaypal.New(callbackSecret), cookieSecret,
		c.Membership, c.ShippingPolicy,
	)}
}

// CartSetupDeps 是挂载 cart 入口时需要的平台句柄。
type CartSetupDeps struct {
	*platform.Platform

	Users usercontract.UserService
}

// Setup 是 cart 模块唯一入口：访客公开面与支付回调都在这里挂。
func (m *CartModule) Setup(d CartSetupDeps) {
	if d.Platform == nil || m == nil || m.Service == nil || d.Router == nil {
		return
	}
	g := mw.NewRouteGroupIn(d.Registry, d.Router.Group("/api/site/cart",
		userhttp.VisitorIdentityMiddleware(d.Users), userhttp.VisitorCSRFMiddleware()))
	g.Use(builtin.RequestRateLimitMiddleware(90, time.Minute))
	h := NewCartPublicHandle(m.Service)
	g.GET("", h.View)
	g.POST("/add", h.Add)
	g.POST("/quantity", h.SetQuantity)
	g.POST("/clear", h.Clear)
	g.POST("/checkout", h.Checkout)

	d.Router.POST("/payment/callback", NewCallbackHandle(m.Service).PaymentCallback)
}
