package orderservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/rls"
)

// PaymentOrderAtSite 只确认订单来源，不向收银台返回买家信息。没有来源站点的订单不可在访客端支付。
func (s *Service) PaymentOrderAtSite(ctx context.Context, projectID, siteID string, orderID uint64) (bool, error) {
	head, err := s.orders.GetByID(ctx, orderID, projectID)
	if err != nil {
		return false, err
	}
	return siteID != "" && head != nil && head.SourceSiteID != nil && *head.SourceSiteID == siteID, nil
}

// 订单支付：支付落账、支付回调结果应用与支付后事件派发。
func (s *Service) PayOrder(ctx context.Context, req *orderdto.PayOrderReq) (res *orderdto.PayOrderResp, err error) {
	if req == nil || req.OrderID == 0 || giftMethod(req.PaymentMethod) {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID, err := s.locateOrderProject(ctx, req.OrderID)
	if err != nil {
		return nil, err
	}
	res = &orderdto.PayOrderResp{}
	var event *orderdto.OrderPaidEvent
	err = s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		return s.payOrderTx(ctx, tx, projectID, req, res, &event, nil)
	})
	if err != nil {
		return nil, err
	}
	if event != nil {
		s.dispatchEvent(ctx, webhookcontract.EventOrderPaid, event)
	}
	if res != nil && !res.AlreadyPaid {
		s.notifyOrderStatusMail(ctx, projectID, req.OrderID, ordermodel.OrderStatusPaid)
	}
	return res, nil
}

func (s *Service) payOrderTx(ctx context.Context, tx *gorm.DB, projectID string, req *orderdto.PayOrderReq, res *orderdto.PayOrderResp, paidEvent **orderdto.OrderPaidEvent, settlement *ordercontract.PaymentSettlement) error {
	method, title, txnID, remark := strings.TrimSpace(req.PaymentMethod), strings.TrimSpace(req.PaymentMethodTitle), strings.TrimSpace(req.TransactionID), strings.TrimSpace(req.Remark)
	if method == "" {
		return orderenums.Err(orderenums.ErrPaymentMethodRequired)
	}
	now := time.Now()
	if settlement != nil && !settlement.PaidAt.IsZero() {
		now = settlement.PaidAt
	}
	if err := rls.ScopeTx(tx, projectID); err != nil {
		return err
	}
	e, lerr := s.orders.LockByIDTx(ctx, tx, projectID, req.OrderID)
	if lerr != nil {
		return lerr
	}
	if e == nil {
		return orderenums.Err(orderenums.ErrOrderNotFound)
	}

	if giftMethod(e.PaymentMethod) && e.PaymentMethod != method {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	if settlement != nil && (e.OrderNo != settlement.OrderNo || !strings.EqualFold(e.Currency, settlement.Currency) || e.Total != settlement.AmountMinor) {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}

	switch e.Status {
	case ordermodel.OrderStatusPaid, ordermodel.OrderStatusReadyToShip,
		ordermodel.OrderStatusPartialShipped, ordermodel.OrderStatusReshipping,
		ordermodel.OrderStatusShipped, ordermodel.OrderStatusCompleted:
		res.ID, res.OrderNo, res.Status = e.ID, e.OrderNo, e.Status
		res.TransactionID = e.TransactionID
		res.AlreadyPaid = true
		return nil
	case ordermodel.OrderStatusCancelled, ordermodel.OrderStatusRefunded, ordermodel.OrderStatusFailed:
		// 终态订单收到成功回调：不回滚 webhook（否则网关无限重试），记录待人工核对。
		remark := defaultString(remark, "支付成功但订单已终态，待人工核对")
		if txnID != "" {
			remark += "（流水号 " + txnID + "）"
		}
		if cerr := s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID:      e.ID,
			FromStatus:   e.Status,
			ToStatus:     e.Status,
			OperatorType: defaultString(req.OperatorType, ordermodel.OperatorTypeSystem),
			OperatorID:   req.OperatorID,
			OperatorName: strings.TrimSpace(req.OperatorName),
			Remark:       remark,
			CreateTime:   now,
		}); cerr != nil {
			return cerr
		}
		res.ID, res.OrderNo, res.Status = e.ID, e.OrderNo, e.Status
		res.TransactionID = txnID
		res.NeedsManualReview = true
		return nil
	}
	if !canTransition(e.Status, ordermodel.OrderStatusPaid) {
		return orderenums.Err(transitionError(e.Status, ordermodel.OrderStatusPaid))
	}

	fields := map[string]any{
		"status":         ordermodel.OrderStatusPaid,
		"paid_at":        now,
		"update_time":    now,
		"payment_method": method,
	}

	if title != "" {
		fields["payment_method_title"] = title
	}
	if txnID != "" {
		fields["transaction_id"] = txnID
	}
	if uerr := s.orders.PatchTx(ctx, tx, e.ProjectID, e.ID, fields); uerr != nil {
		return uerr
	}
	if cerr := s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
		OrderID:      e.ID,
		FromStatus:   e.Status,
		ToStatus:     ordermodel.OrderStatusPaid,
		OperatorType: defaultString(req.OperatorType, ordermodel.OperatorTypeSystem),
		OperatorID:   req.OperatorID,
		OperatorName: strings.TrimSpace(req.OperatorName),
		Remark:       defaultString(remark, "支付成功"),
		CreateTime:   now,
	}); cerr != nil {
		return cerr
	}
	if settlement != nil && settlement.FeeAmountMinor > 0 {
		rate := s.orderBaseRate(e)
		fxRate, _ := rate.Float64()
		if err := s.orders.InsertFeeTx(ctx, tx, &ordermodel.FeeEntity{
			ID: uuid.NewString(), ProjectID: e.ProjectID, OrderID: e.ID, Kind: "payment_fee",
			Currency: e.Currency, Amount: settlement.FeeAmountMinor, FXRate: &fxRate, FXRateID: e.FXRateID,
			BaseAmount: convertCents(settlement.FeeAmountMinor, rate), CreateTime: now,
		}); err != nil {
			return err
		}
	}
	res.ID, res.OrderNo, res.Status = e.ID, e.OrderNo, ordermodel.OrderStatusPaid
	res.TransactionID = txnID
	*paidEvent = &orderdto.OrderPaidEvent{
		OrderID:       e.ID,
		OrderNo:       e.OrderNo,
		Status:        ordermodel.OrderStatusPaid,
		Currency:      e.Currency,
		Total:         e.Total,
		Subtotal:      e.Subtotal,
		DiscountTotal: e.DiscountTotal,
		ShippingTotal: e.ShippingTotal,
		TaxTotal:      e.TaxTotal,
		PaymentMethod: method,
		TransactionID: txnID,
		PaidAt:        now,
	}
	return s.syncBenefitFactTx(ctx, tx, e)
}

// ApplyPaymentTx 复用订单状态机，在支付事务中核对金额并落账。
func (s *Service) ApplyPaymentTx(ctx context.Context, tx *gorm.DB, in *ordercontract.PaymentSettlement) (*ordercontract.PaymentSettlementResult, error) {
	if in == nil || giftMethod(in.ChannelCode) || in.OrderID == 0 || in.AmountMinor <= 0 || in.FeeAmountMinor < 0 || in.ProviderTradeNo == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := &orderdto.PayOrderReq{OrderID: in.OrderID, PaymentMethod: in.ChannelCode, PaymentMethodTitle: in.ChannelTitle, TransactionID: in.ProviderTradeNo}
	var event *orderdto.OrderPaidEvent
	var res orderdto.PayOrderResp
	if err := s.payOrderTx(ctx, tx, in.ProjectID, req, &res, &event, in); err != nil {
		return nil, err
	}
	out := &ordercontract.PaymentSettlementResult{ProjectID: in.ProjectID, OrderID: res.ID, OrderNo: res.OrderNo, Status: res.Status, TransactionID: res.TransactionID, AlreadySettled: res.AlreadyPaid, NeedsManualReview: res.NeedsManualReview}
	if event != nil {
		out.Currency, out.Total, out.Subtotal, out.DiscountTotal, out.ShippingTotal, out.TaxTotal, out.PaymentMethod, out.PaidAt = event.Currency, event.Total, event.Subtotal, event.DiscountTotal, event.ShippingTotal, event.TaxTotal, event.PaymentMethod, event.PaidAt
	}
	return out, nil
}

// DispatchOrderPaid 仅在首次落账提交成功后发布订单事件与付款通知邮件。
func (s *Service) DispatchOrderPaid(ctx context.Context, res *ordercontract.PaymentSettlementResult) {
	if res == nil || res.AlreadySettled || res.NeedsManualReview {
		return
	}
	s.dispatchEvent(ctx, webhookcontract.EventOrderPaid, &orderdto.OrderPaidEvent{OrderID: res.OrderID, OrderNo: res.OrderNo, Status: res.Status, Currency: res.Currency, Total: res.Total, Subtotal: res.Subtotal, DiscountTotal: res.DiscountTotal, ShippingTotal: res.ShippingTotal, TaxTotal: res.TaxTotal, PaymentMethod: res.PaymentMethod, TransactionID: res.TransactionID, PaidAt: res.PaidAt})
	s.notifyOrderStatusMail(ctx, res.ProjectID, res.OrderID, ordermodel.OrderStatusPaid)
}

var allowedTransitions = map[string]map[string]bool{
	ordermodel.OrderStatusPending: {
		ordermodel.OrderStatusPaid:      true,
		ordermodel.OrderStatusCancelled: true,
	},
	ordermodel.OrderStatusPaid: {
		ordermodel.OrderStatusShipped:   true,
		ordermodel.OrderStatusCancelled: true,
		ordermodel.OrderStatusRefunded:  true,
	},
	ordermodel.OrderStatusReadyToShip: {
		ordermodel.OrderStatusPartialShipped: true,
		ordermodel.OrderStatusShipped:        true,
		ordermodel.OrderStatusCancelled:      true,
		ordermodel.OrderStatusRefunded:       true,
	},
	ordermodel.OrderStatusPartialShipped: {
		ordermodel.OrderStatusShipped:  true,
		ordermodel.OrderStatusRefunded: true,
	},
	ordermodel.OrderStatusReshipping: {
		ordermodel.OrderStatusShipped:  true,
		ordermodel.OrderStatusRefunded: true,
	},
	ordermodel.OrderStatusShipped: {
		ordermodel.OrderStatusRefunded: true,
	},
	ordermodel.OrderStatusCompleted: {
		ordermodel.OrderStatusRefunded: true,
	},
	ordermodel.OrderStatusCancelled: {},
	ordermodel.OrderStatusRefunded:  {},
	ordermodel.OrderStatusFailed:    {},
}
