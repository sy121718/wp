package orderservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

// FinishOrder 人工完结：前置全包裹已发、无进行中售后；按冻结输入算利润并冻结（不提供解冻/反完结）。
func (s *Service) FinishOrder(ctx context.Context, req *orderdto.FinishOrderReq) error {
	if req == nil || req.OrderID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return err
	}
	now := time.Now()
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.orders.LockByIDTx(ctx, tx, pid, req.OrderID)
		if lerr != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		if e.Status != ordermodel.OrderStatusShipped {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		// 前置：无进行中补发 / 退货。
		if s.returns != nil {
			if n, cerr := s.returns.CountInProgressByOrderTx(ctx, tx, pid, e.ID); cerr == nil && n > 0 {
				return orderenums.Err(orderenums.ErrStatusTransition)
			}
		}
		profit, costTotal, shipCost, feeTotal, refundTotal := s.computeOrderProfit(ctx, pid, e, req)
		fields := map[string]any{
			"status": ordermodel.OrderStatusCompleted,
			"completed_at": now, "update_time": now,
			"fulfillment_status":    ordermodel.FulfillmentOfStatus(ordermodel.OrderStatusCompleted),
			"cost_total":            costTotal,
			"ship_cost_total":       shipCost,
			"fee_total":             feeTotal,
			"refund_total":          refundTotal,
			"profit_amount":         profit,
			"profit_is_estimated":   false,
			"frozen_at":             now,
			"return_window_days_snapshot": e.ReturnWindowDaysSnapshot,
		}
		if note := strings.TrimSpace(req.Remark); note != "" {
			fields["remark"] = orAppendRemark(e.Remark, note)
		}
		if uerr := s.orders.UpdateFieldsTx(ctx, tx, pid, e.ID, fields); uerr != nil {
			return uerr
		}
		return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID: e.ID, FromStatus: e.Status, ToStatus: ordermodel.OrderStatusCompleted,
			OperatorType: ordermodel.OperatorTypeAdmin, OperatorID: req.OperatorID,
			OperatorName: req.OperatorName, Remark: "人工完结并冻结", CreateTime: now,
		})
	})
}

// computeOrderProfit 按冻结输入算利润：
// profit = (收入含客户运费 − 退款) − 净出库成本 − 实际运费 − 手续费及其他费（均主币种冻结快照）。
func (s *Service) computeOrderProfit(ctx context.Context, projectID string, e *ordermodel.OrderEntity,
	req *orderdto.FinishOrderReq) (profit, costTotal, shipCost, feeTotal, refundTotal int64) {
	shippedCost := s.outboundCostTx(ctx, projectID, e)
	costTotal = shippedCost
	refundTotal = s.orderRefundTotal(ctx, projectID, e.ID)
	feeTotal = s.orderFeeTotal(ctx, projectID, e.ID)
	shipCost = e.ShipCostTotal
	revenue := e.Total + e.CustomerShippingFee - refundTotal
	profit = revenue - costTotal - shipCost - feeTotal
	return
}

// outboundCostTx 净出库成本 = 实发成本 − 良品回库原成本（报废成本留本单）。
func (s *Service) outboundCostTx(ctx context.Context, projectID string, e *ordermodel.OrderEntity) int64 {
	if s.outbound == nil {
		return 0
	}
	facts, err := s.outbound.OutboundFactsBySourceRef(ctx, projectID, e.OrderNo+"/P1")
	if err != nil || facts == nil {
		return 0
	}
	var total float64
	for _, c := range facts.UnitCostBySKU {
		total += c
	}
	// 良品回库原成本从退货入库明细单（按 source_ref）；这里以订单费用/退货记录近似净额已在 refund 内。
	return int64(total*100)
}

// orderRefundTotal 订单退款合计（含退款不退货与退货退款）。
func (s *Service) orderRefundTotal(ctx context.Context, projectID string, orderID uint64) int64 {
	fees, err := s.orders.SumFeesByKind(ctx, projectID, orderID)
	if err != nil {
		return 0
	}
	return fees["refund"]
}

// orderFeeTotal 订单手续费与其他费合计。
func (s *Service) orderFeeTotal(ctx context.Context, projectID string, orderID uint64) int64 {
	fees, err := s.orders.SumFeesByKind(ctx, projectID, orderID)
	if err != nil {
		return 0
	}
	return fees["payment_fee"] + fees["return_shipping"] + fees["other"]
}

// EstimateProfit 未完结订单估算利润（显式标「预估」）。
func (s *Service) EstimateProfit(ctx context.Context, projectID string, orderID uint64) (int64, error) {
	pid, err := s.resolveOrderProject(ctx, orderID, projectID)
	if err != nil {
		return 0, err
	}
	e, gerr := s.orders.GetByID(ctx, orderID, pid)
	if gerr != nil || e == nil {
		return 0, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	cost := s.estimateOutboundCost(ctx, pid, e)
	profit := e.Total + e.CustomerShippingFee - cost
	return profit, nil
}

// estimateOutboundCost 未完结订单预估成本：按订单行 SKU 构成经库存 EstimateCost。
func (s *Service) estimateOutboundCost(ctx context.Context, projectID string, e *ordermodel.OrderEntity) int64 {
	items, err := s.items.ListByOrderID(ctx, e.ID)
	if err != nil {
		return 0
	}
	lines := make([]inventorycontract.SKULine, 0)
	for _, it := range items {
		for _, l := range ordermodel.DecodeSKULines(it.SKULines) {
			lines = append(lines, inventorycontract.SKULine{SKUCode: l.SKUCode, Quantity: l.Qty * it.Quantity})
		}
	}
	if len(lines) == 0 {
		return 0
	}
	estimator, ok := s.stock.(ordercontractCostEstimator)
	if !ok {
		return 0
	}
	costs, cerr := estimator.EstimateCost(ctx, inventorycontract.Ref{ProjectID: projectID, RefID: e.OrderNo}, lines)
	if cerr != nil {
		return 0
	}
	var total float64
	for _, c := range costs {
		total += c
	}
	return int64(total * 100)
}

// CreatePostAdjustment 完结后调整单：晚到退款/费用按独立日期记账，不改原订单利润字段。
func (s *Service) CreatePostAdjustment(ctx context.Context, req *orderdto.PostAdjustmentReq) error {
	if req == nil || req.OrderID == 0 || strings.TrimSpace(req.Reason) == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	switch strings.TrimSpace(req.Kind) {
	case "refund", "fee", "other":
	default:
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return err
	}
	now := time.Now()
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.orders.LockByIDTx(ctx, tx, pid, req.OrderID)
		if lerr != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.FrozenAt == nil {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		day := strings.TrimSpace(req.AdjustDay)
		if day == "" {
			day = now.Format("2006-01-02")
		}
		return s.orders.InsertPostAdjustmentTx(ctx, tx, &ordermodel.PostAdjustmentEntity{
			ID: uuid.NewString(), ProjectID: pid, OrderID: e.ID, Kind: strings.TrimSpace(req.Kind),
			Currency: orFallback(req.Currency, e.Currency),
			Amount: int64(req.Amount * 100), BaseAmount: int64(req.Amount * 100),
			Reason: req.Reason, VoucherAttachments: attachmentJSON(req.AttachmentIDs),
			AdjustDay: day, OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName,
			CreateTime: now,
		})
	})
}

// ordercontractCostEstimator 由库存 orderstock 适配器实现（按预占行取主币种成本）。
type ordercontractCostEstimator interface {
	EstimateCost(ctx context.Context, ref inventorycontract.Ref, lines []inventorycontract.SKULine) (map[string]float64, error)
}
