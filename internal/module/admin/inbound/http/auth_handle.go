package adminhttp

import (
	"net"
	"net/http"
	"os"
	"strings"

	"go_wp/config"
	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/auth"
	"go_wp/pkg/binding"
	"go_wp/pkg/captcha"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/safepath"
)

const LoginPageTemplate = "admin/login"

func (h *Handle) AdminLogin(c *web.Ctx) {
	// 登录端点的真实消费者只有登录页 fetch 与自动化脚本，两者都发 application/json。
	// 输入与输出协议分开：输入是原生 JSON body 绑定（失败按 400 参数事实返回），
	// 输出仍是既有 JSON 响应；不再按 Content-Type 在 JSON/表单之间自动选择。
	req, err := binding.ParseJSON[admindto.AdminLoginReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.admin.AdminLogin(c.Request().Context(), req, c.ClientIP())
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	if err := auth.SaveCookieSession(c, &auth.CookieSession{
		SessionID: res.SessionID,
		UserID:    res.UserID,
	}, res.RememberMe); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	csrfToken, err := builtin.RotateCSRFToken(c)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.SuccessWithMessage(c, adminenums.MsgSuccess, map[string]any{"csrf_token": csrfToken})
}

func (h *Handle) AdminLogout(c *web.Ctx) {
	if !h.performAdminLogout(c) {
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgLogoutSuccess, nil)
}

// AdminLogoutFragment 是后台顶栏用户菜单的登出入口：与 JSON 出口同一套清理，
// 成功交 HTML 成功片段，由发起表单声明回到登录页。
func (h *Handle) AdminLogoutFragment(c *web.Ctx) {
	if !h.performAdminLogout(c) {
		return
	}
	view.Success(c)
}

// performAdminLogout 清理服务端会话、句柄索引与 Cookie。
// 失败时已写出响应，调用方直接返回。
func (h *Handle) performAdminLogout(c *web.Ctx) bool {
	userID, exists := c.Get("user_id")
	if !exists {
		view.FailStatus(c, http.StatusUnauthorized, "admin", facing.New(adminenums.MsgUnauthorized))
		return false
	}
	uid, ok := userID.(int64)
	if !ok {
		view.FailStatus(c, http.StatusInternalServerError, "admin", facing.New(adminenums.MsgWrongUserType))
		return false
	}
	if err := h.admin.AdminLogout(c.Request().Context(), uint64(uid)); err != nil {
		view.FailScene(c, adminErrScene, err)
		return false
	}

	if cs, err := auth.GetCookieSession(c); err == nil && cs != nil {
		if err := auth.DeleteSessionIndex(c.Request().Context(), cs.SessionID); err != nil {
			logger.Scene("admin").With("err", err).Warn("清理会话句柄索引失败（不影响登出）")
		}
	}

	if err := auth.ClearSession(c); err != nil {
		view.FailScene(c, adminErrScene, err)
		return false
	}

	c.Set(auth.ContextSessionRevokedKey, true)
	return true
}

func (h *Handle) AdminProfile(c *web.Ctx) {
	userID, exists := c.Get("user_id")
	if !exists {
		view.FailStatus(c, 401, "admin", facing.New(adminenums.MsgUnauthorized))
		return
	}

	uid, ok := userID.(int64)
	if !ok {
		view.FailStatus(c, 500, "admin", facing.New(adminenums.MsgWrongUserType))
		return
	}

	res, err := h.admin.AdminProfile(c.Request().Context(), uint64(uid))
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

// DevLogin 是本机一键登录入口：只接受回环直连地址。
// 必须 debug 模式且显式设置 GOWP_ENABLE_DEV_LOGIN=1 才开放；任何反代转发头一律拒绝。
func (h *Handle) DevLogin(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.DevLoginReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if ok, deny := devLoginGuard(c); !ok {
		c.String(http.StatusForbidden, response.MsgText(c, deny))
		return
	}

	res, err := h.admin.DevLogin(c.Request().Context(), strings.TrimSpace(req.User))
	if err != nil {
		logger.Scene("admin").Error(err, "开发登录失败")
		c.String(http.StatusInternalServerError, response.MsgText(c, facing.Msg{Key: adminenums.DevLoginFailed, Fallback: "开发登录失败，详情见服务端日志"}))
		return
	}

	if err := auth.SaveCookieSession(c, &auth.CookieSession{
		SessionID: res.SessionID,
		UserID:    res.UserID,
	}, false); err != nil {
		logger.Scene("admin").Error(err, "开发登录写会话失败")
		c.String(http.StatusInternalServerError, response.MsgText(c, facing.Msg{Key: adminenums.DevLoginSessionFailed, Fallback: "写会话失败，详情见服务端日志"}))
		return
	}
	if _, err := builtin.RotateCSRFToken(c); err != nil {
		logger.Scene("admin").Error(err, "开发登录轮换 CSRF token 失败")
		c.String(http.StatusInternalServerError, response.MsgText(c, facing.Msg{Key: adminenums.DevLoginCSRFFailed, Fallback: "轮换 CSRF token 失败，详情见服务端日志"}))
		return
	}

	to := safeRedirect(req.To)
	logger.Scene("admin").With("username", res.Username).With("to", to).
		Info("开发阶段一键登录（仅 debug 模式可用）")
	c.Redirect(http.StatusFound, to)
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func safeRedirect(to string) string {
	to = strings.TrimSpace(to)
	if to == "" || !strings.HasPrefix(to, "/") {
		return "/admin"
	}

	if strings.HasPrefix(to, "//") || strings.HasPrefix(to, "/\\") {
		return "/admin"
	}

	if safepath.HasControlRune(to) {
		return "/admin"
	}
	return to
}

// AdminLangSwitch 只改语言 cookie 并回到原页；它不读业务数据，但仍是后台入口。
func AdminLangSwitch(c *web.Ctx) {
	req, err := binding.ParseQuery[admindto.LangSwitchReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	lang, _ := response.NormalizeLang(req.Lang)
	response.SetLangCookie(c, lang)

	c.Redirect(http.StatusFound, adminSafeLangRedirect(req.Redirect))
}

const adminHomePath = "/admin"

func adminSafeLangRedirect(raw string) string {
	raw = strings.TrimSpace(raw)
	if p := safepath.LangRedirectPath(raw); p != "" {
		return p
	}
	return adminHomePath
}

// AdminLoginPage 渲染后台登录页；模板由控制器选择，路由只声明 HTML 协议。
func AdminLoginPage(c *web.Ctx) {
	// 登录前点击语言链接带 ?lang= 进来时先同步 Cookie 并重定向到无参路径，
	// 避免已存在的 lang Cookie（优先级高于 query）把语言切回旧值。
	if rawLang := strings.TrimSpace(c.QueryValue("lang")); rawLang != "" {
		if lang, ok := response.NormalizeLang(rawLang); ok {
			response.SetLangCookie(c, lang)
			c.Redirect(http.StatusFound, "/admin/login")
			return
		}
	}
	id, image := captcha.Get().GenerateImage()

	view.RenderPage(c, LoginPageTemplate, &admindto.LoginPageResp{
		Title:        response.MsgText(c, facing.Msg{Key: adminenums.ShellLoginTitle, Fallback: "登录"}),
		CaptchaID:    id,
		CaptchaImage: image,
		JSVer:        view.AssetVersion(),

		DevLogin: AdminDevLoginEnabled(),
	})
}

// AdminDevLoginEnabled 报告本机一键登录入口是否开放：
// 必须同时满足 server.mode=debug 与显式环境变量 GOWP_ENABLE_DEV_LOGIN=1。
// devLoginGuard 统一判定开发登录请求是否放行，并给出拒绝时使用的词条事实。
func devLoginGuard(c *web.Ctx) (bool, facing.Msg) {
	req := c.Request()
	if !AdminDevLoginEnabled() {
		logger.Scene("admin").With("remote", req.RemoteAddr).Warn("拒绝未启用的开发登录请求")
		return false, facing.Msg{Key: adminenums.DevLoginDisabled, Fallback: "开发登录未启用"}
	}
	if hasProxyForwardingHeaders(req.Header) {
		logger.Scene("admin").With("remote", req.RemoteAddr).Warn("拒绝携带反向代理转发头的开发登录请求")
		return false, facing.Msg{Key: adminenums.DevLoginDisabled, Fallback: "开发登录未启用"}
	}
	if !isLoopbackRemote(req.RemoteAddr) {
		logger.Scene("admin").With("remote", req.RemoteAddr).Warn("拒绝非本机的一键登录请求")
		return false, facing.Msg{Key: adminenums.DevLoginLoopbackOnly, Fallback: "开发登录仅限本机访问"}
	}
	return true, facing.Msg{}
}

func AdminDevLoginEnabled() bool {
	snap, err := config.Current()
	if err != nil || snap == nil || !strings.EqualFold(snap.Server.Mode, "debug") {
		return false
	}
	return strings.TrimSpace(os.Getenv("GOWP_ENABLE_DEV_LOGIN")) == "1"
}

// hasProxyForwardingHeaders 判断请求是否经过反向代理/被注入转发头：
// 即使直连地址是回环，经反代转发的请求也可能来自公网，必须拒绝一键登录。
func hasProxyForwardingHeaders(h http.Header) bool {
	for _, name := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Real-IP"} {
		if strings.TrimSpace(h.Get(name)) != "" {
			return true
		}
	}
	return false
}
