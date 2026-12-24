package paymenthttp

import (
	"io"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	paymentdto "go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/outbound"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

func enforcePaymentSiteProject(c *web.Ctx, projectID *string) bool {
	if trustedProjectID, _, _, _, ok := builtin.SiteScopeFromCtx(c); ok && trustedProjectID != "" {
		if strings.TrimSpace(*projectID) != "" && *projectID != trustedProjectID {
			c.AbortWithStatus(http.StatusForbidden)
			return false
		}
		*projectID = trustedProjectID
	}
	return true
}

func (h *paymentHandle) Methods(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[paymentdto.AvailableQuery](c)
	if err != nil {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	if !enforcePaymentSiteProject(c, &q.ProjectID) {
		return nil, nil
	}
	data, err := h.service.ListAvailableChannels(c.Request().Context(), q)
	if err != nil {
		return nil, err
	}
	c.SetHeader("Cache-Control", "no-store")
	return web.OK(data), nil
}

func (h *paymentHandle) Webhook(c *web.Ctx) (web.Result, error) { return h.receive(c, "webhook") }
func (h *paymentHandle) Report(c *web.Ctx) (web.Result, error) {
	return h.receive(c, "external_report")
}

func (h *paymentHandle) receive(c *web.Ctx, direction string) (web.Result, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer(), c.Request().Body, 64<<10))
	if err != nil {
		c.WriteHeader(http.StatusRequestEntityTooLarge)
		return nil, nil
	}
	target, err := notificationTarget(c, direction, raw)
	if err != nil {
		return nil, err
	}
	ack, err := h.service.HandleWebhook(c.Request().Context(), target.ProjectID, target.ChannelCode, &outbound.RawWebhookReq{Body: raw, Header: c.Request().Header, Direction: direction})
	if err != nil {
		return nil, err
	}
	if ack == "" {
		ack = "ok"
	}
	c.Bytes(http.StatusOK, "text/plain; charset=utf-8", []byte(ack))
	return nil, nil
}

func notificationTarget(c *web.Ctx, direction string, raw []byte) (paymentdto.NotificationTarget, error) {
	if direction != "external_report" {
		return paymentdto.NotificationTarget{ProjectID: c.Param("projectId"), ChannelCode: c.Param("channelCode")}, nil
	}
	var target paymentdto.NotificationTarget
	if err := json.Unmarshal(raw, &target); err != nil || target.ProjectID == "" || target.ChannelCode == "" {
		return paymentdto.NotificationTarget{}, paymentenums.Err(paymentenums.Invalid)
	}
	return target, nil
}

func (h *paymentHandle) Return(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	query, err := binding.Query[paymentdto.ReturnQuery](c)
	if err != nil {
		return nil, err
	}
	// 网关回跳的验签参数（如 sign_verify）由驱动按原始查询串核对，这里只绑定 ref。
	result, err := h.service.Return(c.Request().Context(), c.Param("projectId"), c.Param("channelCode"), query.Ref, c.Request().URL.Query())
	if err != nil {
		return nil, err
	}
	return c.BareView("fragments/site_payment_return.html", result), nil
}

func (h *paymentHandle) MockCashier(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	query, err := binding.Query[paymentdto.ReturnQuery](c)
	if err != nil {
		return nil, err
	}
	result, err := h.service.MockCashier(c.Request().Context(), c.Param("projectId"), c.Param("channelCode"), query.Ref)
	if err != nil {
		return nil, err
	}
	return c.BareView("fragments/site_payment_mock.html", result), nil
}

func (h *paymentHandle) MockComplete(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[paymentdto.MockCompleteReq](c)
	if err != nil {
		return nil, err
	}
	result, err := h.service.CompleteMockPayment(c.Request().Context(), form)
	if err != nil {
		return nil, err
	}
	return c.BareView("fragments/site_payment_return.html", result), nil
}
