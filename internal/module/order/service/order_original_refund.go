package orderservice

import (
	"context"
	"time"

	"github.com/google/uuid"

	"gorm.io/gorm"

	"go_wp/internal/module/order/contract"
	"go_wp/internal/module/order/dto"
	"go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/rls"
)

func (s *Service) refundThroughPayment(ctx context.Context, project string, req *orderdto.RefundOrderReq) error {
	result, err := s.requestOriginalRefund(ctx, project, req.OrderID, "", 0, req.Reason)
	if err != nil || result == nil {
		return err
	}

	settled := *req
	settled.TransactionID = result.ProviderRefundNo
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, project); err != nil {
			return err
		}
		return s.refundOrderTx(ctx, tx, project, &settled, true)
	})
}

func (s *Service) requestOriginalRefund(ctx context.Context, project string, orderID uint64, refundNo string, amount int64, reason string) (*ordercontract.RefundResult, error) {
	if s.refunds == nil {
		return nil, orderenums.Err(orderenums.ErrOriginalRefundFailed)
	}
	var row *ordermodel.OrderEntity
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, project); err != nil {
			return err
		}
		var err error
		row, err = s.orders.LockByIDTx(ctx, tx, project, orderID)
		if err != nil {
			return err
		}
		if row == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if row.Status == ordermodel.OrderStatusRefunded {
			return nil
		}
		if refundNo == "" {
			refundNo = "order-" + row.OrderNo
			amount = row.Total
		}
		if row.OriginalRefundRef != "" && row.OriginalRefundRef != refundNo {
			return orderenums.Err(orderenums.ErrOriginalRefundPending)
		}
		if !canTransition(row.Status, ordermodel.OrderStatusRefunded) || amount <= 0 || amount > row.Total {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		return s.orders.UpdateFieldsTx(ctx, tx, project, row.ID, map[string]any{"original_refund_ref": refundNo})
	})
	if err != nil || row.Status == ordermodel.OrderStatusRefunded {
		return nil, err
	}
	result, err := s.refunds.RefundOrder(ctx, &ordercontract.RefundRequest{ProjectID: project, OrderID: row.ID, OrderNo: row.OrderNo, Currency: row.Currency, AmountMinor: amount, RefundNo: refundNo, Reason: reason})
	if err != nil {
		if status, ok := facing.StatusOf(err); ok && (status == 404 || status == 422) {
			return nil, s.clearOriginalRefund(ctx, project, row.ID, refundNo, err)
		}
		return nil, orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	if result != nil && result.Status == "failed" {
		return nil, s.clearOriginalRefund(ctx, project, row.ID, refundNo, orderenums.Err(orderenums.ErrOriginalRefundFailed))
	}
	if result == nil || result.Status != "succeeded" || result.ProviderRefundNo == "" {
		return nil, orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	return result, nil
}

func (s *Service) clearOriginalRefund(ctx context.Context, project string, id uint64, ref string, result error) error {
	if err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, project); err != nil {
			return err
		}
		row, err := s.orders.LockByIDTx(ctx, tx, project, id)
		if err != nil || row == nil || row.OriginalRefundRef != ref {
			return err
		}
		return s.orders.UpdateFieldsTx(ctx, tx, project, id, map[string]any{"original_refund_ref": ""})
	}); err != nil {
		return err
	}
	return result
}

func (s *Service) recordOriginalRefundFeeTx(ctx context.Context, tx *gorm.DB, row *ordermodel.OrderEntity, amount int64, reason string, operatorID uint64, operatorName string, at time.Time) error {
	rate := s.orderBaseRate(row)
	fxRate, _ := rate.Float64()
	return s.orders.InsertFeeTx(ctx, tx, &ordermodel.FeeEntity{
		ID: uuid.NewString(), ProjectID: row.ProjectID, OrderID: row.ID, Kind: "refund", Currency: row.Currency,
		Amount: amount, BaseAmount: convertCents(amount, rate), FXRate: &fxRate, FXRateID: row.FXRateID, Reason: reason,
		OperatorID: operatorIDText(operatorID), OperatorName: operatorName, CreateTime: at,
	})
}
