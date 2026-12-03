package adminhttp

import (
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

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
	"go_wp/pkg/safepath"
	"go_wp/pkg/view"
)

const LoginPageTemplate = "admin/login"

func (h *Handle) AdminLogin(c *gin.Context) {
	// 登录端点的真实消费者只有登录页 fetch 与自动化脚本，两者都发 application/json。
	// 输入与输出协议分开：输入是原生 JSON body 绑定（失败按 400 参数事实返回），
	// 输出仍是既有 JSON 响应；不再按 Content-Type 在 JSON/表单之间自动选择。
	req, err := binding.ParseJSON[admindto.AdminLoginReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}

	res, err := h.admin.AdminLogin(c.Request.Context(), req, c.ClientIP())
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

	response.SuccessWithMessage(c, adminenums.MsgSuccess, gin.H{"csrf_token": csrfToken})
}

func (h *Handle) AdminLogout(c *gin.Context) {
	if !h.performAdminLogout(c) {
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgLogoutSuccess, nil)
}

// AdminLogoutFragment 是后台顶栏用户菜单的登出入口：与 JSON 出口同一套清理，
// 成功交 HTML 成功片段，由发起表单声明回到登录页。
func (h *Handle) AdminLogoutFragment(c *gin.Context) {
	if !h.performAdminLogout(c) {
		return
	}
	view.Success(c)
}

// performAdminLogout 清理服务端会话、句柄索引与 Cookie。
// 失败时已写出响应，调用方直接返回。
func (h *Handle) performAdminLogout(c *gin.Context) bool {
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
	if err := h.admin.AdminLogout(c.Request.Context(), uint64(uid)); err != nil {
		view.FailScene(c, adminErrScene, err)
		return false
	}

	if cs, err := auth.GetCookieSession(c); err == nil && cs != nil {
		if err := auth.DeleteSessionIndex(c.Request.Context(), cs.SessionID); err != nil {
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

func (h *Handle) AdminProfile(c *gin.Context) {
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

	res, err := h.admin.AdminProfile(c.Request.Context(), uint64(uid))
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}

	response.Success(c, res)
}

// DevLogin 是本机一键登录入口：只接受回环地址，是否挂载由装配层按 debug 模式决定。
func (h *Handle) DevLogin(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.DevLoginReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if !isLoopbackRemote(c.Request.RemoteAddr) {
		logger.Scene("admin").With("remote", c.Request.RemoteAddr).Warn("拒绝非本机的一键登录请求")

		c.String(http.StatusForbidden, response.MsgText(c, facing.Msg{Key: adminenums.DevLoginLoopbackOnly, Fallback: "开发登录仅限本机访问"}))
		return
	}

	res, err := h.admin.DevLogin(c.Request.Context(), strings.TrimSpace(req.User))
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
func AdminLangSwitch(c *gin.Context) {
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
func AdminLoginPage(c *gin.Context) {
	id, image := captcha.Get().GenerateImage()

	view.RenderPage(c, LoginPageTemplate, &admindto.LoginPageResp{
		Title:        response.MsgText(c, facing.Msg{Key: adminenums.ShellLoginTitle, Fallback: "登录"}),
		CaptchaID:    id,
		CaptchaImage: image,

		DevLogin: AdminDevLoginEnabled(),
	})
}

func AdminDevLoginEnabled() bool {
	if snap, err := config.Current(); err == nil && snap != nil {
		return strings.EqualFold(snap.Server.Mode, "debug")
	}
	v, err := config.GetViper()
	return err == nil && strings.EqualFold(v.GetString("server.mode"), "debug")
}
