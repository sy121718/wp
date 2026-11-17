package carthttp

import (
	"io"
	"net/http"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"

	"github.com/gin-gonic/gin"

	"go_wp/config"
	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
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
	"go_wp/pkg/response"
)

const maxCallbackBody = 64 << 10

type CallbackHandle struct {
	svc cartcontract.CartService
}

func NewCallbackHandle(svc cartcontract.CartService) *CallbackHandle {
	return &CallbackHandle{svc: svc}
}

func (h *CallbackHandle) PaymentCallback(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxCallbackBody))
	if err != nil {
		response.ErrorWithMessage(c, http.StatusBadRequest, cartenums.ErrInvalidParam)
		return
	}
	headers := make(map[string]string, len(c.Request.Header))
	for k, v := range c.Request.Header {
		if len(v) == 0 {
			continue
		}

		headers[strings.ToLower(k)] = v[0]
	}
	res, serr := h.svc.HandlePaymentCallback(c.Request.Context(), &cartdto.PaymentCallbackReq{

		ProjectID: strings.TrimSpace(c.Query("projectId")),
		Headers:   headers,
		RawBody:   raw,
	})
	if serr != nil {

		if msg := callbackErrorKey(serr.Error()); msg != "" {
			response.ErrorWithMessage(c, http.StatusBadRequest, msg)
		} else {
			logger.Scene("cart").Error(serr, "支付回调处理失败")
			response.ErrorWithMessage(c, http.StatusBadRequest, cartenums.ErrInternal)
		}
		return
	}
	response.SuccessWithMessage(c, cartenums.MsgCallbackReceived, res)
}

func callbackErrorKey(raw string) string {
	msg := strings.TrimSpace(raw)
	for _, key := range []string{
		cartenums.ErrCallbackSignature,
		cartenums.ErrCallbackOrderMissing,
		cartenums.ErrCallbackAmountMismatch,
		cartenums.ErrPaymentFailed,
	} {
		if msg == key || strings.HasPrefix(msg, key+"：") || strings.HasPrefix(msg, key+":") {
			return key
		}
	}
	return ""
}

// SetupCartCallbackRoute 挂第三方支付回调（按签名验，不要求登录）。
func SetupCartCallbackRoute(router *gin.Engine, svc cartcontract.CartService) {
	if router == nil || svc == nil {
		return
	}
	h := NewCallbackHandle(svc)
	router.POST("/payment/callback", h.PaymentCallback)
}

func SetupCartPublicRoutes(reg *mw.Registry, router *gin.Engine, svc cartcontract.CartService, middleware ...gin.HandlerFunc) {
	if router == nil || svc == nil {
		return
	}
	g := mw.NewRouteGroupIn(reg, router.Group("/api/site/cart", middleware...))
	g.Use(builtin.RequestRateLimitMiddleware(90, time.Minute))
	h := NewCartPublicHandle(svc)
	g.GET("", h.View)
	g.POST("/add", h.Add)
	g.POST("/quantity", h.SetQuantity)
	g.POST("/clear", h.Clear)
	g.POST("/checkout", h.Checkout)
}

// SetupCartRoutes 挂访客购物车 API；服务由应用启动层构造（订单 / 商品 / 可用量 /
// 支付网关 / 会员 / 运费规则都在构造函数里给齐）。
func SetupCartRoutes(router *gin.Engine, registry *mw.Registry,
	svc cartcontract.CartService, users usercontract.UserService) {
	if router == nil || svc == nil {
		return
	}
	SetupCartPublicRoutes(registry, router, svc,
		userhttp.VisitorIdentityMiddleware(users), userhttp.VisitorCSRFMiddleware())
}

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
	Router   *gin.Engine
	Registry *mw.Registry
	Users    usercontract.UserService
}

// Setup 挂载购物车公开面与支付回调。
func (m *CartModule) Setup(d CartSetupDeps) {
	SetupCartRoutes(d.Router, d.Registry, m.Service, d.Users)
	SetupCartCallbackRoute(d.Router, m.Service)
}
