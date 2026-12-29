package mailhttp

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

const (
	visitorMessageTemplate         = "site/visitor_message.txt"
	mailTrackLinkInvalidText       = "链接无效或已过期"
	mailUnsubscribeLinkInvalidText = "退订链接无效或已过期"
)

// visitorBadRequest 只接收公开错误事实。内部诊断留在日志，访客端仍返回原有的 400 消息片段。
func visitorBadRequest(c *web.Ctx, key, fallback string) web.Result {
	failure := response.ResolveFailure(c, http.StatusBadRequest, "mail", facing.NewMessage(key, fallback))
	return c.FragmentStatus(http.StatusBadRequest, visitorMessageTemplate, failure)
}

// trackingHandle 是邮件追踪与退订的访客面控制器。
type trackingHandle struct {
	parseTrackToken    func(token string) (p maildto.TrackPayload, err error)
	recordClickEvent   func(ctx context.Context, p maildto.TrackPayload, ip, ua string)
	unsubscribeByToken func(ctx context.Context, token, ip, ua string) (email string, err error)
	recordOpenEvent    func(ctx context.Context, p maildto.TrackPayload, ip, ua string)
}

// NewTrackingHandle 构造邮件追踪控制器。
func NewTrackingHandle(svc *mailservice.Service) *trackingHandle {
	return &trackingHandle{
		parseTrackToken:    svc.ParseTrackToken,
		recordClickEvent:   svc.RecordClickEvent,
		unsubscribeByToken: svc.UnsubscribeByToken,
		recordOpenEvent:    svc.RecordOpenEvent,
	}
}

var transparentGIF = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
	0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x21, 0xf9, 0x04, 0x01, 0x00, 0x00, 0x00,
	0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02,
	0x44, 0x01, 0x00, 0x3b,
}

// Open 记录打开事件并返回透明占位图。
// 只接受 purpose=open 的 token：点击/退订/确认 token 拿来当像素打点一律不记事件。
func (h *trackingHandle) Open(c *web.Ctx) (web.Result, error) {
	token := strings.TrimSuffix(c.Param("token"), ".gif")
	if p, err := h.parseTrackToken(token); err == nil && p.Purpose == maildto.TrackPurposeOpen {
		h.recordOpenEvent(c.Context(), p, c.ClientIP(), c.Request().UserAgent())
	}
	return web.Bytes("image/gif", transparentGIF), nil
}

// Click 记录点击事件并跳回原链接。只允许 http/https，防止被签发的 token 携带危险协议。
func (h *trackingHandle) Click(c *web.Ctx) (web.Result, error) {
	p, err := h.parseTrackToken(c.Param("token"))
	if err != nil || p.Purpose != maildto.TrackPurposeClick || !isRedirectableURL(p.URL) {
		mailVisitorLog(c, err, "邮件点击链路处理失败")
		return visitorBadRequest(c, mailenums.ErrTrackLinkInvalid, mailTrackLinkInvalidText), nil
	}
	h.recordClickEvent(c.Context(), p, c.ClientIP(), c.Request().UserAgent())
	return web.Redirect(http.StatusFound, p.URL), nil
}

// isRedirectableURL 只放行 http/https 绝对地址，其余一律按无效链接处理。
func isRedirectableURL(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return true
	}
	return false
}

// Unsubscribe 按令牌退订收件人。
func (h *trackingHandle) Unsubscribe(c *web.Ctx) (web.Result, error) {
	email, err := h.unsubscribeByToken(c.Context(), c.Param("token"), c.ClientIP(), c.Request().UserAgent())
	if err != nil {
		mailVisitorLogError(c, err, "邮件退订链路处理失败")
		// 验签/查不到联系人都是「链接无效」这一受控业务事实。
		// 该端点与点击端点同形：访客拿到纯文本结论，不是 HTML 片段也不是 JSON。
		return visitorBadRequest(c, mailenums.ErrUnsubscribeLinkInvalid, mailUnsubscribeLinkInvalidText), nil
	}
	// 退订成功是提示类响应：文案、结构与语言归公共成功组件与 Jet 取词，
	// 控制器只交明确的消息事实（收件地址作为参数）。
	return web.SuccessMessage("mailUnsubDone", "%s 不会再收到我们的营销邮件。", email), nil
}

// UnsubscribeOneClick 处理 RFC 8058 One-Click 退订：只接受带 List-Unsubscribe=One-Click 的 POST。
// 无二次确认页，直接退订并以 200 结束；缺少参数或令牌无效返回 4xx 且不泄漏内部信息。
func (h *trackingHandle) UnsubscribeOneClick(c *web.Ctx) (web.Result, error) {
	if !hasOneClickBody(c.Request()) {
		return visitorBadRequest(c, mailenums.ErrUnsubscribeOneClickMissing, mailUnsubscribeOneClickMissingText), nil
	}
	email, err := h.unsubscribeByToken(c.Context(), c.Param("token"), c.ClientIP(), c.Request().UserAgent())
	if err != nil {
		mailVisitorLogError(c, err, "邮件 One-Click 退订链路处理失败")
		return visitorBadRequest(c, mailenums.ErrUnsubscribeLinkInvalid, mailUnsubscribeLinkInvalidText), nil
	}
	return web.Bytes("text/plain; charset=utf-8", []byte(email)), nil
}

// hasOneClickBody 校验请求体是否含 RFC 8058 规定的 List-Unsubscribe=One-Click。
func hasOneClickBody(r *http.Request) bool {
	if r == nil || r.Body == nil {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, oneClickBodyLimit+1))
	if err != nil || int64(len(body)) > oneClickBodyLimit {
		return false
	}
	for _, part := range strings.Split(string(body), "&") {
		if strings.TrimSpace(part) == "List-Unsubscribe=One-Click" {
			return true
		}
	}
	return false
}

const (
	// oneClickBodyLimit 是 One-Click 请求体的上限：合法载荷只有几十字节。
	oneClickBodyLimit                  = 1024
	mailUnsubscribeOneClickMissingText = "缺少 One-Click 退订参数"
)
