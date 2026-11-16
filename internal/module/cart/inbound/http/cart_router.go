package carthttp

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go_wp/internal/middleware/builtin"

	"go_wp/config"
	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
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
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/wiring"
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

func init() {
	wiring.Register[cartcontract.CartService](cartcontract.CapCartService, SetupCartRoutes)
}

// SetupCartRoutes 是购物车模块唯一入口：解析自身密钥、用订单 / 商品 / 可用量构造服务，
// 挂支付回调与访客购物车路由。
//
// 购物车 cookie 与支付回调各用独立密钥；没配置就回退到会话密钥并告警（轮换
// auth.session_secret 会同时影响它们）。会员身份与运费规则会反向取用本模块，
// 延迟到 Resolve 阶段接线。
func SetupCartRoutes(caps *wiring.Caps) cartcontract.CartService {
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

	// 支付回调（第三方回跳，按签名验）与访客购物车面（会话 + CSRF）。
	SetupCartCallbackRoute(wiring.Router(caps), svc)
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

	caps.Provide(cartcontract.CapCartService, svc)
	return svc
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
