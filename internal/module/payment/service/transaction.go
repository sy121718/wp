package paymentservice

import (
	"context"
	"errors"
	"math"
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
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

func chargeKey(orderNo string) string { return "charge:" + orderNo }

// Initiate 先登记订单支付操作，再发起网关请求。
func (s *Service) Initiate(ctx context.Context, in *paymentdto.InitiateReq) (*paymentdto.PaymentAction, error) {
	if in == nil || in.ProjectID == "" || in.OrderID == 0 || in.OrderNo == "" || in.AmountMinor <= 0 || !outbound.KnownCurrency(in.Currency) {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	channel, err := s.channelCached(ctx, in.ProjectID, in.ChannelCode)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, paymentenums.Err(paymentenums.Missing)
	}
	if err != nil {
		return nil, err
	}
	if !available(channel, in.Currency, in.AmountMinor) || !countryAllowed(channel, in.Shipping.Country) || s.gateways[channel.Driver] == nil {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	var row model.Transaction
	inserted := false
	isRetry := false
	err = s.store.Transaction(ctx, in.ProjectID, func(tx *gorm.DB) error {
		now := time.Now().Truncate(time.Microsecond)
		row = model.Transaction{ID: uuid.NewString(), ProjectID: in.ProjectID, OrderID: in.OrderID, OrderNo: in.OrderNo, ChannelID: channel.ID, ChannelCode: channel.Code, Driver: channel.Driver, Kind: "charge", Status: "pending", Currency: strings.ToUpper(in.Currency), AmountMinor: in.AmountMinor, IdempotencyKey: chargeKey(in.OrderNo), ActionPayload: map[string]any{}, FeeRateBPS: channel.FeeRateBPS, FeeFixedCents: channel.FeeFixedCents, CreateTime: now, UpdateTime: now}
		inserted, err = s.store.InsertTransactionTx(tx, &row)
		if err != nil || inserted {
			return err
		}
		row, err = s.store.TransactionTx(tx, in.ProjectID, row.IdempotencyKey, true)
		if err != nil {
			return err
		}
		if row.OrderID != in.OrderID || row.AmountMinor != in.AmountMinor || !strings.EqualFold(row.Currency, in.Currency) {
			return paymentenums.Err(paymentenums.Conflict)
		}
		if row.Status == "failed" && row.ErrorCode == "gateway_failed" {
			return paymentenums.Err(paymentenums.Conflict)
		}
		if row.Status == "failed" || row.Status == "cancelled" {
			isRetry = row.ErrorCode != "runtime_config_error" && row.ErrorCode != "invalid_url"
			row.ChannelID = channel.ID
			row.ChannelCode = channel.Code
			row.Driver = channel.Driver
			row.Status = "pending"
			row.ProviderTradeNo = ""
			row.ProviderRequestID = ""
			row.ActionType = ""
			row.ActionPayload = map[string]any{}
			row.ErrorCode = ""
			row.ErrorMessage = ""
			row.FeeRateBPS = channel.FeeRateBPS
			row.FeeFixedCents = channel.FeeFixedCents
			row.UpdateTime = now
			inserted = true
			return s.store.UpdateTransactionTx(tx, &row)
		}
		if row.ChannelID != channel.ID {
			return paymentenums.Err(paymentenums.Conflict)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !inserted {
		if row.Status == "succeeded" {
			return &paymentdto.PaymentAction{Type: paymentdto.ActionNone}, nil
		}
		if row.OrderID != in.OrderID || row.ChannelID != channel.ID || row.AmountMinor != in.AmountMinor || !strings.EqualFold(row.Currency, in.Currency) || row.ActionType == "" {
			return nil, paymentenums.Err(paymentenums.Conflict)
		}
		var action paymentdto.PaymentAction
		raw, err := json.Marshal(row.ActionPayload)
		if err != nil {
			return nil, err
		}
		return &action, json.Unmarshal(raw, &action)
	}
	started := time.Now()
	cfg, err := s.runtime(channel)
	if err != nil {
		return nil, s.logGatewayInitiateFailure(ctx, row, started, paymentenums.Err(paymentenums.Unavailable), "runtime_config_error")
	}
	req := *in
	req.IdempotencyKey = row.ID
	if isRetry {
		req.IdempotencyKey = uuid.NewString()
	}
	if channel.Driver == "external_app" && req.NotifyURL != "" {
		target, err := url.Parse(req.NotifyURL)
		if err != nil {
			return nil, s.logGatewayInitiateFailure(ctx, row, started, paymentenums.Err(paymentenums.Invalid), "invalid_url")
		}
		target.Path = "/api/site/payments/external/report"
		target.RawPath = ""
		req.NotifyURL = target.String()
	}
	if req.ReturnURL != "" {
		target, err := url.Parse(req.ReturnURL)
		if err != nil {
			return nil, s.logGatewayInitiateFailure(ctx, row, started, paymentenums.Err(paymentenums.Invalid), "invalid_url")
		}
		q := target.Query()
		q.Set("ref", row.ID)
		target.RawQuery = q.Encode()
		req.ReturnURL = target.String()
	}
	out, err := s.gateways[channel.Driver].Initiate(ctx, cfg, &req)
	if err != nil || out == nil || outbound.ValidateAction(channel.Driver, out.Action) != nil {
		failure := paymentenums.Err(paymentenums.Unavailable)
		return nil, s.logGatewayInitiateFailure(ctx, row, started, failure, "gateway_failed")
	}
	if channel.Driver == "wintopay_redirect" && (out.ProviderTradeNo == "" || out.ProviderRequestID == "" || out.Currency == "" || out.AmountMinor <= 0) {
		return nil, s.logGatewayInitiateFailure(ctx, row, started, paymentenums.Err(paymentenums.Mismatch), "gateway_mismatch")
	}
	if out.Currency != "" && !strings.EqualFold(out.Currency, row.Currency) || out.AmountMinor != 0 && out.AmountMinor != row.AmountMinor {
		return nil, s.logGatewayInitiateFailure(ctx, row, started, paymentenums.Err(paymentenums.Mismatch), "gateway_mismatch")
	}
	expectedUpdateTime := row.UpdateTime.Truncate(time.Microsecond)
	if channel.Driver == "mock" && out.Action.RedirectURL != "" {
		// 模拟收银台按交易主键 ID 定位；失败/取消重试使用新的 IdempotencyKey 仅用于区分上游交易号。
		if target, perr := url.Parse(out.Action.RedirectURL); perr == nil {
			q := target.Query()
			q.Set("ref", row.ID)
			target.RawQuery = q.Encode()
			out.Action.RedirectURL = target.String()
		}
	}
	raw, err := json.Marshal(out.Action)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &row.ActionPayload); err != nil {
		return nil, err
	}
	row.ActionType, row.ProviderTradeNo, row.ProviderRequestID, row.Status, row.UpdateTime = out.Action.Type, out.ProviderTradeNo, out.ProviderRequestID, "requires_action", time.Now().Truncate(time.Microsecond)
	if out.Action.Type == paymentdto.ActionNone {
		row.Status = "pending"
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	alreadySucceeded := false
	staleAttempt := false
	if err := s.store.Transaction(finish, row.ProjectID, func(tx *gorm.DB) error {
		// 二阶段写回先锁行：避免早到的支付成功 webhook 或并发新重试被滞后的发起响应覆盖。
		cur, lerr := s.store.TransactionTx(tx, row.ProjectID, row.IdempotencyKey, true)
		if lerr != nil {
			return lerr
		}
		if cur.Status == "succeeded" {
			alreadySucceeded = true
			return s.store.AppendWebhookTx(tx, gatewayInitiateLog(cur, started, 200, ""))
		}
		if cur.Status != "pending" || cur.ChannelID != row.ChannelID || cur.ChannelCode != row.ChannelCode || cur.Driver != row.Driver || cur.ActionType != "" || cur.ProviderTradeNo != "" || !cur.UpdateTime.Truncate(time.Microsecond).Equal(expectedUpdateTime) {
			staleAttempt = true
			return s.store.AppendWebhookTx(tx, gatewayInitiateLog(row, started, 409, "stale_initiate"))
		}
		if err := s.store.UpdateTransactionTx(tx, &row); err != nil {
			return err
		}
		return s.store.AppendWebhookTx(tx, gatewayInitiateLog(row, started, 200, ""))
	}); err != nil {
		return nil, err
	}
	if alreadySucceeded {
		return &paymentdto.PaymentAction{Type: paymentdto.ActionNone}, nil
	}
	if staleAttempt {
		return nil, paymentenums.Err(paymentenums.Conflict)
	}
	if channel.Driver == "mock" {
		if flow, _ := channel.PublicConfig["flow"].(string); flow == "instant" {
			if _, err := s.completeMockInternal(ctx, row.ProjectID, row.ChannelCode, row.ID, "paid", "", true); err != nil {
				return nil, err
			}
		}
	}
	return &out.Action, nil
}

func feeAmount(amount int64, bps int, fixed int64) (int64, error) {
	if amount <= 0 || bps < 0 || bps > 10000 || fixed < 0 {
		return 0, paymentenums.Err(paymentenums.Invalid)
	}
	rate := int64(bps)
	fee := amount/10000*rate + (amount%10000*rate+5000)/10000
	if fee > math.MaxInt64-fixed {
		return 0, paymentenums.Err(paymentenums.Invalid)
	}
	return fee + fixed, nil
}

// HandleWebhook 验签并在支付、订单和手续费共用的事务中处理事件。
func (s *Service) HandleWebhook(ctx context.Context, project, code string, in *outbound.RawWebhookReq) (ack string, failure error) {
	if _, err := uuid.Parse(project); err != nil || in == nil {
		return "", paymentenums.Err(paymentenums.Invalid)
	}
	now := time.Now()
	log := &model.WebhookLog{ID: uuid.NewString(), ProjectID: project, Direction: in.Direction, HeadersJSON: map[string]string{}, CreateTime: now}
	if log.Direction != "external_report" && log.Direction != "return" {
		log.Direction = "webhook"
	}
	if len(in.Body) > 0 {
		log.PayloadText = "[已省略原始报文]"
	}
	var channel model.Channel
	var outcome *ordercontract.PaymentSettlementResult
	var refundKey string
	defer func() {
		if failure == nil || log.ChannelID == nil {
			// 未通过工程/通道存在性校验的请求不得写入不可删除的回调日志表，防止垃圾日志灌爆。
			return
		}
		log.ErrorMessage, log.HTTPStatus, log.LatencyMS = "payment_processing_failed", 500, int(time.Since(now).Milliseconds())
		if status, ok := facing.StatusOf(failure); ok {
			log.HTTPStatus = status
		}
		auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := s.store.Transaction(auditCtx, project, func(tx *gorm.DB) error { return s.store.AppendWebhookTx(tx, log) }); err != nil {
			failure = errors.Join(failure, err)
		}
	}()
	if err := s.store.Transaction(ctx, project, func(tx *gorm.DB) error {
		var err error
		channel, err = s.store.ChannelTx(tx, project, code, false)
		return err
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", paymentenums.Err(paymentenums.Missing)
		}
		return "", err
	}
	log.ChannelID, log.Driver = &channel.ID, channel.Driver
	g := s.gateways[channel.Driver]
	if g == nil || (log.Direction == "external_report" && channel.Driver != "external_app") {
		return "", paymentenums.Err(paymentenums.Invalid)
	}
	cfg, err := s.runtime(channel)
	if err != nil {
		return "", err
	}
	event, err := g.VerifyWebhook(ctx, cfg, in)
	if err != nil || event == nil {
		if channel.Driver == "external_app" {
			return "", paymentenums.Err(paymentenums.Unauthorized)
		}
		return "", paymentenums.Err(paymentenums.Invalid)
	}
	log.Verified, log.HTTPStatus = true, 200
	log.OrderNo, log.ProviderTradeNo = safeLogReference(event.OrderNo, 40), safeLogReference(event.ProviderTradeNo, 128)
	log.PayloadText = string(safeEventSummary(event))
	if event.EventType == "" {
		err := s.store.Transaction(ctx, project, func(tx *gorm.DB) error { return s.store.AppendWebhookTx(tx, log) })
		return event.AckBody, err
	}
	if event.EventType == outbound.EventApproved {
		event, err = s.captureApproved(ctx, channel, cfg, g, event)
		if err != nil {
			return "", err
		}
	}
	if event.ProviderTradeNo == "" || len(event.ProviderTradeNo) > 128 || (event.ProjectID != "" && event.ProjectID != project) || (event.ChannelCode != "" && event.ChannelCode != code) {
		return "", paymentenums.Err(paymentenums.Mismatch)
	}
	err = s.store.Transaction(ctx, project, func(tx *gorm.DB) error {
		var err error
		if event.IsRefund || event.EventType == outbound.EventRefunded || event.RefundNo != "" || event.RefundID != "" {
			refundKey, err = s.applyRefundEventTx(tx, channel, event)
		} else {
			outcome, err = s.applyEventTx(ctx, tx, channel, event)
		}
		if err != nil {
			return err
		}
		log.OrderNo, log.LatencyMS = safeLogReference(event.OrderNo, 40), int(time.Since(now).Milliseconds())
		return s.store.AppendWebhookTx(tx, log)
	})
	if err != nil {
		return "", err
	}
	if refundKey != "" {
		if _, err := s.settleRefund(ctx, project, refundKey); err != nil {
			return "", err
		}
	}
	if outcome != nil {
		s.ledger.DispatchOrderPaid(ctx, outcome)
	}
	return event.AckBody, nil
}

func (s *Service) applyEventTx(ctx context.Context, tx *gorm.DB, channel model.Channel, e *outbound.WebhookEvent) (*ordercontract.PaymentSettlementResult, error) {
	row, err := s.store.ProviderTransactionTx(tx, channel.ProjectID, channel.ID, "charge", e.ProviderTradeNo, true)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, paymentenums.Err(paymentenums.Missing)
	}
	if err != nil {
		return nil, err
	}
	if (e.OrderNo != "" && row.OrderNo != e.OrderNo) || (row.ProviderRequestID != "" && e.ProviderRequestID != row.ProviderRequestID) || !strings.EqualFold(e.Currency, row.Currency) || e.AmountMinor <= 0 || e.AmountMinor != row.AmountMinor {
		return nil, paymentenums.Err(paymentenums.Mismatch)
	}
	e.OrderNo = row.OrderNo
	if row.Status == "succeeded" {
		return nil, nil
	}
	var result *ordercontract.PaymentSettlementResult
	switch e.EventType {
	case outbound.EventPaid:
		fee, err := feeAmount(row.AmountMinor, row.FeeRateBPS, row.FeeFixedCents)
		if err != nil {
			return nil, err
		}
		result, err = s.ledger.ApplyPaymentTx(ctx, tx, &ordercontract.PaymentSettlement{ProjectID: row.ProjectID, OrderID: row.OrderID, OrderNo: row.OrderNo, ChannelCode: channel.Code, ChannelTitle: channel.Title, ProviderTradeNo: e.ProviderTradeNo, Currency: row.Currency, AmountMinor: row.AmountMinor, FeeAmountMinor: fee, PaidAt: e.PaidAt})
		if err != nil {
			return nil, err
		}
		row.Status = "succeeded"
		if e.ProviderRequestID != "" && row.ProviderRequestID == "" {
			row.ProviderRequestID = e.ProviderRequestID
		}
		if result.NeedsManualReview || result.AlreadySettled && result.TransactionID != e.ProviderTradeNo {
			row.ErrorCode = "manual_review"
		}
		now := e.PaidAt
		if now.IsZero() {
			now = time.Now()
		}
		row.PaidAt = &now
	case outbound.EventFailed:
		row.Status = "failed"
	case outbound.EventCancelled:
		row.Status = "cancelled"
	case outbound.EventPending:
		return nil, nil
	default:
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	row.UpdateTime = time.Now()
	return result, s.store.UpdateTransactionTx(tx, &row)
}

func (s *Service) captureApproved(ctx context.Context, channel model.Channel, cfg outbound.ChannelRuntimeConfig, g outbound.Gateway, e *outbound.WebhookEvent) (*outbound.WebhookEvent, error) {
	capture, ok := g.(outbound.CaptureGateway)
	if !ok || e.ProviderTradeNo == "" {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	var row model.Transaction
	err := s.store.Transaction(ctx, channel.ProjectID, func(tx *gorm.DB) error {
		var err error
		row, err = s.store.ProviderTransactionTx(tx, channel.ProjectID, channel.ID, "charge", e.ProviderTradeNo, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	if row.OrderNo != e.OrderNo || !strings.EqualFold(row.Currency, e.Currency) || row.AmountMinor != e.AmountMinor {
		return nil, paymentenums.Err(paymentenums.Mismatch)
	}
	if row.Status == "succeeded" {
		e.EventType = outbound.EventPending
		e.ProviderRequestID = row.ProviderRequestID
		return e, nil
	}
	event, err := capture.Capture(ctx, cfg, row.ProviderTradeNo, row.ID)
	if err != nil || event == nil {
		return nil, paymentenums.Err(paymentenums.Unavailable)
	}
	return event, nil
}

func safeLogReference(raw string, maxLength int) string {
	if len(raw) > maxLength || strings.ContainsFunc(raw, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == ':')
	}) {
		return ""
	}
	return raw
}
func safeEventSummary(event *outbound.WebhookEvent) []byte {
	raw, _ := json.Marshal(map[string]any{"event_type": safeLogReference(event.EventType, 24), "currency": safeLogReference(event.Currency, 3), "amount_minor": event.AmountMinor})
	return raw
}

func gatewayInitiateLog(row model.Transaction, started time.Time, status int, errorCode string) *model.WebhookLog {
	return &model.WebhookLog{
		ID: uuid.NewString(), ProjectID: row.ProjectID, ChannelID: &row.ChannelID, Driver: row.Driver,
		Direction: "outbound_api", OrderNo: row.OrderNo, ProviderTradeNo: safeLogReference(row.ProviderTradeNo, 128),
		HTTPStatus: status, HeadersJSON: map[string]string{}, ErrorMessage: errorCode,
		LatencyMS: int(time.Since(started).Milliseconds()), CreateTime: started,
	}
}

func (s *Service) logGatewayInitiateFailure(ctx context.Context, row model.Transaction, started time.Time, failure error, errorCode string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	status, _ := facing.StatusOf(failure)
	err := s.store.Transaction(ctx, row.ProjectID, func(tx *gorm.DB) error {
		cur, err := s.store.TransactionTx(tx, row.ProjectID, row.IdempotencyKey, true)
		if err != nil {
			return err
		}
		if cur.Status == "pending" && cur.ActionType == "" && cur.ChannelID == row.ChannelID {
			// 网关已调用后超时、动作异常或金额冲突都不能证明上游未建单。
			if errorCode == "runtime_config_error" || errorCode == "invalid_url" {
				cur.Status = "failed"
			}
			cur.ErrorCode = errorCode
			cur.UpdateTime = time.Now()
			if err := s.store.UpdateTransactionTx(tx, &cur); err != nil {
				return err
			}
		}
		return s.store.AppendWebhookTx(tx, gatewayInitiateLog(row, started, status, errorCode))
	})
	if err != nil {
		return errors.Join(failure, err)
	}
	return failure
}
