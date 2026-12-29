package userhttp

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	gsessions "github.com/gorilla/sessions"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"

	"go_wp/internal/middleware/builtin"
	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/auth"
	"go_wp/pkg/binding"
	"go_wp/pkg/crypto"
	pageview "go_wp/pkg/view"
)

type Handle struct {
	svc *userservice.Service
}

func NewHandle(svc *userservice.Service) *Handle { return &Handle{svc: svc} }

func clientIP(c *web.Ctx) string {
	return strings.TrimSpace(c.ClientIP())
}

func locale(c *web.Ctx) string {
	query, err := binding.Query[userdto.SiteLocaleQuery](c)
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
		// 10 分钟内独立会话数超过上限时硬淘汰，防止内存无界增长与高频全表扫描。
		if len(touchSeen) > 4096 {
			for id := range touchSeen {
				if id != sessionHash {
					delete(touchSeen, id)
					if len(touchSeen) <= 2048 {
						break
					}
				}
			}
		}
	}
	return true
}

func attachUserSession(svc *userservice.Service) web.Middleware {
	return func(c *web.Ctx) {
		token := readUserToken(c)
		if token == "" {
			c.Next()
			return
		}
		sess, _ := svc.ResolveSession(c.Context(), token)
		if sess != nil {
			c.Set(ctxUserSession, sess)

			c.Set(userSessionTokenKey, token)
			if shouldTouch(crypto.Sha256(token)) {
				svc.TouchSession(c.Context(), sess)
			}
		}
		c.Next()
	}
}

func currentSession(c *web.Ctx) *userservice.UserAuthSession {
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

func currentToken(c *web.Ctx) string {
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

	userCSRFKey        = "csrf_token"
	userAcquisitionKey = "acquisition_binding"

	userSessionMaxAge         = 24 * 60 * 60
	userSessionRememberMaxAge = 7 * 24 * 60 * 60
)

var (
	userStoreMu     sync.RWMutex
	userCookieStore gsessions.Store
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

func userSession(c *web.Ctx) (*gsessions.Session, error) {
	userStoreMu.RLock()
	store := userCookieStore
	userStoreMu.RUnlock()
	if store == nil {
		return nil, errors.New("访客会话存储未初始化")
	}
	return store.Get(c.Request(), userSessionCookieName)
}

func readUserToken(c *web.Ctx) string {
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

func writeUserToken(c *web.Ctx, token string, rememberMe bool) error {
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
	return sess.Save(c.Request(), c.Writer())
}

func VisitorIdentityMiddleware(svc usercontract.UserService) web.Middleware {
	return func(c *web.Ctx) {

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
		if id, ok := svc.ResolveVisitorID(c.Context(), token); ok && id != 0 {
			c.SetRequest(c.Request().WithContext(actor.WithVisitorID(c.Context(), id)))
		}

		c.Set(usercontract.VisitorTokenContextKey, token)
		c.Next()
	}
}

func clearUserSession(c *web.Ctx) error {
	sess, err := userSession(c)
	if sess == nil {
		return err
	}
	sess.Values = make(map[interface{}]interface{})
	sess.Options.MaxAge = -1
	sess.Options.Path = "/"
	if err := sess.Save(c.Request(), c.Writer()); err != nil {
		return err
	}
	// 随会话销毁的令牌不能再交给页面，下次读取 /session 会签发访客新令牌。
	c.SetHeader("X-CSRF-Token", "")
	return nil
}

type userCSRFStore struct{}

func ensureAcquisitionBinding(c *web.Ctx) (string, error) {
	sess, err := userSession(c)
	if err != nil {
		return "", err
	}
	if key, ok := sess.Values[userAcquisitionKey].(string); ok && key != "" {
		return key, nil
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	key := id.String()
	sess.Values[userAcquisitionKey] = key
	if err := sess.Save(c.Request(), c.Writer()); err != nil {
		return "", err
	}
	return key, nil
}

func (userCSRFStore) Get(c *web.Ctx) string {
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

func (userCSRFStore) Save(c *web.Ctx, token string) error {
	sess, err := userSession(c)
	if err != nil {
		return err
	}
	sess.Values[userCSRFKey] = token
	return sess.Save(c.Request(), c.Writer())
}

func (h *Handle) SiteSession(c *web.Ctx) (any, error) {
	data := h.svc.SiteSession(siteUserID(c))
	return data, nil
}

func (h *Handle) SiteAccount(c *web.Ctx) (any, error) {
	return h.svc.GetAccount(c.Context(), siteUserID(c))
}

func (h *Handle) SiteDevices(c *web.Ctx) (any, error) {
	return h.svc.SiteDevices(c.Context(), siteUserID(c), currentToken(c))
}

// siteWriteResult 只把注册邮件的入队事实交给片段；身份、账号和设备数据留在数据协议。
func siteWriteResult(c *web.Ctx, data any) web.Result {
	if !pageview.IsFragment(c) {
		return web.OK(data)
	}
	var facts map[string]any
	if registered, ok := data.(*userdto.RegisterResp); ok {
		facts = map[string]any{"MailQueued": registered.MailQueued}
	}
	return c.BareView("site/user_receipt.html", facts)
}

func (h *Handle) siteAuthError(c *web.Ctx, err error) (web.Result, error) {
	if web.ErrorStatus(err) == http.StatusPreconditionRequired {
		c.SetHeader("X-Gowp-Challenge-Key", h.svc.ChallengeSiteKey())
	}
	return nil, err
}

func (h *Handle) SiteRegister(c *web.Ctx) (web.Result, error) {
	// 两种响应都接受标准表单，只从 body 绑定。
	req, err := binding.Form[userdto.RegisterReq](c)
	if err != nil {
		return nil, err
	}
	req.RegisterIP, req.Locale = clientIP(c), locale(c)
	req.ProjectID, req.SiteID, req.Host, _, _ = builtin.SiteScopeFromCtx(c)
	req.GuestKey = c.GetString(usercontract.VisitorAcquisitionContextKey)
	data, err := h.svc.Register(c.Context(), req)
	if err != nil {
		return h.siteAuthError(c, err)
	}
	return siteWriteResult(c, data), nil
}

func (h *Handle) SiteLogin(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.LoginReq](c)
	if err != nil {
		return nil, err
	}
	project, site, host, _, _ := builtin.SiteScopeFromCtx(c)
	data, err := h.svc.Login(c.Context(), req, userservice.SessionMeta{
		Host: host, IP: clientIP(c), UserAgent: c.Request().UserAgent(),
		SavedGuest: usercontract.SavedOwner{ProjectID: project, SiteID: site, GuestKey: c.GetString(usercontract.VisitorAcquisitionContextKey)},
	})
	if err != nil {
		return h.siteAuthError(c, err)
	}
	if err := h.saveSiteLogin(c, data.Token, req.RememberMe); err != nil {
		return nil, err
	}
	return siteWriteResult(c, h.svc.SiteSession(data.UserID)), nil
}

func (h *Handle) SiteLogout(c *web.Ctx) (web.Result, error) {
	if err := h.svc.Logout(c.Context(), currentToken(c)); err != nil {
		return nil, err
	}
	if err := clearUserSession(c); err != nil {
		return nil, err
	}
	return siteWriteResult(c, h.svc.SiteSession(0)), nil
}

func (h *Handle) SiteActivate(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.ActivateEmailReq](c)
	if err != nil {
		return nil, err
	}
	req.Locale = locale(c)
	data, err := h.svc.ActivateEmail(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return siteWriteResult(c, data), nil
}

func (h *Handle) SiteResendActivation(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.ResendActivationReq](c)
	if err != nil {
		return nil, err
	}
	req.Locale = locale(c)
	if err := h.svc.ResendActivation(c.Context(), req); err != nil {
		return nil, err
	}
	return siteWriteResult(c, nil), nil
}

func (h *Handle) SiteForgot(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.PasswordResetReqRequest](c)
	if err != nil {
		return nil, err
	}
	req.Locale = locale(c)
	if err := h.svc.RequestPasswordReset(c.Context(), req); err != nil {
		return nil, err
	}
	return siteWriteResult(c, nil), nil
}

func (h *Handle) SiteReset(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.ResetPasswordReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ResetPassword(c.Context(), req); err != nil {
		return nil, err
	}
	return siteWriteResult(c, nil), nil
}

func (h *Handle) SiteUpdateProfile(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.UpdateProfileReq](c)
	if err != nil {
		return nil, err
	}
	req.UserID = siteUserID(c)
	if err := h.svc.UpdateProfile(c.Context(), req); err != nil {
		return nil, err
	}
	return siteWriteResult(c, nil), nil
}

func (h *Handle) SiteUpdatePreference(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.UpdatePreferenceReq](c)
	if err != nil {
		return nil, err
	}
	req.UserID = siteUserID(c)
	if err := h.svc.UpdatePreference(c.Context(), req); err != nil {
		return nil, err
	}
	return siteWriteResult(c, nil), nil
}

func (h *Handle) SiteChangePassword(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.ChangePasswordReq](c)
	if err != nil {
		return nil, err
	}
	req.UserID = siteUserID(c)
	if err := h.changeSitePasswordSession(c, req); err != nil {
		return nil, err
	}
	return siteWriteResult(c, h.svc.SiteSession(0)), nil
}

func (h *Handle) SiteRevokeDevice(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[userdto.SiteRevokeReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RevokeSiteDevice(c.Context(), siteUserID(c), currentToken(c), req.ID); err != nil {
		return nil, err
	}
	return siteWriteResult(c, nil), nil
}

func (h *Handle) SiteRevokeOtherDevices(c *web.Ctx) (web.Result, error) {
	if _, err := h.svc.RevokeOtherSessions(c.Context(), siteUserID(c), currentToken(c)); err != nil {
		return nil, err
	}
	return siteWriteResult(c, nil), nil
}
