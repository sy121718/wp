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
	json "go_wp/pkg/jsonx"
)

const (
	afterReturnRefund = "return_refund"
	afterRefundOnly   = "refund_only"
	afterExchange     = "exchange"
	afterReship       = "reship"
	afterGift         = "gift"
	afterPreComplete  = "pre_complete"
	afterPostComplete = "post_complete"
)

// CreateAftersale 由客服建单并在同一事务中创建仓库单据或记账。
func (s *Service) CreateAftersale(ctx context.Context, req *orderdto.AftersaleCreateForm) (uint64, error) {
	if err := validateAftersale(req); err != nil {
		return 0, err
	}
	var id uint64
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		order, err := s.orders.LockByIDTx(ctx, tx, req.ProjectID, req.OrderID)
		if err != nil {
			return err
		}
		if order == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		id, err = s.createAftersaleTx(ctx, tx, order, req)
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func validateAftersale(req *orderdto.AftersaleCreateForm) error {
	if req == nil || req.ProjectID == "" || req.OrderID == 0 || strings.TrimSpace(req.Reason) == "" || len(req.AttachmentIDs) == 0 || req.RefundAmount < 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	valid := false
	switch req.ServiceType {
	case afterReturnRefund, afterRefundOnly:
		valid = req.RefundAmount > 0
	case afterExchange:
		valid = true
	case afterReship, afterGift:
		valid = req.RefundAmount == 0
	}
	if !valid || (req.AdjustDay != "" && !validAdjustmentDay(req.AdjustDay)) {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	return nil
}

func validAdjustmentDay(day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return err == nil
}

func (s *Service) createAftersaleTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, req *orderdto.AftersaleCreateForm) (uint64, error) {
	stage := afterPreComplete
	if order.FrozenAt != nil && order.Status == ordermodel.OrderStatusCompleted {
		stage = afterPostComplete
	} else if order.FrozenAt != nil || !aftersaleOrderEligible(order.Status) {
		return 0, orderenums.Err(orderenums.ErrStatusTransition)
	}
	maxRefund := order.Total
	if delta := order.CustomerShippingFee - order.ShippingTotal; delta > 0 {
		maxRefund += delta
	}
	alreadyRefunded, rerr := s.orders.SumOrderCommittedRefundTx(ctx, tx, order.ProjectID, order.ID)
	if rerr != nil {
		return 0, rerr
	}
	if req.RefundAmount > 0 && alreadyRefunded+req.RefundAmount > maxRefund {
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	vouchers, err := json.Marshal(req.AttachmentIDs)
	if err != nil {
		return 0, err
	}
	rt := &ordermodel.ReturnEntity{
		ProjectID: order.ProjectID, OrderID: order.ID, OrderNo: order.OrderNo,
		ReturnNo: "AS" + strings.ReplaceAll(uuid.NewString(), "-", ""), Status: ordermodel.ReturnStatusApproved,
		Reason: strings.TrimSpace(req.Reason), ServiceType: req.ServiceType, OrderStage: stage,
		RefundAmount: req.RefundAmount, CustomerName: order.CustomerName, CustomerEmail: order.CustomerEmail, UserID: order.UserID,
		VoucherAttachments: vouchers, ReviewerID: req.OperatorID, ReviewerName: req.OperatorName,
		CreateTime: now, UpdateTime: now,
	}
	if stage == afterPostComplete {
		rt.AdjustDay = req.AdjustDay
	}
	if req.ServiceType == afterRefundOnly {
		rt.Status, rt.RefundedAt = ordermodel.ReturnStatusCompleted, &now
		if rt.PostAdjustmentID, err = s.recordAftersaleRefundTx(ctx, tx, order, rt, now); err != nil {
			return 0, err
		}
	} else {
		if err := s.createAftersaleWarehouseTx(ctx, tx, order, rt, req); err != nil {
			return 0, err
		}
	}
	if err := s.returns.CreateTx(ctx, tx, rt); err != nil {
		return 0, err
	}
	if req.ServiceType == afterReturnRefund || req.ServiceType == afterExchange {
		if err := s.createAftersaleReturnItemsTx(ctx, tx, order, rt, req); err != nil {
			return 0, err
		}
	}
	return rt.ID, nil
}

func aftersaleOrderEligible(status string) bool {
	switch status {
	case ordermodel.OrderStatusPaid, ordermodel.OrderStatusReadyToShip, ordermodel.OrderStatusPartialShipped, ordermodel.OrderStatusShipped, ordermodel.OrderStatusReshipping:
		return true
	}
	return false
}

func (s *Service) createAftersaleWarehouseTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity, req *orderdto.AftersaleCreateForm) error {
	if s.inventory == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	items, err := s.items.ListByOrderIDTx(ctx, tx, order.ID)
	if err != nil {
		return err
	}
	if req.ServiceType == afterReturnRefund || req.ServiceType == afterExchange {
		lines, err := s.aftersaleInboundLinesTx(ctx, tx, order, items, req)
		if err != nil {
			return err
		}
		rt.ReturnInboundRef = "RET-" + rt.ReturnNo
		if _, err := s.inventory.CreateReturnInboundTx(ctx, tx, &inventorycontract.ReturnInboundDraft{
			ProjectID: order.ProjectID, SourceRef: rt.ReturnInboundRef, Remark: rt.Reason,
			OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName, Lines: lines,
		}); err != nil {
			return err
		}
	}
	if req.ServiceType == afterReturnRefund {
		return nil
	}
	lines, err := aftersaleOutboundLines(items, req.ReshipItemIDs, req.ReshipQuantities)
	if err != nil {
		return err
	}
	rt.ReshipItems, err = json.Marshal(lines)
	if err != nil {
		return err
	}
	rt.OutboundSourceRef = "AS-" + rt.ReturnNo
	_, err = s.inventory.CreateOutboundTx(ctx, tx, &inventorycontract.OutboundDraft{
		ProjectID: order.ProjectID, SourceRef: rt.OutboundSourceRef, Remark: rt.Reason,
		ReceiverName: order.ShipName, ReceiverPhone: order.ShipPhone, ReceiverCountry: order.ShipCountry,
		ReceiverProvince: order.ShipProvince, ReceiverCity: order.ShipCity, ReceiverDistrict: order.ShipDistrict,
		ReceiverAddress: order.ShipAddress, ReceiverZip: order.ShipZip, Currency: order.Currency,
		OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName, Lines: lines,
	})
	return err
}

func aftersaleOutboundLines(items []*ordermodel.OrderItemEntity, ids []uint64, qty []int) ([]inventorycontract.OutboundLine, error) {
	if len(ids) == 0 || len(ids) != len(qty) {
		return nil, orderenums.Err(orderenums.ErrReturnItemsRequired)
	}
	byID := make(map[uint64]*ordermodel.OrderItemEntity, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	var lines []inventorycontract.OutboundLine
	for i, id := range ids {
		if qty[i] == 0 {
			continue
		}
		item := byID[id]
		if item == nil || qty[i] < 0 || qty[i] > item.Quantity {
			return nil, orderenums.Err(orderenums.ErrReturnQuantityInvalid)
		}
		delete(byID, id)
		lines = append(lines, skuLinesToOutbound(item, qty[i])...)
	}
	if len(lines) == 0 {
		return nil, orderenums.Err(orderenums.ErrReturnItemsRequired)
	}
	return lines, nil
}

func (s *Service) aftersaleInboundLinesTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, items []*ordermodel.OrderItemEntity, req *orderdto.AftersaleCreateForm) ([]inventorycontract.ReturnInboundLine, error) {
	left, err := s.returnableByItemTx(ctx, tx, order.ProjectID, order.ID, items)
	if err != nil {
		return nil, err
	}
	if len(req.ReturnItemIDs) != len(req.ReturnQuantities) {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	for i, id := range req.ReturnItemIDs {
		if req.ReturnQuantities[i] > left[id] {
			return nil, orderenums.Err(orderenums.ErrReturnQuantityExceeded)
		}
	}
	lines, err := aftersaleOutboundLines(items, req.ReturnItemIDs, req.ReturnQuantities)
	if err != nil {
		return nil, err
	}
	costs, err := s.originalShippedCostsTx(ctx, tx, order)
	if err != nil {
		return nil, err
	}
	out := make([]inventorycontract.ReturnInboundLine, 0, len(lines))
	for _, line := range lines {
		key := strings.ToUpper(strings.TrimSpace(line.SKUCode))
		cost, found := costs[key]
		if !found {
			return nil, orderenums.Err(orderenums.ErrReturnOrderNotReturnable)
		}
		out = append(out, inventorycontract.ReturnInboundLine{SKUCode: line.SKUCode, Quantity: line.Quantity, UnitCostSnapshot: &cost})
	}
	return out, nil
}

func (s *Service) originalShippedCostsTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity) (map[string]float64, error) {
	plans, err := s.orders.ListPackagePlansTx(ctx, tx, order.ProjectID, order.ID)
	if err != nil {
		return nil, err
	}
	refs := make([]string, 0, len(plans))
	for _, plan := range plans {
		if plan.OutboundSourceRef != "" {
			refs = append(refs, plan.OutboundSourceRef)
		}
	}
	factsByRef, err := s.inventory.OutboundFactsByRefsTx(ctx, tx, order.ProjectID, refs)
	if err != nil {
		return nil, err
	}
	qty := make(map[string]int)
	costs := make(map[string]float64)
	for _, plan := range plans {
		facts := factsByRef[plan.OutboundSourceRef]
		if facts == nil {
			continue
		}
		for sku, n := range facts.ShippedQtyBySKU {
			qty[sku] += n
			costs[sku] += facts.UnitCostBySKU[sku] * float64(n)
		}
	}
	for sku, n := range qty {
		if n > 0 {
			costs[sku] /= float64(n)
		}
	}
	return costs, nil
}

func (s *Service) createAftersaleReturnItemsTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity, req *orderdto.AftersaleCreateForm) error {
	items, err := s.items.ListByOrderIDTx(ctx, tx, order.ID)
	if err != nil {
		return err
	}
	quantities := make(map[uint64]int, len(req.ReturnItemIDs))
	for i, id := range req.ReturnItemIDs {
		quantities[id] = req.ReturnQuantities[i]
	}
	var rows []*ordermodel.ReturnItemEntity
	for _, item := range items {
		if qty := quantities[item.ID]; qty > 0 {
			rows = append(rows, &ordermodel.ReturnItemEntity{
				ReturnID: rt.ID, OrderItemID: item.ID, ProductID: item.ProductID, VariantID: item.VariantID,
				ProductName: item.ProductName, VariantLabel: item.VariantLabel, SKU: item.SKU,
				Quantity: qty, UnitPrice: item.UnitPrice, CreateTime: rt.CreateTime,
			})
		}
	}
	return s.returns.CreateItemsTx(ctx, tx, rows)
}

func (s *Service) recordAftersaleRefundTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity, now time.Time) (*string, error) {
	if rt.RefundAmount == 0 {
		return nil, nil
	}
	base := convertCents(rt.RefundAmount, s.orderBaseRate(order))
	if rt.OrderStage == afterPostComplete {
		return s.recordAftersaleAdjustmentTx(ctx, tx, rt, "refund", order.Currency, rt.RefundAmount, base, now)
	}
	return nil, s.orders.InsertFeeTx(ctx, tx, &ordermodel.FeeEntity{
		ID: uuid.NewString(), ProjectID: order.ProjectID, OrderID: order.ID, Kind: "refund",
		Currency: order.Currency, Amount: rt.RefundAmount, BaseAmount: base, Reason: rt.Reason,
		OperatorID: operatorIDText(rt.ReviewerID), OperatorName: rt.ReviewerName, CreateTime: now,
	})
}

func (s *Service) recordAftersaleAdjustmentTx(ctx context.Context, tx *gorm.DB, rt *ordermodel.ReturnEntity, kind, currency string, amount, base int64, now time.Time) (*string, error) {
	if rt.AdjustDay == "" {
		rt.AdjustDay = now.Format(time.DateOnly)
	}
	id := uuid.NewString()
	err := s.orders.InsertPostAdjustmentTx(ctx, tx, &ordermodel.PostAdjustmentEntity{
		ID: id, ProjectID: rt.ProjectID, OrderID: rt.OrderID, Kind: kind, Currency: currency,
		Amount: amount, BaseAmount: base, Reason: rt.Reason, VoucherAttachments: rt.VoucherAttachments,
		AdjustDay: rt.AdjustDay, OperatorID: operatorIDText(rt.ReviewerID), OperatorName: rt.ReviewerName, CreateTime: now,
	})
	return &id, err
}
