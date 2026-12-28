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
	"strings"
)

// checkRefundLimitTx 在订单锁内检查原币额度。已受理的退货已占用额度，复核时增量为零。
func (s *Service) checkRefundLimitTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, additional int64) error {
	limit := order.Total
	if delta := order.CustomerShippingFee - order.ShippingTotal; delta > 0 && !giftMethod(order.PaymentMethod) {
		limit += delta
	}
	committed, err := s.orders.SumOrderCommittedRefundTx(ctx, tx, order.ProjectID, order.ID)
	if err != nil {
		return err
	}
	if additional < 0 || committed < 0 || committed > limit || additional > limit-committed {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	return nil
}

func (s *Service) requestOriginalRefund(ctx context.Context, project string, rt *ordermodel.ReturnEntity, req *orderdto.RefundOrderReq) error {
	row, err := s.orders.GetByID(ctx, req.OrderID, project)
	if err != nil {
		return err
	}
	if row == nil {
		return orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if row.FrozenAt != nil {
		return orderenums.Err(orderenums.ErrOrderFrozen)
	}
	if row.Status == ordermodel.OrderStatusRefunded {
		if rt != nil {
			return orderenums.Err(orderenums.ErrReturnNotReceivable)
		}
		return nil
	}
	if giftMethod(row.PaymentMethod) {
		return s.originalGiftRefund(ctx, project, rt, req)
	}
	if s.refunds == nil {
		return orderenums.Err(orderenums.ErrOriginalRefundFailed)
	}
	in := &ordercontract.RefundRequest{ProjectID: project, OrderID: row.ID, OrderNo: row.OrderNo, Currency: row.Currency, AmountMinor: row.Total, RefundNo: "order-" + row.OrderNo, Reason: req.Reason, OperatorID: req.OperatorID, OperatorName: req.OperatorName, OperatorType: req.OperatorType}
	if rt != nil {
		in.ReturnID, in.RefundNo, in.AmountMinor = rt.ID, "return-"+rt.ReturnNo, rt.RefundAmount
	}
	result, err := s.refunds.RefundOrder(ctx, in)
	if err != nil {
		return err
	}
	if result != nil && result.Status == "failed" {
		return orderenums.Err(orderenums.ErrOriginalRefundFailed)
	}
	if result == nil || result.Status != "succeeded" || result.ProviderRefundNo == "" {
		return orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	return nil
}

// ReserveRefundTx 与支付流水同事务登记。锁序为支付流水、订单、退货单。
func (s *Service) ReserveRefundTx(ctx context.Context, tx *gorm.DB, in *ordercontract.RefundRequest) error {
	row, err := s.orders.LockByIDTx(ctx, tx, in.ProjectID, in.OrderID)
	if err != nil {
		return err
	}
	if row == nil {
		return orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if row.FrozenAt != nil {
		return orderenums.Err(orderenums.ErrOrderFrozen)
	}
	if row.OriginalRefundRef != "" {
		return orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	if row.OrderNo != in.OrderNo || !strings.EqualFold(row.Currency, in.Currency) || !canTransition(row.Status, ordermodel.OrderStatusRefunded) || in.AmountMinor <= 0 || in.AmountMinor > row.Total {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	additional := in.AmountMinor
	if in.ReturnID != 0 {
		rt, err := s.returns.LockByIDTx(ctx, tx, in.ProjectID, in.ReturnID)
		if err != nil {
			return err
		}
		if rt == nil || rt.OrderID != row.ID || "return-"+rt.ReturnNo != in.RefundNo || rt.RefundAmount != in.AmountMinor || rt.Status != ordermodel.ReturnStatusReceived || rt.ServiceType != afterReturnRefund {
			return orderenums.Err(orderenums.ErrReturnNotReceivable)
		}
		additional = 0
	} else if in.RefundNo != "order-"+row.OrderNo || in.AmountMinor != row.Total {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if err := s.checkRefundLimitTx(ctx, tx, row, additional); err != nil {
		return err
	}
	return s.orders.PatchTx(ctx, tx, in.ProjectID, row.ID, map[string]any{"original_refund_ref": in.RefundNo})
}

// ApplyRefundTx 只接收支付侧已确认的终态。成功与失败都要匹配原预占。
func (s *Service) ApplyRefundTx(ctx context.Context, tx *gorm.DB, in *ordercontract.RefundRequest, result *ordercontract.RefundResult) (bool, error) {
	row, err := s.orders.LockByIDTx(ctx, tx, in.ProjectID, in.OrderID)
	if err != nil {
		return false, err
	}
	if row == nil || row.OrderNo != in.OrderNo || !strings.EqualFold(row.Currency, in.Currency) || in.RefundNo == "" || row.OriginalRefundRef != in.RefundNo {
		return false, orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	if result.Status == "failed" {
		return false, s.orders.PatchTx(ctx, tx, in.ProjectID, row.ID, map[string]any{"original_refund_ref": ""})
	}
	if row.FrozenAt != nil || result.Status != "succeeded" || result.ProviderRefundNo == "" {
		return false, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if in.ReturnID == 0 {
		if in.RefundNo != "order-"+row.OrderNo || row.Total != in.AmountMinor {
			return false, orderenums.Err(orderenums.ErrInvalidParam)
		}
		return true, s.refundOrderTx(ctx, tx, in.ProjectID, &orderdto.RefundOrderReq{OrderID: row.ID, Original: true, Reason: in.Reason, TransactionID: result.ProviderRefundNo, OperatorType: in.OperatorType, OperatorID: in.OperatorID, OperatorName: in.OperatorName}, true)
	}
	rt, err := s.returns.LockByIDTx(ctx, tx, in.ProjectID, in.ReturnID)
	if err != nil {
		return false, err
	}
	if rt == nil || rt.OrderID != row.ID || "return-"+rt.ReturnNo != in.RefundNo || rt.RefundAmount != in.AmountMinor || rt.Status != ordermodel.ReturnStatusReceived {
		return false, orderenums.Err(orderenums.ErrReturnNotReceivable)
	}
	if rt.ReturnInboundRef != "" {
		return false, s.confirmAftersaleRefundTx(ctx, tx, row, rt, result.ProviderRefundNo, in.OperatorID, in.OperatorName)
	}
	return s.completeReturnTx(ctx, tx, row, rt, &orderdto.ReturnReceiveReq{Original: true, ReturnID: rt.ID, TransactionID: result.ProviderRefundNo, Remark: in.Reason, OperatorType: in.OperatorType, OperatorID: in.OperatorID, OperatorName: in.OperatorName})
}

func (s *Service) DispatchOrderRefunded(ctx context.Context, projectID string, orderID uint64) {
	s.notifyOrderStatusMail(ctx, projectID, orderID, ordermodel.OrderStatusRefunded)
}

func (s *Service) recordRefundFeeTx(ctx context.Context, tx *gorm.DB, row *ordermodel.OrderEntity, amount int64, reason string, operatorID uint64, operatorName string, at time.Time) error {
	rate := s.orderBaseRate(row)
	fxRate, _ := rate.Float64()
	id := uuid.NewString()
	if err := s.recordTaxRefundTx(ctx, tx, row, amount, id, reason, at); err != nil {
		return err
	}
	if err := s.orders.InsertFeeTx(ctx, tx, &ordermodel.FeeEntity{
		ID: id, ProjectID: row.ProjectID, OrderID: row.ID, Kind: "refund", Currency: row.Currency,
		Amount: amount, BaseAmount: convertCents(amount, rate), FXRate: &fxRate, FXRateID: row.FXRateID, Reason: reason,
		OperatorID: operatorIDText(operatorID), OperatorName: operatorName, CreateTime: at,
	}); err != nil {
		return err
	}
	return s.syncBenefitFactTx(ctx, tx, row)
}
