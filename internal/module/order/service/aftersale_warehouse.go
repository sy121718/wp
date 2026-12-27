package orderservice

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/i18n"
	"go_wp/pkg/utils/money"
)

// AftersaleWarehouseChangedTx 把仓库冻结事实和售后状态、流水提交在同一事务。
func (s *Service) AftersaleWarehouseChangedTx(ctx context.Context, tx *gorm.DB, projectID, ref string) error {
	if !strings.HasPrefix(ref, "AS-") && !strings.HasPrefix(ref, "RET-") {
		return nil
	}
	row, err := s.returns.FindByWarehouseRefTx(ctx, tx, projectID, ref)
	if err != nil || row == nil {
		return err
	}
	order, rt, err := s.lockAftersaleTx(ctx, tx, row)
	if err != nil || rt.Status != ordermodel.ReturnStatusApproved {
		return err
	}
	return s.applyAftersaleWarehouseFactsTx(ctx, tx, order, rt, time.Now().UTC())
}

func (s *Service) lockAftersaleTx(ctx context.Context, tx *gorm.DB, row *ordermodel.ReturnEntity) (*ordermodel.OrderEntity, *ordermodel.ReturnEntity, error) {
	order, err := s.orders.LockByIDTx(ctx, tx, row.ProjectID, row.OrderID)
	if err != nil {
		return nil, nil, err
	}
	if order == nil {
		return nil, nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	rt, err := s.returns.LockByIDTx(ctx, tx, row.ProjectID, row.ID)
	if err == nil && rt == nil {
		err = orderenums.Err(orderenums.ErrReturnNotFound)
	}
	return order, rt, err
}

func (s *Service) applyAftersaleWarehouseFactsTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity, now time.Time) error {
	in, out, err := s.aftersaleWarehouseFactsTx(ctx, tx, rt)
	if err != nil {
		return err
	}
	if (rt.ReturnInboundRef != "" && in == nil) || (rt.OutboundSourceRef != "" && out == nil) {
		return nil
	}
	fields := map[string]any{"update_time": now, "status": ordermodel.ReturnStatusCompleted}
	if in != nil {
		if err := s.markAftersaleReceivedTx(ctx, tx, rt.ID); err != nil {
			return err
		}
		fields["received_at"] = now
	}
	if rt.ServiceType == afterReturnRefund {
		fields["status"] = ordermodel.ReturnStatusReceived
	} else if rt.RefundAmount > 0 {
		fields["refunded_at"] = now
	}
	if err := s.accountAftersaleWarehouseTx(ctx, tx, order, rt, in, out, fields, now); err != nil {
		return err
	}
	return s.returns.UpdateFieldsTx(ctx, tx, rt.ProjectID, rt.ID, fields)
}

func (s *Service) aftersaleWarehouseFactsTx(ctx context.Context, tx *gorm.DB, rt *ordermodel.ReturnEntity) (in *inventorycontract.ReturnInboundFacts, out *inventorycontract.OutboundOrderFacts, err error) {
	if rt.ReturnInboundRef != "" {
		in, err = s.inventory.ReturnInboundFactsTx(ctx, tx, rt.ProjectID, rt.ReturnInboundRef)
		if err != nil {
			return nil, nil, err
		}
	}
	if rt.OutboundSourceRef != "" {
		out, err = s.inventory.OutboundFactsTx(ctx, tx, rt.ProjectID, rt.OutboundSourceRef)
	}
	return in, out, err
}

func (s *Service) markAftersaleReceivedTx(ctx context.Context, tx *gorm.DB, id uint64) error {
	items, err := s.returns.ItemsByReturnIDTx(ctx, tx, id)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := s.returns.UpdateItemReceivedTx(ctx, tx, item.ID, item.Quantity, item.RefundAmount); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) accountAftersaleWarehouseTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity,
	in *inventorycontract.ReturnInboundFacts, out *inventorycontract.OutboundOrderFacts, fields map[string]any, now time.Time) error {
	if rt.OrderStage == afterPostComplete {
		outbound, shipping := shipmentCostCents(out)
		net := outbound + shipping
		if in != nil {
			restocked, ok := money.YuanFloatToCentsChecked(in.RestockedCost)
			if !ok {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			net -= restocked
		}
		// 完结后补发若填写了 >0 补发单价，按主币种冲减本次售后净成本（不改冻结原单头）。
		if rt.ServiceType == afterReship {
			if addedRev := reshipSnapshotRevenue(rt.ReshipItems); addedRev > 0 {
				net -= convertCents(addedRev, s.orderBaseRate(order))
			}
		}
		id, err := s.recordAftersaleAdjustmentTx(ctx, tx, rt, "after_sale_cost", i18n.GetDefaultCurrency(), net, net, now)
		if err != nil {
			return err
		}
		fields["post_adjustment_id"], fields["adjust_day"] = id, rt.AdjustDay
	}
	if rt.ServiceType == afterExchange && rt.RefundAmount > 0 {
		_, err := s.recordAftersaleRefundTx(ctx, tx, order, rt, now)
		return err
	}
	return nil
}

func reshipSnapshotRevenue(raw []byte) int64 {
	var total int64
	for _, rec := range decodeReshipSnapshots(raw) {
		if rec.LineTotal > 0 {
			total += rec.LineTotal
		}
	}
	return total
}

func reshipSnapshotOrderItemIDs(raw []byte) []uint64 {
	seen := make(map[uint64]struct{})
	var ids []uint64
	for _, rec := range decodeReshipSnapshots(raw) {
		if rec.OrderItemID == 0 {
			continue
		}
		if _, ok := seen[rec.OrderItemID]; ok {
			continue
		}
		seen[rec.OrderItemID] = struct{}{}
		ids = append(ids, rec.OrderItemID)
	}
	return ids
}

func shipmentCostCents(facts *inventorycontract.OutboundOrderFacts) (cost, shipping int64) {
	if facts == nil {
		return 0, 0
	}
	var total float64
	for sku, n := range facts.ShippedQtyBySKU {
		total += facts.UnitCostBySKU[sku] * float64(n)
	}
	if c, ok := money.YuanFloatToCentsChecked(total); ok {
		cost = c
	}
	if facts.ShippingBaseCost != nil {
		if s, ok := money.YuanFloatToCentsChecked(*facts.ShippingBaseCost); ok {
			shipping = s
		}
	}
	return cost, shipping
}

// ConfirmAftersaleRefund 在验货后追加退款流水并完成售后。
func (s *Service) ConfirmAftersaleRefund(ctx context.Context, req *orderdto.AftersaleActionForm) error {
	row, err := s.readAftersaleAction(ctx, req)
	if err != nil {
		return err
	}
	if row.Status == ordermodel.ReturnStatusCompleted {
		return nil
	}
	if row.ServiceType != afterReturnRefund || row.ReturnInboundRef == "" || row.Status != ordermodel.ReturnStatusReceived {
		return orderenums.Err(orderenums.ErrReturnNotReceivable)
	}
	if req.Original && row.RefundAmount > 0 {
		return s.requestOriginalRefund(ctx, row.ProjectID, row, &orderdto.RefundOrderReq{OrderID: row.OrderID, Reason: row.Reason, OperatorID: req.OperatorID, OperatorName: req.OperatorName})
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		order, rt, err := s.lockAftersaleTx(ctx, tx, row)
		if err != nil {
			return err
		}
		if rt.Status == ordermodel.ReturnStatusCompleted {
			return nil
		}
		return s.confirmAftersaleRefundTx(ctx, tx, order, rt, "", req.OperatorID, req.OperatorName)
	})
}

func (s *Service) confirmAftersaleRefundTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity, transactionID string, operatorID uint64, operatorName string) error {
	refundRef := "return-" + rt.ReturnNo
	if order.OriginalRefundRef != "" && (transactionID == "" || order.OriginalRefundRef != refundRef) {
		return orderenums.Err(orderenums.ErrOriginalRefundPending)
	}
	if rt.ServiceType != afterReturnRefund || rt.ReturnInboundRef == "" || rt.Status != ordermodel.ReturnStatusReceived {
		return orderenums.Err(orderenums.ErrReturnNotReceivable)
	}
	now := time.Now().UTC()
	if err := s.checkRefundLimitTx(ctx, tx, order, 0); err != nil {
		return err
	}
	rt.ReviewerID, rt.ReviewerName = operatorID, operatorName
	id, err := s.recordAftersaleRefundTx(ctx, tx, order, rt, now)
	if err != nil {
		return err
	}
	fields := map[string]any{"status": ordermodel.ReturnStatusCompleted, "refunded_at": now, "update_time": now}
	if id != nil && rt.PostAdjustmentID == nil {
		fields["post_adjustment_id"], fields["adjust_day"] = id, rt.AdjustDay
	}
	if transactionID != "" {
		fields["transaction_id"] = transactionID
		if err := s.orders.PatchTx(ctx, tx, order.ProjectID, order.ID, map[string]any{"original_refund_ref": ""}); err != nil {
			return err
		}
	}
	return s.returns.UpdateFieldsTx(ctx, tx, rt.ProjectID, rt.ID, fields)
}

// aftersaleActions 区分待处理与仍可作废的换货单：任一仓库方向开始结算后都不能作废。
func (s *Service) aftersaleActions(ctx context.Context, row *ordermodel.ReturnEntity) (cancel, refund bool, err error) {
	refund = row.Status == ordermodel.ReturnStatusReceived && row.ReturnInboundRef != "" && row.ServiceType == afterReturnRefund
	cancel = row.Status == ordermodel.ReturnStatusApproved && (row.ReturnInboundRef != "" || row.OutboundSourceRef != "")
	if !cancel || row.ServiceType != afterExchange || s.inventory == nil {
		return cancel, refund, nil
	}
	err = s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		in, out, err := s.aftersaleWarehouseFactsTx(ctx, tx, row)
		cancel = err == nil && in == nil && out == nil
		return err
	})
	return cancel, refund, err
}

// CancelAftersale 撤销待处理售后，先锁仓库单据以保持与发包、验货同一锁顺序。
func (s *Service) CancelAftersale(ctx context.Context, req *orderdto.AftersaleActionForm) error {
	row, err := s.readAftersaleAction(ctx, req)
	if err != nil {
		return err
	}
	if row.Status != ordermodel.ReturnStatusApproved || (row.OutboundSourceRef == "" && row.ReturnInboundRef == "") {
		return orderenums.Err(orderenums.ErrReturnNotCancellable)
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.inventory.CancelAftersaleDraftsTx(ctx, tx, row.ProjectID, row.OutboundSourceRef, row.ReturnInboundRef); err != nil {
			return err
		}
		order, rt, err := s.lockAftersaleTx(ctx, tx, row)
		if err != nil {
			return err
		}
		if rt.Status != ordermodel.ReturnStatusApproved {
			return orderenums.Err(orderenums.ErrReturnNotCancellable)
		}
		now := time.Now().UTC()
		if rt.ServiceType == afterReship {
			if itemIDs := reshipSnapshotOrderItemIDs(rt.ReshipItems); len(itemIDs) > 0 {
				if err := s.items.DeleteByIDsTx(ctx, tx, rt.OrderID, itemIDs); err != nil {
					return err
				}
			}
			if addedRev := reshipSnapshotRevenue(rt.ReshipItems); addedRev > 0 && order.FrozenAt == nil {
				sub := max(int64(0), order.Subtotal-addedRev)
				tot := max(int64(0), order.Total-addedRev)
				base := max(int64(0), order.BaseTotal-convertCents(addedRev, s.orderBaseRate(order)))
				if err := s.orders.PatchTx(ctx, tx, order.ProjectID, order.ID, map[string]any{
					"subtotal": sub, "total": tot, "base_total": base, "update_time": now,
				}); err != nil {
					return err
				}
			}
		}
		return s.returns.UpdateFieldsTx(ctx, tx, rt.ProjectID, rt.ID, map[string]any{
			"status": ordermodel.ReturnStatusCancelled, "update_time": now,
		})
	})
}

func (s *Service) readAftersaleAction(ctx context.Context, req *orderdto.AftersaleActionForm) (*ordermodel.ReturnEntity, error) {
	if req == nil || req.ReturnID == 0 || req.ProjectID == "" || s.inventory == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	row, err := s.returns.GetByID(ctx, req.ProjectID, req.ReturnID)
	if err == nil && row == nil {
		err = orderenums.Err(orderenums.ErrReturnNotFound)
	}
	return row, err
}
