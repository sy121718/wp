package orderservice

import (
	"context"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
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
	if terr := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.orders.LockByIDTx(ctx, tx, pid, req.OrderID)
		if lerr != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		if e.OriginalRefundRef != "" {
			return orderenums.Err(orderenums.ErrOriginalRefundPending)
		}
		if e.Status != ordermodel.OrderStatusShipped {
			return orderenums.Err(orderenums.ErrFinishUnshipped)
		}
		activeReturns, err := s.returns.CountByOrderAndStatusesTx(ctx, tx, pid, e.ID, activeReturnStatuses)
		if err != nil {
			return err
		}
		if activeReturns > 0 {
			return orderenums.Err(orderenums.ErrFinishAftersale)
		}
		operatorType, logRemark, err := s.finishOperatorTx(ctx, tx, e, req.AutoFinishAt)
		if err != nil {
			return err
		}
		return s.freezeOrderTx(ctx, tx, e, req, operatorType, logRemark, now)
	}); terr != nil {
		return terr
	}
	s.notifyOrderStatusMail(ctx, pid, req.OrderID, ordermodel.OrderStatusCompleted)
	return nil
}

func (s *Service) freezeOrderTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity,
	req *orderdto.FinishOrderReq, operatorType, logRemark string, now time.Time) error {
	pid := e.ProjectID
	costTotal, shipCost, err := s.orderFulfilmentCostTx(ctx, tx, e)
	if err != nil {
		return err
	}
	fees, err := s.orders.SumFeesByKindTx(ctx, tx, pid, e.ID)
	if err != nil {
		return err
	}
	refundTotal := fees["refund"]
	feeTotal := fees["payment_fee"] + fees["return_shipping"] + fees["other"]
	profit := orderBaseRevenue(e, s.orderBaseRate(e)) - refundTotal - costTotal - shipCost - feeTotal
	returnWindow := e.ReturnWindowDaysSnapshot
	if returnWindow == 0 {
		if st, serr := s.GetOrderSettings(ctx, pid); serr == nil && st != nil && st.ReturnWindowDays > 0 {
			returnWindow = st.ReturnWindowDays
		}
	}
	fields := map[string]any{
		"status":       ordermodel.OrderStatusCompleted,
		"completed_at": now, "update_time": now,
		"cost_total":                  costTotal,
		"ship_cost_total":             shipCost,
		"fee_total":                   feeTotal,
		"refund_total":                refundTotal,
		"profit_amount":               profit,
		"profit_is_estimated":         false,
		"frozen_at":                   now,
		"return_window_days_snapshot": returnWindow,
	}
	if note := strings.TrimSpace(req.Remark); note != "" {
		fields["remark"] = orAppendRemark(e.Remark, note)
	}
	if uerr := s.orders.PatchTx(ctx, tx, pid, e.ID, fields); uerr != nil {
		return uerr
	}
	return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
		OrderID: e.ID, FromStatus: e.Status, ToStatus: ordermodel.OrderStatusCompleted,
		OperatorType: operatorType, OperatorID: req.OperatorID,
		OperatorName: req.OperatorName, Remark: logRemark, CreateTime: now,
	})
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

// orderFulfilmentCostTx 按已冻结仓库单据汇总净出库成本与实际运费，任一已关联单据缺快照均中止结算。
func (s *Service) orderFulfilmentCostTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity) (cost, shipping int64, err error) {
	plans, err := s.orders.ListPackagePlansTx(ctx, tx, order.ProjectID, order.ID)
	if err != nil {
		return 0, 0, err
	}
	if len(plans) > 0 {
		complete, err := s.allItemsAllocatedTx(ctx, tx, order)
		if err != nil {
			return 0, 0, err
		}
		if !complete {
			return 0, 0, orderenums.Err(orderenums.ErrFinishUnshipped)
		}
	}
	refs := make([]string, 0, len(plans))
	for _, plan := range plans {
		if plan.Status == "cancelled" {
			continue
		}
		if plan.Status != "packed" || s.inventory == nil {
			return 0, 0, orderenums.Err(orderenums.ErrFinishUnshipped)
		}
		refs = append(refs, plan.OutboundSourceRef)
	}
	factsByRef, err := s.inventory.OutboundFactsByRefsTx(ctx, tx, order.ProjectID, refs)
	if err != nil {
		return 0, 0, err
	}
	for _, plan := range plans {
		if plan.Status == "cancelled" {
			continue
		}
		facts := factsByRef[plan.OutboundSourceRef]
		if facts == nil {
			return 0, 0, orderenums.Err(orderenums.ErrFinishUnshipped)
		}
		c, f := shipmentCostCents(facts)
		cost, shipping = cost+c, shipping+f
	}
	if s.inventory == nil {
		return cost, shipping, nil
	}
	rows, err := s.returns.ListByOrderStageTx(ctx, tx, order.ProjectID, order.ID, afterPreComplete, ordermodel.ReturnStatusCompleted)
	if err != nil {
		return 0, 0, err
	}
	allCompleted, err := s.returns.ListCompletedByOrderTx(ctx, tx, order.ProjectID, order.ID)
	if err != nil {
		return 0, 0, err
	}
	outboundRefs := make([]string, 0, len(rows))
	inboundRefs := make([]string, 0, len(rows)+len(allCompleted)+1)
	seenRefs := make(map[string]bool, len(rows)+len(allCompleted)+1)
	addInbound := func(ref string) {
		if ref != "" && !seenRefs[ref] {
			seenRefs[ref] = true
			inboundRefs = append(inboundRefs, ref)
		}
	}
	for _, row := range rows {
		if row.OutboundSourceRef != "" {
			outboundRefs = append(outboundRefs, row.OutboundSourceRef)
		}
		addInbound(row.ReturnInboundRef)
	}
	extraInboundRefs := make([]string, 0, len(allCompleted))
	for _, row := range allCompleted {
		if row.ReturnInboundRef != "" {
			continue
		}
		ref := visitorReturnInboundSourceRef(order.OrderNo, row.ReturnNo)
		if !seenRefs[ref] {
			extraInboundRefs = append(extraInboundRefs, ref)
			addInbound(ref)
		}
	}
	// 兼容历史单笔访客退货沿用的旧引用号（orderNo + "/R"）。
	legacyRef := returnInboundSourceRef(order)
	addInbound(legacyRef)

	outByRef, err := s.inventory.OutboundFactsByRefsTx(ctx, tx, order.ProjectID, outboundRefs)
	if err != nil {
		return 0, 0, err
	}
	inByRef, err := s.inventory.ReturnInboundFactsByRefsTx(ctx, tx, order.ProjectID, inboundRefs)
	if err != nil {
		return 0, 0, err
	}
	for _, row := range rows {
		var in *inventorycontract.ReturnInboundFacts
		var out *inventorycontract.OutboundOrderFacts
		if row.ReturnInboundRef != "" {
			in = inByRef[row.ReturnInboundRef]
		}
		if row.OutboundSourceRef != "" {
			out = outByRef[row.OutboundSourceRef]
		}
		if (row.ReturnInboundRef != "" && in == nil) || (row.OutboundSourceRef != "" && out == nil) {
			return 0, 0, orderenums.Err(orderenums.ErrStatusTransition)
		}
		c, f := shipmentCostCents(out)
		cost, shipping = cost+c, shipping+f
		if in != nil {
			restocked, ok := money.YuanFloatToCentsChecked(in.RestockedCost)
			if !ok {
				return 0, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			cost -= restocked
		}
	}
	for _, ref := range extraInboundRefs {
		if in := inByRef[ref]; in != nil {
			restocked, ok := money.YuanFloatToCentsChecked(in.RestockedCost)
			if !ok {
				return 0, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			cost -= restocked
		}
	}
	if legacy := inByRef[legacyRef]; legacy != nil {
		restocked, ok := money.YuanFloatToCentsChecked(legacy.RestockedCost)
		if !ok {
			return 0, 0, orderenums.Err(orderenums.ErrInvalidParam)
		}
		cost -= restocked
	}
	return cost, shipping, nil
}

// returnInboundSourceRef 是历史单笔访客退货沿用的旧引用号。
func returnInboundSourceRef(e *ordermodel.OrderEntity) string { return e.OrderNo + "/R" }

// visitorReturnInboundSourceRef 为每张访客退货单分配唯一入库引用号，避免多次部分退货互相覆盖。
func visitorReturnInboundSourceRef(orderNo, returnNo string) string {
	return orderNo + "/R/" + returnNo
}

// EstimateProfit 未完结订单估算利润（显式标「预估」）：
// 与完结结算同口径，按主币种分扣减预估出库成本与已记账的退款、运费、费用。
func (s *Service) EstimateProfit(ctx context.Context, projectID string, orderID uint64) (int64, error) {
	pid, err := s.resolveOrderProject(ctx, orderID, projectID)
	if err != nil {
		return 0, err
	}
	e, gerr := s.orders.GetByID(ctx, orderID, pid)
	if gerr != nil || e == nil {
		return 0, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	items, ierr := s.items.ListByOrderID(ctx, e.ID)
	if ierr != nil {
		return 0, ierr
	}
	return s.estimateProfitOf(ctx, e, items)
}

func (s *Service) estimateProfitOf(ctx context.Context, e *ordermodel.OrderEntity, items []*ordermodel.OrderItemEntity) (int64, error) {
	cost, err := s.estimateOutboundCostFromItems(ctx, e.ProjectID, e.OrderNo, items)
	if err != nil {
		return 0, err
	}
	var fees map[string]int64
	if ferr := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		var terr error
		fees, terr = s.orders.SumFeesByKindTx(ctx, tx, e.ProjectID, e.ID)
		return terr
	}); ferr != nil {
		return 0, ferr
	}
	refundTotal := fees["refund"]
	feeTotal := fees["payment_fee"] + fees["return_shipping"] + fees["other"]
	if refundTotal == 0 && e.RefundTotal != 0 {
		refundTotal = e.RefundTotal
	}
	if feeTotal == 0 && e.FeeTotal != 0 {
		feeTotal = e.FeeTotal
	}
	return orderBaseRevenue(e, s.orderBaseRate(e)) - refundTotal - cost - e.ShipCostTotal - feeTotal, nil
}

// estimateOutboundCostFromItems 未完结订单预估成本：按订单行 SKU 构成经库存 EstimateCost 取加权单位成本后乘数量。
func (s *Service) estimateOutboundCostFromItems(ctx context.Context, projectID, orderNo string, items []*ordermodel.OrderItemEntity) (int64, error) {
	lines := make([]inventorycontract.SKULine, 0)
	for _, it := range items {
		for _, l := range ordermodel.DecodeSKULines(it.SKULines) {
			lines = append(lines, inventorycontract.SKULine{SKUCode: l.SKUCode, Quantity: l.Qty * it.Quantity})
		}
	}
	if len(lines) == 0 || s.inventory == nil {
		return 0, nil
	}
	unitCosts, cerr := s.inventory.EstimateCost(ctx, inventorycontract.Ref{ProjectID: projectID, RefID: orderNo}, lines)
	if cerr != nil {
		return 0, cerr
	}
	var total float64
	for _, l := range lines {
		key := strings.ToUpper(strings.TrimSpace(l.SKUCode))
		if unit, ok := unitCosts[key]; ok {
			total += unit * float64(l.Quantity)
		} else if unit, ok := unitCosts[l.SKUCode]; ok {
			total += unit * float64(l.Quantity)
		}
	}
	cents, ok := money.YuanFloatToCentsChecked(total)
	if !ok {
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return cents, nil
}

// CreatePostAdjustment 完结后调整单：晚到退款/费用按独立日期记账，不改原订单利润字段。
func (s *Service) CreatePostAdjustment(ctx context.Context, req *orderdto.PostAdjustmentReq) error {
	if req == nil || req.OrderID == 0 || strings.TrimSpace(req.Reason) == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	kind := strings.TrimSpace(req.Kind)
	switch kind {
	case "refund", "fee", "other":
	default:
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	amount, ok := money.YuanFloatToCentsChecked(req.Amount)
	if !ok || amount <= 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	day := strings.TrimSpace(req.AdjustDay)
	if day != "" {
		if _, err := utils.ParseDateOnlyUTC(day); err != nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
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
		if day == "" {
			day = now.Format(time.DateOnly)
		}
		if currency := strings.TrimSpace(req.Currency); currency != "" && !strings.EqualFold(currency, e.Currency) {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		rate := s.orderBaseRate(e)
		if new(big.Rat).Mul(big.NewRat(amount, 1), rate).Cmp(big.NewRat(math.MaxInt64, 1)) > 0 {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		if kind == "refund" {
			if err := s.checkRefundLimitTx(ctx, tx, e, amount); err != nil {
				return err
			}
		}
		id := uuid.NewString()
		if err := s.orders.InsertPostAdjustmentTx(ctx, tx, &ordermodel.PostAdjustmentEntity{
			ID: id, ProjectID: pid, OrderID: e.ID, Kind: kind,
			Currency: e.Currency,
			Amount:   amount, BaseAmount: convertCents(amount, rate),
			Reason: req.Reason, VoucherAttachments: attachmentJSON(req.AttachmentIDs),
			AdjustDay: day, OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName,
			CreateTime: now,
		}); err != nil {
			return err
		}
		if kind == "refund" {
			if err := s.recordTaxRefundTx(ctx, tx, e, amount, id, "", now); err != nil {
				return err
			}
			return s.syncBenefitFactTx(ctx, tx, pid, e.ID)
		}
		return nil
	})
}

func (s *Service) RegisterOrderCorrections(svc correctioncontract.Service) {
	if svc == nil {
		return
	}
	cents := correctioncontract.Field{Cents: true}
	svc.Register(correctioncontract.DocSpec{Type: "order", WritePath: "/api/order/update", NumericID: true, Document: ordermodel.CorrectionDocument{},
		Fields: map[string]correctioncontract.Field{
			"ship_name": {MaxLength: 60}, "ship_phone": {MaxLength: 40}, "ship_province": {MaxLength: 40}, "ship_city": {MaxLength: 40}, "ship_district": {MaxLength: 40},
			"ship_address": {MaxLength: 255}, "ship_zip": {MaxLength: 20}, "remark": {MaxLength: 255},
			"customer_shipping_fee": cents, "discount_amount": cents, "base_total": cents, "fee_total": cents, "refund_total": cents,
		}, Derive: s.deriveFrozenOrderTx,
	})
}

// deriveFrozenOrderTx 保留支付原币 total，按同一冻结汇率换算折扣前后差额，不重写收付款和库存。
func (s *Service) deriveFrozenOrderTx(ctx context.Context, tx *gorm.DB, pid, id string, changes map[string]any) error {
	if changes["base_total"] == nil && changes["discount_amount"] == nil && changes["customer_shipping_fee"] == nil && changes["fee_total"] == nil && changes["refund_total"] == nil {
		return nil
	}
	orderID, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	e, err := s.orders.LockByIDTx(ctx, tx, pid, orderID)
	if err != nil {
		return err
	}
	if e == nil || e.FrozenAt == nil {
		return orderenums.Err(orderenums.ErrOrderNotFound)
	}
	rate := s.orderBaseRate(e)
	bad := orderenums.Err(orderenums.ErrInvalidParam)
	convert := func(n int64) (int64, bool) {
		value := new(big.Rat).Mul(new(big.Rat).SetInt64(n), rate)
		if value.Cmp(new(big.Rat).SetInt64(math.MaxInt64)) > 0 {
			return 0, false
		}
		return convertCents(n, rate), true
	}
	if v, ok := changes["base_total"].(int64); ok {
		if v == 0 && e.Total > 0 {
			return bad
		}
		e.BaseTotal = v
	}
	if v, ok := changes["discount_amount"].(int64); ok && v != e.DiscountAmount {
		if _, explicit := changes["base_total"]; explicit || v > e.Subtotal || e.DiscountAmount > e.Subtotal || e.ShippingTotal < 0 || e.Subtotal > math.MaxInt64-e.ShippingTotal {
			return bad
		}
		oldBase, ok := convert(e.Subtotal - e.DiscountAmount + e.ShippingTotal)
		if !ok {
			return bad
		}
		newBase, ok := convert(e.Subtotal - v + e.ShippingTotal)
		if !ok {
			return bad
		}
		if e.BaseTotal == 0 && e.Total != 0 && e.DiscountAmount != e.Subtotal {
			e.BaseTotal = oldBase
		}
		corrected := new(big.Int).Add(big.NewInt(e.BaseTotal), big.NewInt(newBase-oldBase))
		if !corrected.IsInt64() || corrected.Sign() < 0 || (corrected.Sign() == 0 && v != e.Subtotal) {
			return bad
		}
		e.DiscountAmount, e.BaseTotal = v, corrected.Int64()
		changes["base_total"] = e.BaseTotal
	}
	if v, ok := changes["customer_shipping_fee"].(int64); ok && v != e.CustomerShippingFee {
		base, ok := convert(v)
		if !ok {
			return bad
		}
		e.CustomerShippingFee = v
		changes["base_customer_shipping_fee"] = base
	}
	if v, ok := changes["fee_total"].(int64); ok {
		e.FeeTotal = v
	}
	if v, ok := changes["refund_total"].(int64); ok {
		e.RefundTotal = v
	}
	if e.CustomerShippingFee < 0 || e.ShippingTotal < 0 {
		return bad
	}
	delta := e.CustomerShippingFee - e.ShippingTotal
	if delta > 0 {
		extra, ok := convert(delta)
		if !ok || extra > math.MaxInt64-e.BaseTotal {
			return bad
		}
	}
	revenue := orderBaseRevenue(e, rate)
	if revenue < 0 || e.RefundTotal > revenue {
		return bad
	}
	profit, err := computeOrderProfit(e, revenue)
	if err != nil {
		return err
	}
	changes["profit_amount"] = profit
	return nil
}

// computeOrderProfit 只读冻结的主币列，不用旧费用明细覆盖更正结果。
func computeOrderProfit(e *ordermodel.OrderEntity, revenue int64) (int64, error) {
	profit := big.NewInt(revenue)
	for _, amount := range []int64{e.RefundTotal, e.CostTotal, e.ShipCostTotal, e.FeeTotal} {
		profit.Sub(profit, big.NewInt(amount))
	}
	if !profit.IsInt64() {
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return profit.Int64(), nil
}

// orderBaseRevenue 取主币种实收基数：下单时 Total/BaseTotal 已含初始运费 ShippingTotal；
// 更正框架单独调整 customer_shipping_fee 时按其与 ShippingTotal 的差额重算，正常订单绝不双算运费。
func orderBaseRevenue(e *ordermodel.OrderEntity, rate *big.Rat) int64 {
	if e == nil {
		return 0
	}
	base := e.BaseTotal
	if base == 0 && e.Total != 0 && !(e.Subtotal > 0 && e.DiscountAmount == e.Subtotal && e.ShippingTotal == 0) {
		base = convertCents(e.Total, rate)
	}
	if delta := e.CustomerShippingFee - e.ShippingTotal; delta != 0 {
		base += convertCents(delta, rate)
	}
	return base
}
