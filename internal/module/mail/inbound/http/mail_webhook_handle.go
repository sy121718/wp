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
	token := strings.TrimSpace(c.Param("accountToken"))
	if token == "" {
		c.Status(http.StatusNotFound)
		return
	}
	ctx := c.Request.Context()
	account, err := h.svc.AccountByWebhookToken(ctx, token)
	if err != nil || account == nil {
		c.Status(http.StatusNotFound)
		return
	}
	body, rerr := io.ReadAll(io.LimitReader(c.Request.Body, webhookBodyLimit+1))
	if rerr != nil || len(body) > webhookBodyLimit {
		c.Status(http.StatusRequestEntityTooLarge)
		return
	}
	if verr := h.svc.IngestProviderEvent(ctx, account, c.Request, body); verr != nil {
		// 验签失败与解析失败都返回 401：不泄漏内部原因，也不写库。
		c.Status(http.StatusUnauthorized)
		return
	}
	c.Status(http.StatusOK)
}
