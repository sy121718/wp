package carthttp

import (
	"strings"

	"go_wp/config"
	cartcontract "go_wp/internal/module/cart/contract"
	mockpaypal "go_wp/internal/module/cart/outbound/mockpaypal"
	cartservice "go_wp/internal/module/cart/service"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userhttp "go_wp/internal/module/user/inbound/http"
	"go_wp/pkg/auth"
	"go_wp/pkg/logger"
	"go_wp/pkg/wiring"
)

// Assemble 是购物车模块的装配入口：解析自身密钥、用订单 / 商品 / 可用量构造服务，
// 挂支付回调与访客购物车路由，交出购物车能力。
//
// 购物车 cookie 与支付回调各用独立密钥；没配置就回退到会话密钥并告警（轮换
// auth.session_secret 会同时影响它们）。会员身份与运费规则是注入型依赖（这两个
// 模块在本模块之后装配），延迟到 Resolve 阶段接线。
func Assemble(caps *wiring.Caps) {
	sessionSecret := auth.SessionSecret()
	if strings.TrimSpace(sessionSecret) == "" {
		panic("会话密钥未初始化（auth 组件未 Init），购物车 cookie 无法签名")
	}

	cartCookieSecret := resolvePurposeSecret("cart.cookie_secret", "购物车 cookie 签名", sessionSecret)
	paymentCallbackSecret := resolvePurposeSecret("cart.payment_callback_secret", "支付回调验签", sessionSecret)

	orders := wiring.Must[ordercontract.OrderService](caps, ordercontract.CapOrderService)
	products := wiring.Must[productcontract.ProductService](caps, productcontract.CapProductService)
	availability, ok := products.(productcontract.VariantAvailabilityLookupPort)
	if !ok {
		panic("商品模块未实现变体可用量查询端口（VariantAvailabilityLookupPort）")
	}
	users := wiring.Must[usercontract.UserService](caps, usercontract.CapUserService)

	svc := cartservice.NewService(orders, products, availability, mockpaypal.New(paymentCallbackSecret), cartCookieSecret)
	caps.Provide(cartcontract.CapCartService, svc)

	// 支付回调（第三方回跳，按签名验）与访客购物车面（会话 + CSRF）。
	SetupCartRoutes(wiring.Router(caps), svc)
	SetupCartPublicRoutes(wiring.RouteRegistry(caps), wiring.Router(caps), svc,
		userhttp.VisitorIdentityMiddleware(users), userhttp.VisitorCSRFMiddleware())

	// 会员身份：购物车预估价按等级折扣（可选）。
	wiring.Opt[membershipcontract.Reader](caps, membershipcontract.CapMembershipService,
		"购物车会员折扣", func(reader membershipcontract.Reader) error {
			svc.SetMembershipReader(reader)
			return nil
		})

	// 运费规则：结算运费来自工程模块的站点级规则（可选，缺了运费恒为 0）。
	wiring.Opt[projectcontract.ShippingPolicyReader](caps, projectcontract.CapProjectService,
		"结算运费规则", func(reader projectcontract.ShippingPolicyReader) error {
			svc.SetShippingPolicyReader(reader)
			return nil
		})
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
