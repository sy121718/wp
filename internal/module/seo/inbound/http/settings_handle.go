package seohttp

import (
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/sitehttps"
)

const (
	googleSettingsTemplate     = "admin/system/google.html"
	dataForSEOSettingsTemplate = "admin/system/dataforseo.html"
	extensionsTemplate         = "admin/system/extensions.html"
	// connTestTemplate 是连通性自检的结果片段：两页共用（只说通不通、看到几个资源）。
	connTestTemplate = "admin/system/components/conn_test_result.html"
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
func (h *SettingsHandle) GooglePage(c *web.Ctx) {
	query, err := binding.ParseQuery[seodto.GoogleSettingsQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	canEdit := view.CanAccess(c, "/admin/system/traffic-bindings/save", http.MethodPost)
	data, err := h.svc.GoogleSettings(c.Request().Context(), query.Project, canEdit)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	// 回调地址依赖请求 Host（scheme + host 只有这里知道），拼好后交给模板显示与复制。
	data.CallbackURI = h.googleCallbackURI(c)
	view.RenderPage(c, googleSettingsTemplate, data)
}

// GoogleSave 保存 Google 客户端凭据；成功交 HTML 成功片段。
func (h *SettingsHandle) GoogleSave(c *web.Ctx) {
	req, err := binding.ParseForm[seodto.GoogleClientReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveGoogleClient(c.Request().Context(), req); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// connTestData 把自检结果与失败事实交给片段：页面只拿「成没成 + 错误 key」，
// 错误 key 由模板用 t() 取词 —— 裸 key 直接印在页面上等于把内部标识交给管理员。
// 非业务错误（网络、序列化）没有 key，模板落到「没连上上游」的归口文案。
func connTestData(res *seodto.ConnTestResp, err error) map[string]any {
	data := map[string]any{"Result": res, "Failed": err != nil, "ErrKey": ""}
	if err != nil {
		if fact, ok := facing.FactOf(err); ok {
			data["ErrKey"] = fact.Key
		}
	}
	return data
}

// DataForSEOTest 用已保存的凭据做零成本探活，把结论交回片段。
//
// 为什么不用表单里刚填的值：自检回答的是「现在这套配置能不能用」；
// 要试新凭据，先保存再测 —— 否则「测通了但没保存」是最容易骗过自己的那种通过。
func (h *SettingsHandle) DataForSEOTest(c *web.Ctx) {
	res, err := h.svc.TestDataForSEOWithSaved(c.Request().Context())
	view.RenderFragment(c, connTestTemplate, connTestData(res, err))
}

// GoogleTest 探活 GSC / GA4 并回报各自可见的资源数。
func (h *SettingsHandle) GoogleTest(c *web.Ctx) {
	res, err := h.svc.TestGoogleConnection(c.Request().Context())
	view.RenderFragment(c, connTestTemplate, connTestData(res, err))
}

// DataForSEOPage 渲染 DataForSEO 凭据配置。
func (h *SettingsHandle) DataForSEOPage(c *web.Ctx) {
	data, err := h.svc.DataForSEOSettings(c.Request().Context())
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, dataForSEOSettingsTemplate, data)
}

// DataForSEOSave 保存 DataForSEO 凭据；成功交 HTML 成功片段。
func (h *SettingsHandle) DataForSEOSave(c *web.Ctx) {
	req, err := binding.ParseForm[seodto.DataForSEOReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveDataForSEO(c.Request().Context(), req); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// ExtensionsPage 渲染数据库扩展能力与初始化命令。
func (h *SettingsHandle) ExtensionsPage(c *web.Ctx) {
	data, err := h.svc.Extensions(c.Request().Context())
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, extensionsTemplate, data)
}

// GoogleConnect 发起 Google OAuth：state/PKCE 放短期 Cookie，浏览器跳转授权页。
func (h *SettingsHandle) GoogleConnect(c *web.Ctx) {
	begin, err := h.svc.BeginGoogleOAuth(c.Request().Context(), oauthRedirectURI(c), builtin.CurrentUserID(c))
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	http.SetCookie(c.Writer(), &http.Cookie{
		Name:     seoservice.GoogleStateCookie,
		Value:    begin.CookieValue,
		Path:     "/admin/system/google",
		MaxAge:   begin.MaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sitehttps.Enabled() || (c.Request() != nil && c.Request().TLS != nil),
	})
	c.Redirect(http.StatusFound, begin.AuthURL)
}

// GoogleCallback 校验 state/PKCE、换取令牌并回到设置页。
func (h *SettingsHandle) GoogleCallback(c *web.Ctx) {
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

func (h *SettingsHandle) parseOAuthCallback(c *web.Ctx) (*seodto.OAuthCallbackReq, bool) {
	req, err := binding.ParseQuery[seodto.OAuthCallbackReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return nil, false
	}
	return req, true
}

func (h *SettingsHandle) completeOAuth(c *web.Ctx, req *seodto.OAuthCallbackReq) error {
	if req.Error != "" {
		h.clearGoogleStateCookie(c)
		return seoenums.Err(seoenums.ErrOAuthFail)
	}
	cookieValue, _ := c.Cookie(seoservice.GoogleStateCookie)
	if err := h.svc.CompleteGoogleOAuth(c.Request().Context(), req.Code, req.State, cookieValue, builtin.CurrentUserID(c)); err != nil {
		h.clearGoogleStateCookie(c)
		return err
	}
	h.clearGoogleStateCookie(c)
	return nil
}

// GoogleDisconnect 清掉授权令牌；客户端配置保留。
func (h *SettingsHandle) GoogleDisconnect(c *web.Ctx) {
	if err := h.svc.DisconnectGoogle(c.Request().Context()); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// TrafficBindings 渲染站点设置里的「流量绑定」片段。
func (h *SettingsHandle) TrafficBindings(c *web.Ctx) {
	query, err := binding.ParseQuery[seodto.TrafficBindingsQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	canEdit := view.CanAccess(c, "/admin/system/traffic-bindings/save", http.MethodPost)
	data, err := h.svc.TrafficBindings(c.Request().Context(), query.Project, canEdit)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderFragment(c, "admin/system/components/traffic_bindings.html", data)
}

// TrafficBindingsSave 保存工程 GSC/GA4 属性。
func (h *SettingsHandle) TrafficBindingsSave(c *web.Ctx) {
	req, err := binding.ParseForm[seodto.TrafficBindingsReq](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	if err := h.svc.SaveBindings(c.Request().Context(), req.Project, req.GSCProperty, req.GA4Property); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

func (h *SettingsHandle) clearGoogleStateCookie(c *web.Ctx) {
	http.SetCookie(c.Writer(), &http.Cookie{
		Name:     seoservice.GoogleStateCookie,
		Value:    "",
		Path:     "/admin/system/google",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sitehttps.Enabled() || (c.Request() != nil && c.Request().TLS != nil),
	})
}

// googleCallbackURI 复用 OAuth 流程算出的回调地址：页面上显示的必须与真正发出去的一致，
// 否则用户登记的地址和实际回调永远差一层代理前缀。
func (h *SettingsHandle) googleCallbackURI(c *web.Ctx) string { return oauthRedirectURI(c) }

func oauthRedirectURI(c *web.Ctx) string {
	scheme := "http"
	if c.Request().TLS != nil {
		scheme = "https"
	}
	if proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); proto != "" {
		scheme = strings.ToLower(strings.Split(proto, ",")[0])
	}
	return scheme + "://" + c.Request().Host + "/admin/system/google/callback"
}
