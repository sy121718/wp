package paymentservice

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/module/order/contract"
	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
)

// Return 仅通过已登记的支付标识查询网关状态。
func (s *Service) Return(ctx context.Context, project, code, ref string, query url.Values) (*paymentdto.ReturnReceipt, error) {
	if _, err := uuid.Parse(project); err != nil {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	if _, err := uuid.Parse(ref); err != nil {
		return nil, paymentenums.Err(paymentenums.Missing)
	}
	var row model.Transaction
	var channel model.Channel
	err := s.store.Transaction(ctx, project, func(tx *gorm.DB) error {
		var err error
		row, err = s.store.ReturnTransactionTx(tx, project, code, ref)
		if err != nil {
			return err
		}
		channel, err = s.store.ChannelTx(tx, project, code, false)
		return err
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, paymentenums.Err(paymentenums.Missing)
	}
	if err != nil {
		return nil, err
	}
	out := &paymentdto.ReturnReceipt{OrderNo: row.OrderNo, Status: row.Status}
	if row.ErrorCode == "manual_review" {
		out.Status = "pending"
		return out, nil
	}
	gateway := s.gateways[channel.Driver]
	if row.Status == "succeeded" || row.ProviderTradeNo == "" || gateway == nil {
		return out, nil
	}
	cfg, err := s.runtime(channel)
	if err != nil {
		return nil, err
	}
	var event *outbound.WebhookEvent
	if strings.HasPrefix(channel.Driver, "wintopay_") && query.Get("sign_verify") != "" {
		event, err = gateway.VerifyWebhook(ctx, cfg, &outbound.RawWebhookReq{Direction: "return", Query: query})
		if err != nil {
			return nil, paymentenums.Err(paymentenums.Unauthorized)
		}
	} else {
		event, err = gateway.Query(ctx, cfg, &outbound.QueryReq{OrderNo: row.OrderNo, ProviderTradeNo: row.ProviderTradeNo, ProviderRequestID: row.ProviderRequestID})
	}
	if errors.Is(err, outbound.ErrUnsupported) {
		return out, nil
	}
	if err != nil || event == nil {
		return out, nil
	}
	if event.ProviderTradeNo != row.ProviderTradeNo || !strings.EqualFold(event.Currency, row.Currency) || event.AmountMinor != row.AmountMinor {
		return nil, paymentenums.Err(paymentenums.Mismatch)
	}
	if event.EventType == outbound.EventApproved {
		event, err = s.captureApproved(ctx, channel, cfg, gateway, event)
		if err != nil {
			return nil, err
		}
	}
	if event.EventType != outbound.EventPaid {
		return out, nil
	}
	var settled *ordercontract.PaymentSettlementResult
	err = s.store.Transaction(ctx, project, func(tx *gorm.DB) error {
		var err error
		settled, err = s.applyEventTx(ctx, tx, channel, event)
		if err != nil {
			return err
		}
		return s.store.AppendWebhookTx(tx, &model.WebhookLog{ID: uuid.NewString(), ProjectID: project, ChannelID: &channel.ID, Driver: channel.Driver, Direction: "return", OrderNo: row.OrderNo, ProviderTradeNo: row.ProviderTradeNo, Verified: true, HTTPStatus: 200, HeadersJSON: map[string]string{}, CreateTime: time.Now()})
	})
	if err != nil {
		return nil, err
	}
	if settled != nil {
		s.ledger.DispatchOrderPaid(ctx, settled)
	}
	out.Status = "succeeded"
	if settled != nil && (settled.NeedsManualReview || settled.AlreadySettled && settled.TransactionID != event.ProviderTradeNo) {
		out.Status = "pending"
	}
	return out, nil
}
