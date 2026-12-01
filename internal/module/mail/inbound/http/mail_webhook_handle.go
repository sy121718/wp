package mailhttp

import (
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	mailcontract "go_wp/internal/module/mail/contract"
)

// webhookBodyLimit 是入站回调的请求体上限：事件载荷通常几 KB，超过即拒绝。
const webhookBodyLimit = 1 << 20

// webhookHandle 是投递商入站回调控制器（访客业务端点：不走登录与 CSRF）。
type webhookHandle struct {
	svc mailcontract.ProviderEventService
}

// NewWebhookHandle 构造入站回调控制器。
func NewWebhookHandle(svc mailcontract.ProviderEventService) *webhookHandle {
	return &webhookHandle{svc: svc}
}

// Receive 处理 POST /webhooks/mail/:accountToken：
// 定位账号 → 验签（失败 401 且不写库）→ 解析 → 入队 → 尽快 200。
func (h *webhookHandle) Receive(c *gin.Context) {
	if status := h.receive(c); status != http.StatusOK {
		c.Status(status)
		return
	}
	c.Status(http.StatusOK)
}

// receive 执行定位账号 → 读体（限长）→ 验签解析，返回应回给调用方的状态码。
func (h *webhookHandle) receive(c *gin.Context) int {
	account, err := h.svc.AccountByWebhookToken(c.Request.Context(), strings.TrimSpace(c.Param("accountToken")))
	if err != nil || account == nil {
		return http.StatusNotFound
	}
	body, rerr := io.ReadAll(io.LimitReader(c.Request.Body, webhookBodyLimit+1))
	if rerr != nil || len(body) > webhookBodyLimit {
		return http.StatusRequestEntityTooLarge
	}
	if verr := h.svc.IngestProviderEvent(c.Request.Context(), account, c.Request, body); verr != nil {
		return http.StatusUnauthorized
	}
	return http.StatusOK
}
