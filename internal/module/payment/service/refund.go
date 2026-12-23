package paymentservice

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/enums"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
)

var _ ordercontract.RefundPort = (*Service)(nil)

// RefundOrder 实现订单域的原路退款窄端口。
func (s *Service) RefundOrder(ctx context.Context, in *ordercontract.RefundRequest) (*ordercontract.RefundResult, error) {
	if in == nil || in.ProjectID == "" || in.OrderID == 0 || in.OrderNo == "" || in.RefundNo == "" || len(in.RefundNo) > 100 || in.AmountMinor <= 0 {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	var charge, row model.Transaction
	var channel model.Channel
	var gateway outbound.Gateway
	var dispatch bool
	var cfg outbound.ChannelRuntimeConfig
	err := s.store.Transaction(ctx, in.ProjectID, func(tx *gorm.DB) error {
		var err error
		charge, err = s.store.TransactionTx(tx, in.ProjectID, chargeKey(in.OrderNo), true)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return paymentenums.Err(paymentenums.Missing)
		}
		if err != nil {
			return err
		}
		if charge.Kind != "charge" || charge.OrderNo != in.OrderNo || charge.ErrorCode == "manual_review" || charge.Status != "succeeded" || charge.OrderID != in.OrderID || !strings.EqualFold(charge.Currency, in.Currency) || charge.ProviderTradeNo == "" {
			return paymentenums.Err(paymentenums.Conflict)
		}
		key := "refund:" + in.RefundNo
		row, err = s.store.TransactionTx(tx, in.ProjectID, key, true)
		retry := err == nil
		if retry {
			if row.Kind != "refund" || row.OrderNo != charge.OrderNo || row.ChannelID != charge.ChannelID || row.Driver != charge.Driver || row.ChannelCode != charge.ChannelCode || row.OrderID != in.OrderID || row.AmountMinor != in.AmountMinor || row.Currency != charge.Currency {
				return paymentenums.Err(paymentenums.Conflict)
			}
			// 只有本地配置加载失败能证明尚未外发。网关失败、未知或已完成均只回读。
			if row.Status == "pending" && row.ProviderTradeNo != "" {
				channel, err = s.store.ChannelTx(tx, charge.ProjectID, charge.ChannelCode, false)
				return err
			}
			if row.Status != "failed" || row.ErrorCode != "runtime_config_error" || row.ProviderTradeNo != "" || row.ProviderRequestID != "" {
				return nil
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		channel, err = s.store.ChannelTx(tx, charge.ProjectID, charge.ChannelCode, false)
		if err != nil {
			return err
		}
		if channel.ID != charge.ChannelID || channel.Driver != charge.Driver {
			return paymentenums.Err(paymentenums.Conflict)
		}
		gateway = s.gateways[channel.Driver]
		if gateway == nil || !gateway.SupportsRefund() || channel.Driver == "external_app" && channel.PublicConfig["supports_refund"] != "true" {
			return paymentenums.Err(paymentenums.RefundUnsupported)
		}
		reserved, err := s.store.ReservedRefundsTx(tx, charge.ProjectID, charge.OrderID)
		if err != nil {
			return err
		}
		if reserved > charge.AmountMinor || in.AmountMinor > charge.AmountMinor-reserved {
			return paymentenums.Err(paymentenums.Conflict)
		}
		now := time.Now()
		if s.ledger == nil {
			return paymentenums.Err(paymentenums.Unavailable)
		}
		if !retry {
			row = model.Transaction{ID: uuid.NewString(), ProjectID: charge.ProjectID, OrderID: charge.OrderID, OrderNo: charge.OrderNo, ChannelID: charge.ChannelID, ChannelCode: charge.ChannelCode, Driver: charge.Driver, Kind: "refund", Status: "pending", Currency: charge.Currency, AmountMinor: in.AmountMinor, IdempotencyKey: key, CreateTime: now}
		}
		row.ActionPayload = map[string]any{"reason": in.Reason, "operator_id": strconv.FormatUint(in.OperatorID, 10), "operator_name": in.OperatorName, "operator_type": in.OperatorType, "return_id": strconv.FormatUint(in.ReturnID, 10)}
		row.ProviderRequestID = charge.ProviderRequestID
		row.Status, row.ErrorCode, row.UpdateTime = "pending", "", now
		cfg, err = s.runtime(channel)
		if err != nil {
			row.Status, row.ErrorCode, row.ProviderRequestID = "failed", "runtime_config_error", ""
			row.ActionPayload["settled"] = true
		} else {
			if err := s.ledger.ReserveRefundTx(ctx, tx, in); err != nil {
				return err
			}
			dispatch = true
		}
		if retry {
			return s.store.UpdateTransactionTx(tx, &row)
		}
		inserted, err := s.store.InsertTransactionTx(tx, &row)
		if err == nil && !inserted {
			return paymentenums.Err(paymentenums.Conflict)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if dispatch {
		request := &outbound.RefundReq{RefundID: row.ID, RefundReq: paymentdto.RefundReq{ProjectID: in.ProjectID, OrderID: in.OrderID, OrderNo: in.OrderNo, RefundNo: in.RefundNo, Currency: in.Currency, Reason: in.Reason, AmountMinor: in.AmountMinor}, ProviderTradeNo: charge.ProviderTradeNo, ProviderRequestID: charge.ProviderRequestID}
		result, rerr := gateway.Refund(ctx, cfg, request)
		if rerr == nil && result != nil {
			if err := s.saveRefundResult(ctx, row, result); err != nil {
				return nil, err
			}
		}
	} else if row.Status == "pending" && row.ProviderTradeNo != "" {
		if reader, ok := s.gateways[channel.Driver].(outbound.RefundQuerier); ok && channel.ID == row.ChannelID && channel.Driver == row.Driver {
			cfg, err := s.runtime(channel)
			if err != nil {
				return nil, err
			}
			event, err := reader.QueryRefund(ctx, cfg, row.ProviderTradeNo)
			if err == nil && event != nil {
				if event.ProviderTradeNo != row.ProviderTradeNo {
					return nil, paymentenums.Err(paymentenums.Mismatch)
				}
				if err := s.store.Transaction(ctx, row.ProjectID, func(tx *gorm.DB) error {
					_, err := s.applyRefundEventTx(tx, channel, event)
					return err
				}); err != nil {
					return nil, err
				}
			}
		}
	}
	return s.settleRefund(ctx, row.ProjectID, row.IdempotencyKey)
}

// saveRefundResult 先固化上游结果。若下一步订单事务失败，重试仅重放入账。
func (s *Service) saveRefundResult(ctx context.Context, row model.Transaction, result *paymentdto.RefundResp) error {
	if result.Status != "failed" && result.Status != "succeeded" && result.Status != "pending" || result.Status != "failed" && result.ProviderRefundNo == "" {
		return nil
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return s.store.Transaction(finish, row.ProjectID, func(tx *gorm.DB) error {
		current, err := s.store.TransactionTx(tx, row.ProjectID, row.IdempotencyKey, true)
		if err != nil {
			return err
		}
		if current.Status != "pending" {
			return nil
		}
		if current.ProviderTradeNo != "" && current.ProviderTradeNo != result.ProviderRefundNo {
			return paymentenums.Err(paymentenums.Mismatch)
		}
		current.Status, current.ProviderTradeNo, current.UpdateTime = result.Status, result.ProviderRefundNo, time.Now()
		return s.store.UpdateTransactionTx(tx, &current)
	})
}

func (s *Service) settleRefund(ctx context.Context, project, key string) (*ordercontract.RefundResult, error) {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var result ordercontract.RefundResult
	var notify bool
	var orderID uint64
	err := s.store.Transaction(finish, project, func(tx *gorm.DB) error {
		row, err := s.store.TransactionTx(tx, project, key, true)
		if err != nil {
			return err
		}
		if row.Kind != "refund" {
			return paymentenums.Err(paymentenums.Mismatch)
		}
		result.Status, result.ProviderRefundNo = row.Status, row.ProviderTradeNo
		if row.Status != "succeeded" && row.Status != "failed" || row.ActionPayload["settled"] == true {
			return nil
		}
		if s.ledger == nil {
			return paymentenums.Err(paymentenums.Unavailable)
		}
		orderID = row.OrderID
		request := ordercontract.RefundRequest{ProjectID: project, OrderID: orderID, OrderNo: row.OrderNo, RefundNo: strings.TrimPrefix(row.IdempotencyKey, "refund:"), Currency: row.Currency, AmountMinor: row.AmountMinor}
		request.OperatorName, _ = row.ActionPayload["operator_name"].(string)
		request.OperatorType, _ = row.ActionPayload["operator_type"].(string)
		request.Reason, _ = row.ActionPayload["reason"].(string)
		if id, ok := row.ActionPayload["operator_id"].(string); ok {
			request.OperatorID, err = strconv.ParseUint(id, 10, 64)
			if err != nil {
				return err
			}
		}
		if id, ok := row.ActionPayload["return_id"].(string); ok {
			request.ReturnID, err = strconv.ParseUint(id, 10, 64)
			if err != nil {
				return err
			}
		}
		notify, err = s.ledger.ApplyRefundTx(finish, tx, &request, &result)
		if err != nil {
			return err
		}
		if row.ActionPayload == nil {
			row.ActionPayload = map[string]any{}
		}
		row.ActionPayload["settled"] = true
		row.UpdateTime = time.Now()
		return s.store.UpdateTransactionTx(tx, &row)
	})
	if err != nil {
		return nil, err
	}
	if notify {
		s.ledger.DispatchOrderRefunded(finish, project, orderID)
	}
	return &result, nil
}

// applyRefundEventTx 允许签名回执早于同步响应；缺少上游号的流水只能按明确的本地退款标识绑定。
func (s *Service) applyRefundEventTx(tx *gorm.DB, channel model.Channel, e *outbound.WebhookEvent) (string, error) {
	if e.ProviderTradeNo == "" || e.ProjectID != "" && e.ProjectID != channel.ProjectID || e.ChannelCode != "" && e.ChannelCode != channel.Code {
		return "", paymentenums.Err(paymentenums.Mismatch)
	}
	var row model.Transaction
	var err error
	switch {
	case e.RefundID != "":
		if _, err := uuid.Parse(e.RefundID); err != nil {
			return "", paymentenums.Err(paymentenums.Mismatch)
		}
		row, err = s.store.TransactionByIDTx(tx, channel.ProjectID, e.RefundID, true)
	case e.RefundNo != "":
		row, err = s.store.TransactionTx(tx, channel.ProjectID, "refund:"+e.RefundNo, true)
	default:
		row, err = s.store.ProviderTransactionTx(tx, channel.ProjectID, channel.ID, "refund", e.ProviderTradeNo, true)
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", paymentenums.Err(paymentenums.Missing)
	}
	if err != nil {
		return "", err
	}
	if row.Kind != "refund" || row.ChannelID != channel.ID || row.Driver != channel.Driver || row.ChannelCode != channel.Code ||
		e.RefundNo != "" && row.IdempotencyKey != "refund:"+e.RefundNo || row.ProviderTradeNo != "" && row.ProviderTradeNo != e.ProviderTradeNo ||
		e.OrderNo != "" && row.OrderNo != e.OrderNo || e.ProviderRequestID != "" && row.ProviderRequestID != "" && row.ProviderRequestID != e.ProviderRequestID || !strings.EqualFold(row.Currency, e.Currency) || row.AmountMinor != e.AmountMinor || e.AmountMinor <= 0 {
		return "", paymentenums.Err(paymentenums.Mismatch)
	}
	e.OrderNo = row.OrderNo
	status := e.RefundResult().Status
	switch e.EventType {
	case outbound.EventRefunded, outbound.EventCancelled, outbound.EventFailed, outbound.EventPending:
	default:
		return "", paymentenums.Err(paymentenums.Invalid)
	}
	if row.Status != "pending" {
		if row.ProviderTradeNo == "" || status != "pending" && row.Status != status {
			return "", paymentenums.Err(paymentenums.Mismatch)
		}
		return row.IdempotencyKey, nil
	}
	row.Status, row.ProviderTradeNo, row.UpdateTime = status, e.ProviderTradeNo, time.Now()
	return row.IdempotencyKey, s.store.UpdateTransactionTx(tx, &row)
}
