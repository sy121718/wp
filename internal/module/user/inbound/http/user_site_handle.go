package userhttp

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	gsessions "github.com/gorilla/sessions"

	"go_wp/internal/middleware/builtin"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/binding"
	"go_wp/pkg/crypto"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

type Handle struct {
	svc *userservice.Service
}

func NewHandle(svc *userservice.Service) *Handle { return &Handle{svc: svc} }

func clientIP(c *gin.Context) string {
	return strings.TrimSpace(c.ClientIP())
}

func locale(c *gin.Context) string {
	query, err := binding.ParseQuery[userdto.SiteLocaleQuery](c)
	if err == nil {
		if v := strings.TrimSpace(query.Lang); v != "" {
			return v
		}
	}
	return "zh-CN"
}

const (
	ctxUserSession = "user_auth_session"
)

const touchThrottleInterval = 60 * time.Second

var (
	touchMu sync.Mutex

	touchSeen = map[string]time.Time{}
)

func shouldTouch(sessionHash string) bool {
	if strings.TrimSpace(sessionHash) == "" {
		return false
	}
	now := time.Now()
	touchMu.Lock()
	defer touchMu.Unlock()
	if last, ok := touchSeen[sessionHash]; ok && now.Sub(last) < touchThrottleInterval {
		return false
	}
	touchSeen[sessionHash] = now

	if len(touchSeen) > 4096 {
		for id, t := range touchSeen {
			if now.Sub(t) > 10*touchThrottleInterval {
				delete(touchSeen, id)
			}
		}
	}
	return true
}

func attachUserSession(svc *userservice.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := readUserToken(c)
		if token == "" {
			c.Next()
			return
		}
		sess, _ := svc.ResolveSession(c.Request.Context(), token)
		if sess != nil {
			c.Set(ctxUserSession, sess)

			c.Set(userSessionTokenKey, token)
			if shouldTouch(crypto.Sha256(token)) {
				svc.TouchSession(c.Request.Context(), sess)
			}
		}
		c.Next()
	}
}

func currentSession(c *gin.Context) *userservice.UserAuthSession {
	v, ok := c.Get(ctxUserSession)
	if !ok {
		return nil
	}
	s, ok := v.(*userservice.UserAuthSession)
	if !ok {
		return nil
	}
	return s
}

func currentToken(c *gin.Context) string {
	if v, ok := c.Get(userSessionTokenKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return readUserToken(c)
}

const (
	userSessionCookieName = "gowp_user_session"

	userSessionTokenKey = "user_token"

	userCSRFKey = "csrf_token"

	userSessionMaxAge         = 24 * 60 * 60
	userSessionRememberMaxAge = 7 * 24 * 60 * 60
)

var (
	userStoreMu     sync.RWMutex
	userCookieStore sessions.Store
)

func setupUserCookieStore() error {
	store, err := auth.NamedCookieStore(userSessionCookieName)
	if err != nil {
		return err
	}
	userStoreMu.Lock()
	userCookieStore = store
	userStoreMu.Unlock()
	return nil
}

func userSession(c *gin.Context) (*gsessions.Session, error) {
	userStoreMu.RLock()
	store := userCookieStore
	userStoreMu.RUnlock()
	if store == nil {
		return nil, errors.New("访客会话存储未初始化")
	}
	return store.Get(c.Request, userSessionCookieName)
}

func readUserToken(c *gin.Context) string {
	sess, err := userSession(c)
	if err != nil {
		return ""
	}
	raw, ok := sess.Values[userSessionTokenKey].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(raw)
}

func writeUserToken(c *gin.Context, token string, rememberMe bool) error {
	sess, err := userSession(c)
	if err != nil {
		return err
	}
	sess.Values[userSessionTokenKey] = token
	if rememberMe {
		sess.Options.MaxAge = userSessionRememberMaxAge
	} else {
		sess.Options.MaxAge = userSessionMaxAge
	}
	return sess.Save(c.Request, c.Writer)
}

func VisitorIdentityMiddleware(svc usercontract.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {

		if csrf, err := builtin.EnsureCSRFTokenWith(c, userCSRFStore{}); err == nil && csrf != "" {
			c.Set(usercontract.VisitorCSRFContextKey, csrf)
		}
		if svc == nil {
			c.Next()
			return
		}
		token := readUserToken(c)
		if token == "" {
			c.Next()
			return
		}
		if id, ok := svc.ResolveVisitorID(c.Request.Context(), token); ok && id != 0 {
			c.Set(usercontract.VisitorContextKey, id)
		}

		c.Set(usercontract.VisitorTokenContextKey, token)
		c.Next()
	}
}

func clearUserSession(c *gin.Context) error {
	sess, err := userSession(c)
	if err != nil {

		return nil
	}
	sess.Values = make(map[interface{}]interface{})
	sess.Options.MaxAge = -1
	sess.Options.Path = "/"
	if err := sess.Save(c.Request, c.Writer); err != nil {
		return err
	}
	// 随会话销毁的令牌不能再交给页面，下次读取 /session 会签发访客新令牌。
	c.Header("X-CSRF-Token", "")
	return nil
}

type userCSRFStore struct{}

func (userCSRFStore) Get(c *gin.Context) string {
	sess, err := userSession(c)
	if err != nil {
		return ""
	}
	raw, ok := sess.Values[userCSRFKey].(string)
	if !ok {
		return ""
	}
	return raw
}

func (userCSRFStore) Save(c *gin.Context, token string) error {
	sess, err := userSession(c)
	if err != nil {
		return err
	}
	sess.Values[userCSRFKey] = token
	return sess.Save(c.Request, c.Writer)
}

func (h *Handle) SiteSession(c *gin.Context) {
	response.Success(c, h.svc.SiteSession(siteUserID(c)))
}

func (h *Handle) SiteAccount(c *gin.Context) {
	data, err := h.svc.GetAccount(c.Request.Context(), siteUserID(c))
	if err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	response.Success(c, data)
}

func (h *Handle) SiteDevices(c *gin.Context) {
	data, err := h.svc.SiteDevices(c.Request.Context(), siteUserID(c), currentToken(c))
	if err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	response.Success(c, data)
}

// siteWriteSuccess 只把注册邮件的入队事实交给片段；身份、账号和设备数据留在数据协议。
func siteWriteSuccess(c *gin.Context, data any) {
	if !pageview.IsFragment(c) {
		response.Success(c, data)
		return
	}
	var facts gin.H
	if registered, ok := data.(*userdto.RegisterResp); ok {
		facts = gin.H{"MailQueued": registered.MailQueued}
	}
	pageview.RenderBare(c, "fragments/site_user_receipt.html", facts)
}

func (h *Handle) SiteRegister(c *gin.Context) {
	// 两种响应都接受标准表单，只从 body 绑定。
	req, err := binding.ParseForm[userdto.RegisterReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	req.RegisterIP, req.Locale = clientIP(c), locale(c)
	data, err := h.svc.Register(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, data)
}

func (h *Handle) SiteLogin(c *gin.Context) {
	req, err := binding.ParseForm[userdto.LoginReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	data, err := h.svc.Login(c.Request.Context(), req, userservice.SessionMeta{IP: clientIP(c), UserAgent: c.Request.UserAgent()})
	if err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	if err := h.saveSiteLogin(c, data.Token, req.RememberMe); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, h.svc.SiteSession(data.UserID))
}

func (h *Handle) SiteLogout(c *gin.Context) {
	if err := h.svc.Logout(c.Request.Context(), currentToken(c)); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	if err := clearUserSession(c); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, h.svc.SiteSession(0))
}

func (h *Handle) SiteActivate(c *gin.Context) {
	req, err := binding.ParseForm[userdto.ActivateEmailReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	req.Locale = locale(c)
	data, err := h.svc.ActivateEmail(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, data)
}

func (h *Handle) SiteResendActivation(c *gin.Context) {
	req, err := binding.ParseForm[userdto.ResendActivationReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	req.Locale = locale(c)
	if err := h.svc.ResendActivation(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, nil)
}

func (h *Handle) SiteForgot(c *gin.Context) {
	req, err := binding.ParseForm[userdto.PasswordResetReqRequest](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	req.Locale = locale(c)
	if err := h.svc.RequestPasswordReset(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, nil)
}

func (h *Handle) SiteReset(c *gin.Context) {
	req, err := binding.ParseForm[userdto.ResetPasswordReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, nil)
}

func (h *Handle) SiteUpdateProfile(c *gin.Context) {
	req, err := binding.ParseForm[userdto.UpdateProfileReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	req.UserID = siteUserID(c)
	if err := h.svc.UpdateProfile(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, nil)
}

func (h *Handle) SiteUpdatePreference(c *gin.Context) {
	req, err := binding.ParseForm[userdto.UpdatePreferenceReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	req.UserID = siteUserID(c)
	if err := h.svc.UpdatePreference(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, nil)
}

func (h *Handle) SiteChangePassword(c *gin.Context) {
	req, err := binding.ParseForm[userdto.ChangePasswordReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	req.UserID = siteUserID(c)
	if err := h.changeSitePasswordSession(c, req); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, h.svc.SiteSession(0))
}

func (h *Handle) SiteRevokeDevice(c *gin.Context) {
	req, err := binding.ParseForm[userdto.SiteRevokeReq](c)
	if err != nil {
		pageview.FailParam(c, "user")
		return
	}
	if err := h.svc.RevokeSiteDevice(c.Request.Context(), siteUserID(c), currentToken(c), req.ID); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, nil)
}

func (h *Handle) SiteRevokeOtherDevices(c *gin.Context) {
	if _, err := h.svc.RevokeOtherSessions(c.Request.Context(), siteUserID(c), currentToken(c)); err != nil {
		pageview.FailScene(c, "user", err)
		return
	}
	siteWriteSuccess(c, nil)
}
