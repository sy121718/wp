package paymentservice

import (
	"context"
	"errors"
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
	if in == nil {
		return nil, nil
	}
	res, err := s.Refund(ctx, &paymentdto.RefundReq{
		ProjectID:   in.ProjectID,
		OrderID:     in.OrderID,
		OrderNo:     in.OrderNo,
		RefundNo:    in.RefundNo,
		Currency:    in.Currency,
		Reason:      in.Reason,
		AmountMinor: in.AmountMinor,
	})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	return &ordercontract.RefundResult{Status: res.Status, ProviderRefundNo: res.ProviderRefundNo}, nil
}

// Refund 为同一售后操作保留退款额度，并在数据库事务外调用网关。
func (s *Service) Refund(ctx context.Context, in *paymentdto.RefundReq) (*paymentdto.RefundResp, error) {
	if in == nil || in.ProjectID == "" || in.OrderID == 0 || in.OrderNo == "" || in.RefundNo == "" || len(in.RefundNo) > 100 || in.AmountMinor <= 0 {
		return nil, paymentenums.Err(paymentenums.Invalid)
	}
	var charge, row model.Transaction
	var channel model.Channel
	var gateway outbound.Gateway
	var inserted bool
	err := s.store.Transaction(ctx, in.ProjectID, func(tx *gorm.DB) error {
		var err error
		charge, err = s.store.TransactionTx(tx, in.ProjectID, chargeKey(in.OrderNo), true)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return paymentenums.Err(paymentenums.Missing)
		}
		if err != nil {
			return err
		}
		if charge.Status != "succeeded" || charge.OrderID != in.OrderID || !strings.EqualFold(charge.Currency, in.Currency) || charge.ProviderTradeNo == "" {
			return paymentenums.Err(paymentenums.Conflict)
		}
		key := "refund:" + in.RefundNo
		row, err = s.store.TransactionTx(tx, in.ProjectID, key, false)
		if err == nil {
			if row.OrderID != in.OrderID || row.AmountMinor != in.AmountMinor || row.Currency != charge.Currency {
				return paymentenums.Err(paymentenums.Conflict)
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		channel, err = s.store.ChannelTx(tx, charge.ProjectID, charge.ChannelCode, false)
		if err != nil {
			return err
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
		row = model.Transaction{ID: uuid.NewString(), ProjectID: charge.ProjectID, OrderID: charge.OrderID, OrderNo: charge.OrderNo, ChannelID: charge.ChannelID, ChannelCode: charge.ChannelCode, Driver: charge.Driver, Kind: "refund", Status: "pending", Currency: charge.Currency, AmountMinor: in.AmountMinor, IdempotencyKey: key, ActionPayload: map[string]any{}, CreateTime: now, UpdateTime: now}
		inserted, err = s.store.InsertTransactionTx(tx, &row)
		if err == nil && !inserted {
			return paymentenums.Err(paymentenums.Conflict)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if !inserted {
		return &paymentdto.RefundResp{Status: row.Status, ProviderRefundNo: row.ProviderTradeNo}, nil
	}
	cfg, err := s.runtime(channel)
	if err != nil {
		// 解密通道配置失败且尚未发往上游网关时，立即释放预占退款额度，避免同 RefundNo 永久卡死在 pending。
		failCtx, cancelFail := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		_ = s.store.Transaction(failCtx, in.ProjectID, func(tx *gorm.DB) error {
			row.Status, row.ErrorCode, row.UpdateTime = "failed", "runtime_config_error", time.Now()
			return s.store.UpdateTransactionTx(tx, &row)
		})
		cancelFail()
		return nil, err
	}
	result, err := gateway.Refund(ctx, cfg, &outbound.RefundReq{RefundReq: *in, ProviderTradeNo: charge.ProviderTradeNo, ProviderRequestID: charge.ProviderRequestID})
	if err != nil || result == nil || result.Status == "succeeded" && result.ProviderRefundNo == "" {
		return &paymentdto.RefundResp{Status: "pending"}, nil
	}
	switch result.Status {
	case "pending", "succeeded", "failed":
	default:
		return &paymentdto.RefundResp{Status: "pending"}, nil
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.store.Transaction(finish, in.ProjectID, func(tx *gorm.DB) error {
		current, err := s.store.TransactionTx(tx, in.ProjectID, row.IdempotencyKey, true)
		if err != nil {
			return err
		}
		if current.Status == "succeeded" {
			result = &paymentdto.RefundResp{Status: current.Status, ProviderRefundNo: current.ProviderTradeNo}
			return nil
		}
		current.Status, current.ProviderTradeNo, current.UpdateTime = result.Status, result.ProviderRefundNo, time.Now()
		return s.store.UpdateTransactionTx(tx, &current)
	}); err != nil {
		return nil, err
	}
	return result, nil
}
