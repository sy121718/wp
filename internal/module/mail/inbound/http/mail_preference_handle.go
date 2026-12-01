package mailhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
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
func (h *preferenceHandle) Page(c *gin.Context) {
	view, err := h.svc.PreferenceCenter(c.Request.Context(), c.Param("token"))
	if err != nil {
		mailVisitorLogError(c, err, "偏好中心读取失败")
		c.String(http.StatusBadRequest,
			mailVisitorText(c, mailenums.ErrUnsubscribeLinkInvalid, mailUnsubscribeLinkInvalidText))
		return
	}
	pageview.RenderPage(c, PreferencePageTemplate, view)
}

// Save 保存偏好中心勾选：subscribed / unsubscribe 两种动作。
func (h *preferenceHandle) Save(c *gin.Context) {
	form, err := binding.ParseForm[maildto.PreferenceSaveForm](c)
	if err != nil {
		c.String(http.StatusBadRequest, mailVisitorText(c, mailenums.ErrInvalidParam, "请求不合法"))
		return
	}
	action := "subscribe"
	if strings.TrimSpace(form.Action) == "unsubscribe" {
		action = "unsubscribe"
	}
	token := c.Param("token")
	if token == "" {
		token = strings.TrimSpace(form.Token)
	}
	if err := h.svc.UpdatePreferences(c.Request.Context(), token, form.ListIDs, action); err != nil {
		mailVisitorLogError(c, err, "偏好中心保存失败")
		c.String(http.StatusBadRequest,
			mailVisitorText(c, mailenums.ErrUnsubscribeLinkInvalid, mailUnsubscribeLinkInvalidText))
		return
	}
	pageview.SuccessMessage(c, mailPreferenceDoneKey, "偏好已保存。")
}

// Confirm 处理 double opt-in 确认链接：把 pending 订阅置为 active。
func (h *preferenceHandle) Confirm(c *gin.Context) {
	email, err := h.svc.ConfirmDoubleOptIn(c.Request.Context(), c.Param("token"))
	if err != nil {
		mailVisitorLogError(c, err, "订阅确认失败")
		c.String(http.StatusBadRequest,
			mailVisitorText(c, mailenums.ErrUnsubscribeLinkInvalid, "确认链接无效或已过期"))
		return
	}
	pageview.SuccessMessage(c, "mailOptInDone", "%s 的订阅已确认。", email)
}

// Subscribe 是公共订阅表单接口（站点前台可嵌入）。
func (h *preferenceHandle) Subscribe(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SubscribeReq](c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "message": "请求不合法"})
		return
	}
	req.ConsentIP = c.ClientIP()
	res, serr := h.svc.Subscribe(c.Request.Context(), req)
	if serr != nil {
		mailVisitorLogError(c, serr, "公共订阅失败")
		c.JSON(statusOf(serr), gin.H{"code": statusOf(serr), "message": mailVisitorText(c, mailenums.ErrInvalidParam, "订阅失败")})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "ok", "data": res})
}

func statusOf(err error) int {
	if err == nil {
		return http.StatusOK
	}
	return http.StatusBadRequest
}
