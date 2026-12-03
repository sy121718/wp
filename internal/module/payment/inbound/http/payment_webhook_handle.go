package paymenthttp

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	paymentdto "go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/outbound"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

func (h *paymentHandle) Methods(c *gin.Context) {
	q, err := binding.ParseQuery[paymentdto.AvailableQuery](c)
	if err != nil {
		view.FailScene(c, "payment", paymentenums.Err(paymentenums.Invalid))
		return
	}
	data, err := h.service.ListAvailableChannels(c.Request.Context(), q)
	if err != nil {
		view.FailScene(c, "payment", err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, data)
}

func (h *paymentHandle) Webhook(c *gin.Context) { h.receive(c, "webhook") }
func (h *paymentHandle) Report(c *gin.Context)  { h.receive(c, "external_report") }

func (h *paymentHandle) receive(c *gin.Context, direction string) {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil {
		c.Status(http.StatusRequestEntityTooLarge)
		return
	}
	target, err := notificationTarget(c, direction, raw)
	if err != nil {
		view.FailScene(c, "payment", err)
		return
	}
	ack, err := h.service.HandleWebhook(c.Request.Context(), target.ProjectID, target.ChannelCode, &outbound.RawWebhookReq{Body: raw, Header: c.Request.Header, Direction: direction})
	if err != nil {
		view.FailScene(c, "payment", err)
		return
	}
	if ack == "" {
		ack = "ok"
	}
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(ack))
}

func notificationTarget(c *gin.Context, direction string, raw []byte) (paymentdto.NotificationTarget, error) {
	if direction != "external_report" {
		return paymentdto.NotificationTarget{ProjectID: c.Param("projectId"), ChannelCode: c.Param("channelCode")}, nil
	}
	var target paymentdto.NotificationTarget
	if err := json.Unmarshal(raw, &target); err != nil || target.ProjectID == "" || target.ChannelCode == "" {
		return paymentdto.NotificationTarget{}, paymentenums.Err(paymentenums.Invalid)
	}
	return target, nil
}

func (h *paymentHandle) Return(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	query, err := binding.ParseQuery[paymentdto.ReturnQuery](c)
	if err != nil {
		view.FailParam(c, "payment")
		return
	}
	// 网关回跳的验签参数（如 sign_verify）由驱动按原始查询串核对，这里只绑定 ref。
	result, err := h.service.Return(c.Request.Context(), c.Param("projectId"), c.Param("channelCode"), query.Ref, c.Request.URL.Query())
	if err != nil {
		view.FailScene(c, "payment", err)
		return
	}
	view.RenderBare(c, "fragments/site_payment_return.html", result)
}
