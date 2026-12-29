package userhttp

import (
	projectcontract "go_wp/internal/module/project/contract"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/captcha"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	userSensitiveRateLimit  = 10
	userSensitiveRateWindow = time.Minute
)

func setupSiteUserRoutes(engine *web.Router, h *Handle, publicMW []web.Middleware) {
	if engine == nil || h == nil {
		return
	}
	mwChain := make([]web.Middleware, 0, len(publicMW)+3)
	mwChain = append(mwChain, web.NoStore)
	mwChain = append(mwChain, publicMW...)
	mwChain = append(mwChain, attachUserSession(h.svc), VisitorCSRFMiddleware())
	api := engine.Group("/api/site/user", mwChain...).Scene("user")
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
		if logoutErr := h.svc.Logout(c.Context(), token); logoutErr != nil {
			logger.Scene("user").Error(logoutErr, "登录写会话失败后回滚登出失败")
		}
		return err
	}
	csrf, err := builtin.RotateCSRFTokenWith(c, userCSRFStore{})
	if err != nil {
		if logoutErr := h.svc.Logout(c.Context(), token); logoutErr != nil {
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
	if err := h.svc.ChangePassword(c.Context(), req); err != nil {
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
		id, ok := svc.ResolveVisitorID(c.Context(), token)
		return ok && id != 0
	}
}

// UserDeps 是 user 模块唯一的装配依赖声明。
type UserDeps struct {
	Challenge *captcha.VisitorChallenge
	Features  projectcontract.FeatureReader

	Platform *platform.Platform

	Mail             usercontract.MailSender
	SiteName         string `wire:"appName"`
	PublicMiddleware []web.Middleware
}

// UserModule 是 user 模块的装配结果。
type UserModule struct {
	Service *userservice.Service
	Deps    UserDeps
}

// NewUserModule 构造 user 服务。
func NewUserModule(d UserDeps) *UserModule {
	return &UserModule{
		Service: userservice.NewService(d.Platform.DB, d.Mail, d.SiteName, d.Features, userservice.WithVisitorChallenge(d.Challenge)),
		Deps:    d,
	}
}

// Setup 是 user 模块唯一入口：注册访客会话与账户路由。
func (m *UserModule) Setup() error {
	if m == nil || m.Deps.Platform == nil {
		return nil
	}
	if err := SetupVisitorSessionStore(); err != nil {
		return err
	}
	p := m.Deps.Platform
	setupSiteUserRoutes(p.Router, NewHandle(m.Service), m.Deps.PublicMiddleware)
	SetVisitorLoginProbe(m.Service)
	return nil
}

// VisitorCSRFMiddleware 签发或校验访客令牌；会话与个人响应（含失败）均不可缓存。
func VisitorCSRFMiddleware() web.Middleware {
	check := builtin.CSRFMiddlewareWith(userCSRFStore{})
	return func(c *web.Ctx) {
		c.NoStore()
		token, err := builtin.EnsureCSRFTokenWith(c, userCSRFStore{})
		if err != nil {
			pageview.FailScene(c, "user", userenums.Err(userenums.ErrInternal))
			c.Abort()
			return
		}
		c.Set(usercontract.VisitorCSRFContextKey, token)
		bindingKey, err := ensureAcquisitionBinding(c)
		if err != nil {
			pageview.FailScene(c, "user", userenums.Err(userenums.ErrInternal))
			c.Abort()
			return
		}
		c.Set(usercontract.VisitorAcquisitionContextKey, bindingKey)
		c.SetHeader("X-CSRF-Token", token)
		check(c)
	}
}
