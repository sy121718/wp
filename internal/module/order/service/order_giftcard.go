package orderservice

import (
	"context"
	"gorm.io/gorm"
	"strings"

	giftcardcontract "go_wp/internal/module/giftcard/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/rls"
)

func giftMethod(method string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(method)), giftcardcontract.MethodPrefix)
}
func cardSettlement(e *ordermodel.OrderEntity, user uint64, refunded int64) giftcardcontract.Settlement {
	return giftcardcontract.Settlement{
		ProjectID: e.ProjectID, SiteID: ptrString(e.SourceSiteID), CardID: strings.TrimPrefix(e.PaymentMethod, giftcardcontract.MethodPrefix),
		UserID: user, OrderID: e.ID, OrderNo: e.OrderNo, Currency: e.Currency, Total: e.Total, Refunded: refunded,
	}
}
func (s *Service) chargeGiftCardTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity, user uint64, event **orderdto.OrderPaidEvent) error {
	if e.UserID == nil || *e.UserID != user || e.Total <= 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	transactionID, name, err := s.giftCards.ChargeTx(ctx, tx, cardSettlement(e, user, 0))
	if err != nil {
		return err
	}
	req := &orderdto.PayOrderReq{OrderID: e.ID, PaymentMethod: e.PaymentMethod, PaymentMethodTitle: name, TransactionID: transactionID, OperatorType: ordermodel.OperatorTypeCustomer, OperatorID: user}
	var paid orderdto.PayOrderResp
	if err := s.payOrderTx(ctx, tx, e.ProjectID, req, &paid, event, nil); err != nil {
		return err
	}
	if paid.AlreadyPaid || paid.NeedsManualReview || *event == nil {
		return orderenums.Err(orderenums.ErrStatusTransition)
	}
	e.Status, e.PaidAt, e.PaymentMethodTitle, e.TransactionID = paid.Status, &(*event).PaidAt, name, transactionID
	return nil
}

// 已经部分退回的订单取消或整单退款时，只冲正尚未退回的部分，待处理售后仍占用额度。
func (s *Service) remainingGiftRefundTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity) (int64, error) {
	applied, err := s.orders.SumAppliedBenefitRefundTx(ctx, tx, e.ProjectID, e.ID)
	if err != nil {
		return 0, err
	}
	amount := e.Total - applied
	return amount, s.checkRefundLimitTx(ctx, tx, e, amount)
}

// 原卡退款与订单、售后和资金分录同事务完成，不向外部支付网关发送请求。
func (s *Service) originalGiftRefund(ctx context.Context, project string, rt *ordermodel.ReturnEntity, req *orderdto.RefundOrderReq) error {
	full := false
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, project); err != nil {
			return err
		}
		order, err := s.orders.LockByIDTx(ctx, tx, project, req.OrderID)
		if err != nil {
			return err
		}
		if order == nil || !giftMethod(order.PaymentMethod) || order.OriginalRefundRef != "" {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		if rt == nil {
			if order.Status == ordermodel.OrderStatusRefunded {
				return nil
			}
			full = true
			return s.refundOrderTx(ctx, tx, project, req, true)
		}
		row, err := s.returns.LockByIDTx(ctx, tx, project, rt.ID)
		if err != nil {
			return err
		}
		if row == nil || row.OrderID != order.ID || row.Status != ordermodel.ReturnStatusReceived {
			return orderenums.Err(orderenums.ErrReturnNotReceivable)
		}
		if row.ReturnInboundRef != "" {
			return s.confirmAftersaleRefundTx(ctx, tx, order, row, "", req.OperatorID, req.OperatorName)
		}
		full, err = s.completeReturnTx(ctx, tx, order, row, &orderdto.ReturnReceiveReq{ReturnID: row.ID, Remark: req.Reason, OperatorType: req.OperatorType, OperatorID: req.OperatorID, OperatorName: req.OperatorName})
		return err
	})
	if err == nil && full {
		s.notifyLifecycleAfterCommit(ctx, project, req.OrderID, ordermodel.OrderStatusRefunded)
	}
	return err
}
