package mailhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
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
	if serr := h.svc.UpdatePreferences(c.Request.Context(), preferenceToken(c, form.Token), form.ListIDs, preferenceAction(form.Action)); serr != nil {
		mailVisitorLogError(c, serr, "偏好中心保存失败")
		c.String(http.StatusBadRequest,
			mailVisitorText(c, mailenums.ErrUnsubscribeLinkInvalid, mailUnsubscribeLinkInvalidText))
		return
	}
	pageview.SuccessMessage(c, mailPreferenceDoneKey, "偏好已保存。")
}

// preferenceToken 取路径里的 token，缺失时退回表单字段。
func preferenceToken(c *gin.Context, formToken string) string {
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
		// 保留底层业务错误码、状态与文案：验证码错误（mailCaptchaBad）要能被前端区分出来，
		// 不能统一压成 invalidParam —— 用户重填验证码与重填邮箱是两种不同的引导。
		status := statusOf(serr)
		c.JSON(status, gin.H{"code": status, "message": subscribeErrorMessage(c, serr)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "ok", "data": res})
}

// subscribeErrorMessage 优先用底层业务错误的 key 取词，取不到再回退通用文案。
func subscribeErrorMessage(c *gin.Context, err error) string {
	if fact, ok := facing.FactOf(err); ok && strings.TrimSpace(fact.Key) != "" {
		fallback := fact.Fallback
		if fallback == "" {
			fallback = "订阅失败"
		}
		return mailVisitorText(c, fact.Key, fallback)
	}
	return mailVisitorText(c, mailenums.ErrInvalidParam, "订阅失败")
}

// statusOf 取业务错误声明的 HTTP 状态（如 double opt-in pending 的 202），未声明按 400。
func statusOf(err error) int {
	if err == nil {
		return http.StatusOK
	}
	if status, ok := facing.StatusOf(err); ok {
		return status
	}
	return http.StatusBadRequest
}
