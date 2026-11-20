package userhttp

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	usermcp "go_wp/internal/module/user/inbound/mcp"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/facing"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// setupUserRoutes 挂访客面与后台客户 API；它只由 Setup 调用。
//
// 会话 CookieStore 与访问守卫登录探针是**启动期的包级状态**，已改成启动层显式调用
// （SetupVisitorSessionStore / SetVisitorLoginProbe），不在这里顺手装。
func setupUserRoutes(engine *gin.Engine, api *mw.RouteGroup, svc *userservice.Service) {
	if svc == nil {
		return
	}
	h := NewHandle(svc)
	setupSiteUserRoutes(engine, h)

	// *userservice.Service 对 CustomerAdminPort 的实现由 service 包的编译期断言保证，
	// 这里直接传，不再做运行期断言。
	setupCustomerAdminRoutes(api, svc)
}

// setupCustomerAdminRoutes 挂后台客户 JSON 接口；它只由 Setup 调用。
func setupCustomerAdminRoutes(rg *mw.RouteGroup, svc usercontract.CustomerAdminPort) {
	if rg == nil || svc == nil {
		return
	}
	h := NewCustomerHandle(svc)
	g := rg.Group("/customer")
	g.GET("/list", h.ListCustomers)
	g.GET("/get", h.GetCustomer)
	g.POST("/status", pageview.HTMLFragment, h.SetCustomerStatus)
	g.POST("/unlock", pageview.HTMLFragment, h.UnlockCustomer)
	g.POST("/bulk-status", pageview.HTMLFragment, h.BulkCustomerStatus)
	g.POST("/bulk-unlock", pageview.HTMLFragment, h.BulkCustomerUnlock)
}

const (
	userSensitiveRateLimit  = 10
	userSensitiveRateWindow = time.Minute
)

func setupSiteUserRoutes(engine *gin.Engine, h *Handle) {
	if engine == nil || h == nil {
		return
	}
	api := mw.NewRouteGroup(engine.Group("/api/site/user", attachUserSession(h.svc), VisitorCSRFMiddleware()))
	api.GET("/session", h.SiteSession)
	ui := api.Group("/ui", pageview.HTMLFragment)
	own := api.Group("", requireSiteUser())
	ownUI := ui.Group("", requireSiteUser())
	own.GET("/account", h.SiteAccount)
	own.GET("/sessions", h.SiteDevices)

	// 两种出口共用同一条业务处理链；只有界面组声明局部 HTML。
	post := func(data *mw.RouteGroup, fragment *mw.RouteGroup, path string, handlers ...gin.HandlerFunc) {
		data.POST(path, handlers...)
		fragment.POST(path, handlers...)
	}
	post(api, ui, "/login", mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow), h.SiteLogin)
	post(api, ui, "/register", mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow), h.SiteRegister)
	post(api, ui, "/forgot", mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow), h.SiteForgot)
	post(api, ui, "/activate", mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow), h.SiteActivate)
	post(api, ui, "/resend", mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow), h.SiteResendActivation)
	post(api, ui, "/reset", mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow), h.SiteReset)
	post(api, ui, "/logout", h.SiteLogout)
	post(own, ownUI, "/account/profile", h.SiteUpdateProfile)
	post(own, ownUI, "/account/preference", h.SiteUpdatePreference)
	post(own, ownUI, "/account/password", mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow), h.SiteChangePassword)
	post(own, ownUI, "/sessions/revoke", h.SiteRevokeDevice)
	post(own, ownUI, "/sessions/revoke-others", h.SiteRevokeOtherDevices)
}

func requireSiteUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		if siteUserID(c) == 0 {
			pageview.FailScene(c, "user", userenums.Err(userenums.ErrNotLoggedIn))
			c.Abort()
			return
		}
		c.Next()
	}
}

func siteUserID(c *gin.Context) uint64 {
	if session := currentSession(c); session != nil {
		return session.UserID
	}
	return 0
}

func (h *Handle) saveSiteLogin(c *gin.Context, token string, remember bool) error {
	if err := writeUserToken(c, token, remember); err != nil {
		_ = h.svc.Logout(c.Request.Context(), token)
		return err
	}
	csrf, err := builtin.RotateCSRFTokenWith(c, userCSRFStore{})
	if err != nil {
		_ = h.svc.Logout(c.Request.Context(), token)
		_ = clearUserSession(c)
		return err
	}
	c.Header("X-CSRF-Token", csrf)
	return nil
}

func (h *Handle) changeSitePasswordSession(c *gin.Context, req *userdto.ChangePasswordReq) error {
	if err := h.svc.ChangePassword(c.Request.Context(), req); err != nil {
		return err
	}
	return clearUserSession(c)
}

// SetupVisitorSessionStore 建立访客会话 CookieStore（原包级副作用的显式入口）。
//
// 必须在注册访客路由之前调用：store 是包内唯一的会话读写通道。
func SetupVisitorSessionStore() error { return setupUserCookieStore() }

// SetVisitorLoginProbe 把访客会话读成「是否已登录」，供访问守卫判断登录态。
//
// 这是启动期的一次性接线（守卫在中间件包里等它），所以由启动层调用而不是路由装配。
func SetVisitorLoginProbe(svc usercontract.UserService) {
	builtin.SetAccessGuardLoginProbe(visitorLoginProbe(svc))
}

func visitorLoginProbe(svc usercontract.UserService) func(*gin.Context) bool {
	if svc == nil {
		return nil
	}
	store, err := auth.NamedCookieStore(userSessionCookieName)
	if err != nil {
		return nil
	}
	return func(c *gin.Context) bool {
		if c == nil || c.Request == nil {
			return false
		}
		sess, serr := store.Get(c.Request, userSessionCookieName)
		if serr != nil {
			return false
		}
		raw, ok := sess.Values[userSessionTokenKey].(string)
		if !ok {
			return false
		}
		token := strings.TrimSpace(raw)
		if token == "" {
			return false
		}
		id, ok := svc.ResolveVisitorID(c.Request.Context(), token)
		return ok && id != 0
	}
}

// UserConfig 是 user 模块构造自身所需的依赖。
type UserConfig struct {
	DB *gorm.DB

	Mail     usercontract.MailSender
	SiteName string
}

// UserModule 是 user 模块的装配结果。
type UserModule struct {
	Service *userservice.Service
}

// NewUserModule 构造 user 服务。
func NewUserModule(c UserConfig) *UserModule {
	return &UserModule{Service: userservice.NewService(c.DB, c.Mail, c.SiteName)}
}

// UserSetupDeps 是挂载 user 入口时需要的平台句柄与客户页读口。
type UserSetupDeps struct {
	*platform.Platform

	Orders          ordercontract.CustomerOrderSummaryReader
	Growth          ordercontract.CustomerGrowthReader
	Segments        ordercontract.CustomerSegmentReader
	Rfm             ordercontract.CustomerRfmReader
	Cohort          ordercontract.CustomerCohortReader
	Projects        projectcontract.ProjectService
	Membership      membershipcontract.Reader
	MembershipAdmin membershipcontract.AssignmentAdminPort
	MembershipTiers membershipcontract.TierAdminPort
}

// Setup 是 user 模块唯一入口：访客会话、访客面、后台 API、客户页面与工具都从这里挂。
func (m *UserModule) Setup(d UserSetupDeps) error {
	if err := SetupVisitorSessionStore(); err != nil {
		return err
	}
	setupUserRoutes(d.Router, d.API, m.Service)
	SetVisitorLoginProbe(m.Service)
	setupCustomerPages(d.AdminPages, m.Service, d.Orders, d.Projects, d.Membership,
		d.Growth, d.Segments, d.Rfm, d.Cohort, d.MembershipAdmin, d.MembershipTiers)
	if d.Tools != nil {
		if err := m.RegisterTools(d.Tools); err != nil {
			return err
		}
	}
	return nil
}

// setupCustomerPages 挂客户后台页面；它只由 Setup 调用。
func setupCustomerPages(pages *gin.RouterGroup,
	users usercontract.CustomerAdminPort,
	orders ordercontract.CustomerOrderSummaryReader,
	projects projectcontract.ProjectService,
	membership membershipcontract.Reader,
	growth ordercontract.CustomerGrowthReader,
	segments ordercontract.CustomerSegmentReader,
	rfm ordercontract.CustomerRfmReader,
	cohort ordercontract.CustomerCohortReader,
	membershipAdmin membershipcontract.AssignmentAdminPort,
	membershipTiers membershipcontract.TierAdminPort) {
	if pages == nil {
		return
	}

	h := NewCustomerPageHandle(users, orders, projects, CustomerPagePorts{
		Membership:      membership,
		Growth:          growth,
		Segments:        segments,
		Rfm:             rfm,
		Cohort:          cohort,
		MembershipAdmin: membershipAdmin,
		MembershipTiers: membershipTiers,
	})

	pages.GET("/customers",
		mw.PageAuthz("/api/customer/list"),
		h.CustomersPage)

	pages.GET("/customers/overview",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerOverviewPage)

	pages.GET("/customers/rfm",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerRfmPage)

	pages.GET("/customers/cohort",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerCohortPage)

	pages.GET("/customers/detail",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerDetailPage)
}

// RegisterTools 把 user 的 MCP 工具注册到应用工具表。
func (m *UserModule) RegisterTools(reg *mcp.Registry) error {
	return usermcp.RegisterCustomerTools(reg, m.Service)
}

// VisitorCSRFMiddleware 签发或校验访客令牌；会话与个人响应（含失败）均不可缓存。
func VisitorCSRFMiddleware() gin.HandlerFunc {
	check := builtin.CSRFMiddlewareWith(userCSRFStore{})
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		token, err := builtin.EnsureCSRFTokenWith(c, userCSRFStore{})
		if err != nil {
			pageview.FailStatus(c, http.StatusInternalServerError, "user", facing.New(userenums.ErrInternal))
			c.Abort()
			return
		}
		c.Set(usercontract.VisitorCSRFContextKey, token)
		c.Header("X-CSRF-Token", token)
		check(c)
	}
}
