package mailhttp

import (
	"context"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

const (
	// PreferencePageTemplate 是访客偏好中心页（无脚本可用）。
	PreferencePageTemplate = "site/mail_preference.html"
	// mailPreferenceDoneKey 是订阅成功提示词条。
	mailPreferenceDoneKey = "mailPrefSaved"
)

// preferenceHandle 是访客偏好中心与 double opt-in 确认控制器。
type preferenceHandle struct {
	preferenceCenter   func(ctx context.Context, token string) (*maildto.PreferenceCenterView, error)
	updatePreferences  func(ctx context.Context, token string, listIDs []uint64, action string) error
	confirmDoubleOptIn func(ctx context.Context, token string) (string, error)
	subscribe          func(ctx context.Context, req *maildto.SubscribeReq) (*maildto.SubscribeResp, error)
}

// NewPreferenceHandle 构造偏好中心控制器。
func NewPreferenceHandle(svc *mailservice.Service) *preferenceHandle {
	return &preferenceHandle{
		preferenceCenter:   svc.PreferenceCenter,
		updatePreferences:  svc.UpdatePreferences,
		confirmDoubleOptIn: svc.ConfirmDoubleOptIn,
		subscribe:          svc.Subscribe,
	}
}

// Page 渲染偏好中心：展示联系人所属公共列表与勾选状态。
func (h *preferenceHandle) Page(c *web.Ctx) (web.Result, error) {
	data, err := h.preferenceCenter(c.Context(), c.Param("token"))
	if err != nil {
		mailVisitorLogError(c, err, "偏好中心读取失败")
		return visitorBadRequest(c, mailenums.ErrUnsubscribeLinkInvalid, mailUnsubscribeLinkInvalidText), nil
	}
	return c.View(PreferencePageTemplate, data), nil
}

// Save 保存偏好中心勾选：subscribed / unsubscribe 两种动作。
func (h *preferenceHandle) Save(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[maildto.PreferenceSaveForm](c)
	if err != nil {
		return visitorBadRequest(c, mailenums.ErrInvalidParam, "请求不合法"), nil
	}
	if serr := h.updatePreferences(c.Context(), preferenceToken(c, form.Token), form.ListIDs, preferenceAction(form.Action)); serr != nil {
		mailVisitorLogError(c, serr, "偏好中心保存失败")
		return visitorBadRequest(c, mailenums.ErrUnsubscribeLinkInvalid, mailUnsubscribeLinkInvalidText), nil
	}
	return web.SuccessMessage(mailPreferenceDoneKey, "偏好已保存。"), nil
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
func (h *preferenceHandle) Confirm(c *web.Ctx) (web.Result, error) {
	email, err := h.confirmDoubleOptIn(c.Context(), c.Param("token"))
	if err != nil {
		mailVisitorLogError(c, err, "订阅确认失败")
		return visitorBadRequest(c, mailenums.ErrUnsubscribeLinkInvalid, "确认链接无效或已过期"), nil
	}
	return web.SuccessMessage("mailOptInDone", "%s 的订阅已确认。", email), nil
}

// Subscribe 是公共订阅表单接口（站点前台可嵌入）。
func (h *preferenceHandle) Subscribe(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SubscribeReq](c)
	if err != nil {
		return nil, err
	}

	req.ConsentIP = c.ClientIP()

	res, err := h.subscribe(c.Context(), req)
	if err != nil {
		mailVisitorLogError(c, err, "公共订阅失败")
		return nil, err
	}

	return res, nil
}
