package mailhttp

import (
	"net/http"
	"strings"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	// PreferencePageTemplate 是访客偏好中心页（无脚本可用）。
	PreferencePageTemplate = "mail/preference_center.html"
	// mailPreferenceDoneKey 是订阅成功提示词条。
	mailPreferenceDoneKey = "mailPrefSaved"
)

// preferenceHandle 是访客偏好中心与 double opt-in 确认控制器。
type preferenceHandle struct {
	svc mailcontract.PreferenceService
}

// NewPreferenceHandle 构造偏好中心控制器。
func NewPreferenceHandle(svc mailcontract.PreferenceService) *preferenceHandle {
	return &preferenceHandle{svc: svc}
}

// Page 渲染偏好中心：展示联系人所属公共列表与勾选状态。
func (h *preferenceHandle) Page(c *web.Ctx) {
	view, err := h.svc.PreferenceCenter(c.Request().Context(), c.Param("token"))
	if err != nil {
		mailVisitorLogError(c, err, "偏好中心读取失败")
		pageview.RenderFragmentStatus(c, http.StatusBadRequest, visitorMessageTemplate, mailMsg{Key: mailenums.ErrUnsubscribeLinkInvalid, Fallback: mailUnsubscribeLinkInvalidText})
		return
	}
	pageview.RenderPage(c, PreferencePageTemplate, view)
}

// Save 保存偏好中心勾选：subscribed / unsubscribe 两种动作。
func (h *preferenceHandle) Save(c *web.Ctx) {
	form, err := binding.ParseForm[maildto.PreferenceSaveForm](c)
	if err != nil {
		pageview.RenderFragmentStatus(c, http.StatusBadRequest, visitorMessageTemplate, mailMsg{Key: mailenums.ErrInvalidParam, Fallback: "请求不合法"})
		return
	}
	if serr := h.svc.UpdatePreferences(c.Request().Context(), preferenceToken(c, form.Token), form.ListIDs, preferenceAction(form.Action)); serr != nil {
		mailVisitorLogError(c, serr, "偏好中心保存失败")
		pageview.RenderFragmentStatus(c, http.StatusBadRequest, visitorMessageTemplate, mailMsg{Key: mailenums.ErrUnsubscribeLinkInvalid, Fallback: mailUnsubscribeLinkInvalidText})
		return
	}
	pageview.SuccessMessage(c, mailPreferenceDoneKey, "偏好已保存。")
}

// preferenceToken 取路径里的 token，缺失时退回表单字段。
func preferenceToken(c *web.Ctx, formToken string) string {
	if t := strings.TrimSpace(c.Param("token")); t != "" {
		return t
	}
	return strings.TrimSpace(formToken)
}

// preferenceAction 归一动作：只认 unsubscribe，其余按 subscribe。
func preferenceAction(raw string) string {
	if strings.TrimSpace(raw) == "unsubscribe" {
		return "unsubscribe"
	}
	return "subscribe"
}

// Confirm 处理 double opt-in 确认链接：把 pending 订阅置为 active。
func (h *preferenceHandle) Confirm(c *web.Ctx) {
	email, err := h.svc.ConfirmDoubleOptIn(c.Request().Context(), c.Param("token"))
	if err != nil {
		mailVisitorLogError(c, err, "订阅确认失败")
		pageview.RenderFragmentStatus(c, http.StatusBadRequest, visitorMessageTemplate, mailMsg{Key: mailenums.ErrUnsubscribeLinkInvalid, Fallback: "确认链接无效或已过期"})
		return
	}
	pageview.SuccessMessage(c, "mailOptInDone", "%s 的订阅已确认。", email)
}

// Subscribe 是公共订阅表单接口（站点前台可嵌入）。
func (h *preferenceHandle) Subscribe(c *web.Ctx) {
	req, err := binding.ParseJSON[maildto.SubscribeReq](c)
	if err != nil {
		pageview.FailParam(c, mailErrScene)
		return
	}
	req.ConsentIP = c.ClientIP()
	res, serr := h.svc.Subscribe(c.Request().Context(), req)
	if serr != nil {
		mailVisitorLogError(c, serr, "公共订阅失败")
		// 保留底层业务错误码、状态与文案：验证码错误（mailCaptchaBad）要能被前端区分出来，
		// 不能统一压成 invalidParam —— 用户重填验证码与重填邮箱是两种不同的引导。
		response.ErrorStatusAuto(c, mailErrScene, serr)
		return
	}
	response.Success(c, res)
}
