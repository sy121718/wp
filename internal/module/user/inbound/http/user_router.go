package userhttp

import (
	"net/http"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"
	membershipcontract "go_wp/internal/module/membership/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// setupUserRoutes 挂访客面与后台客户 API；它只由 Setup 调用。
//
// 会话 CookieStore 与访问守卫登录探针是**启动期的包级状态**，已改成启动层显式调用
// （SetupVisitorSessionStore / SetVisitorLoginProbe），不在这里顺手装。
func setupUserRoutes(engine *web.Router, api *web.Router, svc *userservice.Service, publicMW []web.Middleware) {
	if svc == nil {
		return
	}
	h := NewHandle(svc)
	setupSiteUserRoutes(engine, h, publicMW)

	// *userservice.Service 对 CustomerAdminPort 的实现由 service 包的编译期断言保证，
	// 这里直接传，不再做运行期断言。
	setupCustomerAdminRoutes(api, svc)
}

// setupCustomerAdminRoutes 挂后台客户 JSON 接口；它只由 Setup 调用。
func setupCustomerAdminRoutes(rg *web.Router, svc usercontract.CustomerAdminPort) {
	if rg == nil || svc == nil {
		return
	}
	h := NewCustomerHandle(svc)
	g := rg.Group("/customer").Scene(userCustomerErrScene)
	g.JSON().GET("/list", h.ListCustomers)
	g.JSON().GET("/get", h.GetCustomer)
	g.Fragment().POST("/create", h.CreateCustomer)
	g.Fragment().POST("/status", h.SetCustomerStatus)
	g.Fragment().POST("/unlock", h.UnlockCustomer)
	g.Fragment().POST("/bulk-status", h.BulkCustomerStatus)
	g.Fragment().POST("/bulk-unlock", h.BulkCustomerUnlock)
}

const (
	userSensitiveRateLimit  = 10
	userSensitiveRateWindow = time.Minute
)

func setupSiteUserRoutes(engine *web.Router, h *Handle, publicMW []web.Middleware) {
	if engine == nil || h == nil {
		return
	}
	mwChain := make([]web.Middleware, 0, len(publicMW)+2)
	mwChain = append(mwChain, publicMW...)
	mwChain = append(mwChain, attachUserSession(h.svc), VisitorCSRFMiddleware())
	api := engine.Group("/api/site/user", mwChain...).Scene(userErrScene)
	ui := api.Group("/ui").Fragment()
	jsonAPI := api.JSON()
	jsonAPI.GET("/session", h.SiteSession)
	own := jsonAPI.Group("", requireSiteUser())
	ownUI := ui.Group("", requireSiteUser())
	own.GET("/account", h.SiteAccount)
	own.GET("/sessions", h.SiteDevices)

	// 两个出口共用同一条业务处理链（含同一份每 IP 配额）：每个操作只建一个限流实例。
	limitFor := func() web.Middleware {
		return mw.OperationRateLimitMiddleware(userSensitiveRateLimit, userSensitiveRateWindow)
	}
	loginLimit, registerLimit := limitFor(), limitFor()
	forgotLimit, activateLimit := limitFor(), limitFor()
	resendLimit, resetLimit := limitFor(), limitFor()
	passwordLimit := limitFor()
	jsonAPI.POST("/login", loginLimit, h.SiteLogin)
	ui.POST("/login", loginLimit, h.SiteLogin)
	jsonAPI.POST("/register", registerLimit, h.SiteRegister)
	ui.POST("/register", registerLimit, h.SiteRegister)
	jsonAPI.POST("/forgot", forgotLimit, h.SiteForgot)
	ui.POST("/forgot", forgotLimit, h.SiteForgot)
	jsonAPI.POST("/activate", activateLimit, h.SiteActivate)
	ui.POST("/activate", activateLimit, h.SiteActivate)
	jsonAPI.POST("/resend", resendLimit, h.SiteResendActivation)
	ui.POST("/resend", resendLimit, h.SiteResendActivation)
	jsonAPI.POST("/reset", resetLimit, h.SiteReset)
	ui.POST("/reset", resetLimit, h.SiteReset)
	jsonAPI.POST("/logout", h.SiteLogout)
	ui.POST("/logout", h.SiteLogout)
	own.POST("/account/profile", h.SiteUpdateProfile)
	ownUI.POST("/account/profile", h.SiteUpdateProfile)
	own.POST("/account/preference", h.SiteUpdatePreference)
	ownUI.POST("/account/preference", h.SiteUpdatePreference)
	own.POST("/account/password", passwordLimit, h.SiteChangePassword)
	ownUI.POST("/account/password", passwordLimit, h.SiteChangePassword)
	own.POST("/sessions/revoke", h.SiteRevokeDevice)
	ownUI.POST("/sessions/revoke", h.SiteRevokeDevice)
	own.POST("/sessions/revoke-others", h.SiteRevokeOtherDevices)
	ownUI.POST("/sessions/revoke-others", h.SiteRevokeOtherDevices)
}

func requireSiteUser() web.Middleware {
	return func(c *web.Ctx) {
		if siteUserID(c) == 0 {
			pageview.FailScene(c, "user", userenums.Err(userenums.ErrNotLoggedIn))
			c.Abort()
			return
		}
		c.Next()
	}
}

func siteUserID(c *web.Ctx) uint64 {
	if session := currentSession(c); session != nil {
		return session.UserID
	}
	return 0
}

func (h *Handle) saveSiteLogin(c *web.Ctx, token string, remember bool) error {
	if err := writeUserToken(c, token, remember); err != nil {
		if logoutErr := h.svc.Logout(c.Request().Context(), token); logoutErr != nil {
			logger.Scene("user").Error(logoutErr, "登录写会话失败后回滚登出失败")
		}
		return err
	}
	csrf, err := builtin.RotateCSRFTokenWith(c, userCSRFStore{})
	if err != nil {
		if logoutErr := h.svc.Logout(c.Request().Context(), token); logoutErr != nil {
			logger.Scene("user").Error(logoutErr, "登录轮换 CSRF 失败后回滚登出失败")
		}
		if clearErr := clearUserSession(c); clearErr != nil {
			logger.Scene("user").Error(clearErr, "登录轮换 CSRF 失败后清理会话 Cookie 失败")
		}
		return err
	}
	c.SetHeader("X-CSRF-Token", csrf)
	return nil
}

func (h *Handle) changeSitePasswordSession(c *web.Ctx, req *userdto.ChangePasswordReq) error {
	if err := h.svc.ChangePassword(c.Request().Context(), req); err != nil {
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

func visitorLoginProbe(svc usercontract.UserService) func(*web.Ctx) bool {
	if svc == nil {
		return nil
	}
	store, err := auth.NamedCookieStore(userSessionCookieName)
	if err != nil {
		return nil
	}
	return func(c *web.Ctx) bool {
		if c == nil || c.Request() == nil {
			return false
		}
		sess, serr := store.Get(c.Request(), userSessionCookieName)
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
		id, ok := svc.ResolveVisitorID(c.Request().Context(), token)
		return ok && id != 0
	}
}

// UserDeps 是 user 模块唯一的装配依赖声明（覆盖构造、晚接、挂载三个阶段）。
type UserDeps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader

	Mail             usercontract.MailSender
	SiteName         string
	PublicMiddleware []web.Middleware

	Orders          ordercontract.CustomerOrderSummaryReader
	Growth          ordercontract.CustomerGrowthReader
	Segments        ordercontract.CustomerSegmentReader
	Rfm             ordercontract.CustomerRfmReader
	Cohort          ordercontract.CustomerCohortReader
	Activity        ordercontract.CustomerActivityReader
	Membership      membershipcontract.Reader
	MembershipAdmin membershipcontract.AssignmentAdminPort
	MembershipTiers membershipcontract.TierAdminPort
}

// UserModule 是 user 模块的装配结果。
type UserModule struct {
	Service *userservice.Service
	Deps    UserDeps
}

// NewUserModule 构造 user 服务。
func NewUserModule(d UserDeps) *UserModule {
	return &UserModule{
		Service: userservice.NewService(d.Platform.DB, d.Mail, d.SiteName),
		Deps:    d,
	}
}

// Link 接齐客户后台页所需的晚接端口。
func (m *UserModule) Link(d UserDeps) {
	if d.Orders != nil {
		m.Deps.Orders = d.Orders
	}
	if d.Growth != nil {
		m.Deps.Growth = d.Growth
	}
	if d.Segments != nil {
		m.Deps.Segments = d.Segments
	}
	if d.Rfm != nil {
		m.Deps.Rfm = d.Rfm
	}
	if d.Cohort != nil {
		m.Deps.Cohort = d.Cohort
	}
	if d.Activity != nil {
		m.Deps.Activity = d.Activity
	}
	if d.Membership != nil {
		m.Deps.Membership = d.Membership
	}
	if d.MembershipAdmin != nil {
		m.Deps.MembershipAdmin = d.MembershipAdmin
	}
	if d.MembershipTiers != nil {
		m.Deps.MembershipTiers = d.MembershipTiers
	}
	if len(d.PublicMiddleware) > 0 {
		m.Deps.PublicMiddleware = d.PublicMiddleware
	}
}

// Setup 是 user 模块唯一入口：访客会话、访客面、后台 API、客户页面与工具都从这里挂。
func (m *UserModule) Setup() error {
	if m == nil || m.Deps.Platform == nil {
		return nil
	}
	if err := SetupVisitorSessionStore(); err != nil {
		return err
	}
	p := m.Deps.Platform
	setupUserRoutes(p.Router, p.API, m.Service, m.Deps.PublicMiddleware)
	SetVisitorLoginProbe(m.Service)
	setupCustomerPages(p.AdminPages, m.Service, m.Deps.Orders, m.Deps.Projects, m.Deps.Membership,
		m.Deps.Growth, m.Deps.Segments, m.Deps.Rfm, m.Deps.Cohort, m.Deps.Activity, m.Deps.MembershipAdmin, m.Deps.MembershipTiers)
	return nil
}

// setupCustomerPages 挂客户后台页面；它只由 Setup 调用。
func setupCustomerPages(pages *web.Router,
	users usercontract.CustomerAdminPort,
	orders ordercontract.CustomerOrderSummaryReader,
	projects projectcontract.ProjectLister,
	membership membershipcontract.Reader,
	growth ordercontract.CustomerGrowthReader,
	segments ordercontract.CustomerSegmentReader,
	rfm ordercontract.CustomerRfmReader,
	cohort ordercontract.CustomerCohortReader,
	activity ordercontract.CustomerActivityReader,
	membershipAdmin membershipcontract.AssignmentAdminPort,
	membershipTiers membershipcontract.TierAdminPort) {
	if pages == nil {
		return
	}
	pages = pages.Scene(userErrScene)

	h := NewCustomerHandle(users, CustomerPageWiring{
		Orders: orders, Projects: projects,
		Ports: CustomerPagePorts{
			Membership: membership, Growth: growth, Segments: segments,
			Rfm: rfm, Cohort: cohort, Activity: activity,
			MembershipAdmin: membershipAdmin, MembershipTiers: membershipTiers,
		},
	})

	pages.GET("/customers",
		mw.PageAuthz("/api/customer/list"),
		h.CustomersPage).Name("admin.user.customers")
	pages.Stream().GET("/customers/export",
		mw.PageAuthz("/api/user/customer/export"),
		h.CustomersExport).Name("admin.user.customersExport")

	pages.GET("/customers/overview",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerOverviewPage).Name("admin.user.customersOverview")
	mw.GuardFragment(pages.Group("").Fragment().GET("/customers/overview/rfm",
		h.CustomerRfmPanelFragment).Name("admin.user.customersOverviewRfm"), "/api/customer/list")

	pages.GET("/customers/rfm",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerRfmPage).Name("admin.user.customersRfm")

	pages.GET("/customers/cohort",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerCohortPage).Name("admin.user.customersCohort")

	pages.GET("/customers/activity",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerActivityPage).Name("admin.user.customersActivity")

	pages.GET("/customers/detail",
		mw.PageAuthz("/api/customer/list"),
		h.CustomerDetailPage).Name("admin.user.customersDetail")

	// 新建客户抽屉：绑定建客写权限，与列表页新建按钮一致。
	pages.GET("/customers/new",
		mw.PageAuthzAs("/api/customer/create", http.MethodPost),
		h.CustomerNewDrawer).Fragment().Name("admin.user.customersNew")
}

// VisitorCSRFMiddleware 签发或校验访客令牌；会话与个人响应（含失败）均不可缓存。
func VisitorCSRFMiddleware() web.Middleware {
	check := builtin.CSRFMiddlewareWith(userCSRFStore{})
	return func(c *web.Ctx) {
		c.SetHeader("Cache-Control", "no-store")
		token, err := builtin.EnsureCSRFTokenWith(c, userCSRFStore{})
		if err != nil {
			pageview.FailStatus(c, http.StatusInternalServerError, "user", facing.New(userenums.ErrInternal))
			c.Abort()
			return
		}
		c.Set(usercontract.VisitorCSRFContextKey, token)
		c.SetHeader("X-CSRF-Token", token)
		check(c)
	}
}
