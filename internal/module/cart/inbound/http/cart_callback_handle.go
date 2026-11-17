package carthttp

import (
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const maxCallbackBody = 64 << 10

type CallbackHandle struct {
	svc cartcontract.CartService
}

func NewCallbackHandle(svc cartcontract.CartService) *CallbackHandle {
	return &CallbackHandle{svc: svc}
}

func (h *CallbackHandle) PaymentCallback(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxCallbackBody))
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "cart", facing.New(cartenums.ErrInvalidParam))
		return
	}
	query, err := binding.ParseQuery[cartdto.PaymentCallbackQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "cart")
		return
	}
	headers := make(map[string]string, len(c.Request.Header))
	for k, v := range c.Request.Header {
		if len(v) == 0 {
			continue
		}
		headers[strings.ToLower(k)] = v[0]
	}
	res, serr := h.svc.HandlePaymentCallback(c.Request.Context(), &cartdto.PaymentCallbackReq{
		ProjectID: strings.TrimSpace(query.ProjectID),
		Headers:   headers,
		RawBody:   raw,
	})
	if serr != nil {
		if msg := callbackErrorKey(serr.Error()); msg != "" {
			pageview.FailStatus(c, http.StatusBadRequest, "cart", facing.New(msg))
		} else {
			logger.Scene("cart").Error(serr, "支付回调处理失败")
			pageview.FailStatus(c, http.StatusBadRequest, "cart", facing.New(cartenums.ErrInternal))
		}
		return
	}
	response.SuccessWithMessage(c, cartenums.MsgCallbackReceived, res)
}

func callbackErrorKey(raw string) string {
	msg := strings.TrimSpace(raw)
	for _, key := range []string{
		cartenums.ErrCallbackSignature,
		cartenums.ErrCallbackOrderMissing,
		cartenums.ErrCallbackAmountMismatch,
		cartenums.ErrPaymentFailed,
	} {
		if msg == key || strings.HasPrefix(msg, key+"：") || strings.HasPrefix(msg, key+":") {
			return key
		}
	}
	return ""
}
