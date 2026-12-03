package orderservice

import (
	"context"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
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

// computeOrderProfit 按冻结输入算利润（全部主币种分）：
// profit = (收入含客户运费 − 退款) − 净出库成本 − 实际运费 − 手续费及其他费。
// 收入按订单冻结汇率折算主币种；成本 = Σ各包(单价 × 实发数) − 良品回库原成本。
func (s *Service) computeOrderProfit(ctx context.Context, projectID string, e *ordermodel.OrderEntity,
	req *orderdto.FinishOrderReq) (profit, costTotal, shipCost, feeTotal, refundTotal int64) {
	rate := s.orderBaseRate(e)
	costTotal = s.netOutboundCostTx(ctx, projectID, e)
	refundTotal = s.orderRefundTotal(ctx, projectID, e.ID)
	feeTotal = s.orderFeeTotal(ctx, projectID, e.ID)
	shipCost = s.shipCostTotalTx(ctx, projectID, e)
	// 收入与退款都用订单原币、按冻结汇率折算主币种（缺汇率时订单币即主币，比率 1）。
	profit = convertCents(e.Total+e.CustomerShippingFee-refundTotal, rate) - costTotal - shipCost - feeTotal
	refundTotal = convertCents(refundTotal, rate)
	return
}

// orderBaseRate 订单币 → 主币冻结汇率；同币或未冻结时返回 1。
func (s *Service) orderBaseRate(e *ordermodel.OrderEntity) *big.Rat {
	if e == nil {
		return big.NewRat(1, 1)
	}
	if r, ok := new(big.Rat).SetString(strings.TrimSpace(derefString(e.FXRate))); ok && r.Sign() > 0 {
		return r
	}
	return big.NewRat(1, 1)
}

// netOutboundCostTx 净出库成本 = Σ各包实发成本 − 良品回库原成本（报废成本留本单）。
// 各包成本按出库单快照：Σ(单位成本 × 实发数量)；遍历本单全部分包出库单。
func (s *Service) netOutboundCostTx(ctx context.Context, projectID string, e *ordermodel.OrderEntity) int64 {
	if s.outbound == nil {
		return 0
	}
	plans, perr := s.orders.ListPackagePlans(ctx, projectID, e.ID)
	if perr != nil {
		return 0
	}
	var shipped float64
	for _, p := range plans {
		facts, err := s.outbound.OutboundFactsBySourceRef(ctx, projectID, p.OutboundSourceRef)
		if err != nil || facts == nil {
			continue
		}
		for sku, cost := range facts.UnitCostBySKU {
			shipped += cost * float64(facts.ShippedQtyBySKU[sku])
		}
	}
	// 良品回库按退货入库单原成本扣减（报废不回库、成本留在原订单）。
	facts, rerr := s.outbound.ReturnInboundFactsBySourceRef(ctx, projectID, returnInboundSourceRef(e))
	if rerr == nil && facts != nil {
		shipped -= facts.RestockedCost
	}
	if shipped < 0 {
		shipped = 0
	}
	return int64(math.Round(shipped * 100))
}

// shipCostTotalTx 实际运费合计（主币种快照）：Σ各包出库单 shipping_base_cost。
func (s *Service) shipCostTotalTx(ctx context.Context, projectID string, e *ordermodel.OrderEntity) int64 {
	if s.outbound == nil {
		return 0
	}
	plans, perr := s.orders.ListPackagePlans(ctx, projectID, e.ID)
	if perr != nil {
		return 0
	}
	var total float64
	for _, p := range plans {
		facts, err := s.outbound.OutboundFactsBySourceRef(ctx, projectID, p.OutboundSourceRef)
		if err != nil || facts == nil || facts.ShippingBaseCost == nil {
			continue
		}
		total += *facts.ShippingBaseCost
	}
	return int64(math.Round(total * 100))
}

// returnInboundSourceRef 退货入库单的引用号（订单维度）。
func returnInboundSourceRef(e *ordermodel.OrderEntity) string {
	return e.OrderNo + "/R"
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
		amount := int64(req.Amount * 100)
		return s.orders.InsertPostAdjustmentTx(ctx, tx, &ordermodel.PostAdjustmentEntity{
			ID: uuid.NewString(), ProjectID: pid, OrderID: e.ID, Kind: strings.TrimSpace(req.Kind),
			Currency: orFallback(req.Currency, e.Currency),
			Amount: amount, BaseAmount: convertCents(amount, s.orderBaseRate(e)),
			Reason: req.Reason, VoucherAttachments: attachmentJSON(req.AttachmentIDs),
			AdjustDay: day, OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName,
			CreateTime: now,
		})
	})
}

// RecomputeFrozenProfit 更正订单金额/运费后（同事务）按本单冻结输入重算利润。
// 由更正框架 AfterCorrect 回调；不改出库单与库存流水，只重算派生字段。
func (s *Service) RecomputeFrozenProfit(ctx context.Context, tx *gorm.DB, projectID, docID string) error {
	orderID, ok := parseUint64(docID)
	if !ok || orderID == 0 {
		return nil
	}
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	return s.recomputeFrozenProfitTx(ctx, tx, pid, orderID)
}

// recomputeFrozenProfitTx 在给定时钟内重算（事务由调用方持有）。
func (s *Service) recomputeFrozenProfitTx(ctx context.Context, tx *gorm.DB, pid string, orderID uint64) error {
	e, lerr := s.orders.LockByIDTx(ctx, tx, pid, orderID)
	if lerr != nil || e == nil {
		return orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if e.FrozenAt == nil {
		return nil
	}
	profit, costTotal, shipCost, feeTotal, refundTotal := s.computeOrderProfitTx(ctx, tx, pid, e)
	return s.orders.UpdateFieldsTx(ctx, tx, pid, e.ID, map[string]any{
		"profit_amount": profit, "cost_total": costTotal, "ship_cost_total": shipCost,
		"fee_total": feeTotal, "refund_total": refundTotal, "profit_is_estimated": false,
		"update_time": time.Now(),
	})
}

// AfterCorrect 订单服务实现更正框架的派生字段重算（同一事务内）。
func (s *Service) AfterCorrect(ctx context.Context, tx gorm.DB, req *correctioncontract.CorrectReq) error {
	if req == nil || req.DocType != "order" {
		return nil
	}
	orderID, ok := parseUint64(req.DocID)
	if !ok || orderID == 0 {
		return nil
	}
	pid, err := s.settingsProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.recomputeFrozenProfitTx(ctx, &tx, pid, orderID)
}

// computeOrderProfitTx 事务内的利润核算（更正重算用；与完结同口径）。
func (s *Service) computeOrderProfitTx(ctx context.Context, tx *gorm.DB, projectID string,
	e *ordermodel.OrderEntity) (profit, costTotal, shipCost, feeTotal, refundTotal int64) {
	rate := s.orderBaseRate(e)
	costTotal = s.netOutboundCostTx(ctx, projectID, e)
	refundTotal = s.orderRefundTotal(ctx, projectID, e.ID)
	feeTotal = s.orderFeeTotal(ctx, projectID, e.ID)
	shipCost = s.shipCostTotalTx(ctx, projectID, e)
	profit = convertCents(e.Total+e.CustomerShippingFee-refundTotal, rate) - costTotal - shipCost - feeTotal
	refundTotal = convertCents(refundTotal, rate)
	return
}

// parseUint64 解析十进制无符号整数。
func parseUint64(raw string) (uint64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	var v uint64
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, false
		}
		v = v*10 + uint64(r-'0')
	}
	return v, true
}

// ordercontractCostEstimator 由库存 orderstock 适配器实现（按预占行取主币种成本）。
type ordercontractCostEstimator interface {
	EstimateCost(ctx context.Context, ref inventorycontract.Ref, lines []inventorycontract.SKULine) (map[string]float64, error)
}
