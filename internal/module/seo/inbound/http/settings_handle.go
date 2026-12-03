package seohttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
)

const (
	googleSettingsTemplate     = "admin/system/google.html"
	dataForSEOSettingsTemplate = "admin/system/dataforseo.html"
	extensionsTemplate         = "admin/system/extensions.html"
)

// SettingsHandle 是系统配置下 SEO/流量连接页面。
type SettingsHandle struct {
	svc *seoservice.Service
}

// NewSettingsHandle 构造页面句柄。
func NewSettingsHandle(svc *seoservice.Service) *SettingsHandle {
	return &SettingsHandle{svc: svc}
}

// GooglePage 渲染 Google OAuth 客户端配置与本站 GSC/GA4 属性绑定。
func (h *SettingsHandle) GooglePage(c *gin.Context) {
	query, err := binding.ParseQuery[seodto.GoogleSettingsQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	data, err := h.svc.GoogleSettings(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, googleSettingsTemplate, data)
}

// GoogleSave 保存 Google 客户端凭据；成功交 HTML 成功片段。
func (h *SettingsHandle) GoogleSave(c *gin.Context) {
	req, err := binding.ParseForm[seodto.GoogleClientReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveGoogleClient(c.Request.Context(), req); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// DataForSEOPage 渲染 DataForSEO 凭据配置。
func (h *SettingsHandle) DataForSEOPage(c *gin.Context) {
	data, err := h.svc.DataForSEOSettings(c.Request.Context())
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, dataForSEOSettingsTemplate, data)
}

// DataForSEOSave 保存 DataForSEO 凭据；成功交 HTML 成功片段。
func (h *SettingsHandle) DataForSEOSave(c *gin.Context) {
	req, err := binding.ParseForm[seodto.DataForSEOReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveDataForSEO(c.Request.Context(), req); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// ExtensionsPage 渲染数据库扩展能力与初始化命令。
func (h *SettingsHandle) ExtensionsPage(c *gin.Context) {
	data, err := h.svc.Extensions(c.Request.Context())
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, extensionsTemplate, data)
}

// GoogleConnect 发起 Google OAuth：state/PKCE 放短期 Cookie，浏览器跳转授权页。
func (h *SettingsHandle) GoogleConnect(c *gin.Context) {
	begin, err := h.svc.BeginGoogleOAuth(c.Request.Context(), oauthRedirectURI(c))
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     seoservice.GoogleStateCookie,
		Value:    begin.CookieValue,
		Path:     "/admin/system/google",
		MaxAge:   begin.MaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   c.Request.TLS != nil,
	})
	c.Redirect(http.StatusFound, begin.AuthURL)
}

// GoogleCallback 校验 state/PKCE、换取令牌并回到设置页。
func (h *SettingsHandle) GoogleCallback(c *gin.Context) {
	req, ok := h.parseOAuthCallback(c)
	if !ok {
		return
	}
	if err := h.completeOAuth(c, req); err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	c.Redirect(http.StatusFound, "/admin/system/google")
}

func (h *SettingsHandle) parseOAuthCallback(c *gin.Context) (*seodto.OAuthCallbackReq, bool) {
	req, err := binding.ParseQuery[seodto.OAuthCallbackReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return nil, false
	}
	return req, true
}

func (h *SettingsHandle) completeOAuth(c *gin.Context, req *seodto.OAuthCallbackReq) error {
	if req.Error != "" {
		h.clearGoogleStateCookie(c)
		return seoenums.Err(seoenums.ErrOAuthFail)
	}
	cookieValue, _ := c.Cookie(seoservice.GoogleStateCookie)
	if err := h.svc.CompleteGoogleOAuth(c.Request.Context(), req.Code, req.State, cookieValue); err != nil {
		h.clearGoogleStateCookie(c)
		return err
	}
	h.clearGoogleStateCookie(c)
	return nil
}

// GoogleDisconnect 清掉授权令牌；客户端配置保留。
func (h *SettingsHandle) GoogleDisconnect(c *gin.Context) {
	if err := h.svc.DisconnectGoogle(c.Request.Context()); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// TrafficBindings 渲染站点设置里的「流量绑定」片段。
func (h *SettingsHandle) TrafficBindings(c *gin.Context) {
	query, err := binding.ParseQuery[seodto.TrafficBindingsQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	data, err := h.svc.TrafficBindings(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderFragment(c, "admin/system/components/traffic_bindings.html", data)
}

// TrafficBindingsSave 保存工程 GSC/GA4 属性。
func (h *SettingsHandle) TrafficBindingsSave(c *gin.Context) {
	req, err := binding.ParseForm[seodto.TrafficBindingsReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveBindings(c.Request.Context(), req.Project, req.GSCProperty, req.GA4Property); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

func (h *SettingsHandle) clearGoogleStateCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     seoservice.GoogleStateCookie,
		Value:    "",
		Path:     "/admin/system/google",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   c.Request.TLS != nil,
	})
}

func oauthRedirectURI(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); proto != "" {
		scheme = strings.ToLower(strings.Split(proto, ",")[0])
	}
	return scheme + "://" + c.Request.Host + "/admin/system/google/callback"
}
