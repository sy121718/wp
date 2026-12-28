package orderservice

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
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

// aftersaleReshipSnapshot 记录补发出库明细与对应补发订单行快照（兼容 OutboundLine 字段）。
type aftersaleReshipSnapshot struct {
	ProductName  string `json:"productName"`
	VariantLabel string `json:"variantLabel"`
	SKUCode      string `json:"skuCode"`
	Quantity     int    `json:"quantity"`
	OrderItemID  uint64 `json:"orderItemId,omitempty"`
	UnitPrice    int64  `json:"unitPrice,omitempty"`
	LineTotal    int64  `json:"lineTotal,omitempty"`
}

type aftersaleTxOps struct {
	runTx               func(ctx context.Context, fn func(tx *gorm.DB) error) error
	lockOrder           func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error)
	listItems           func(ctx context.Context, tx *gorm.DB, orderID uint64) ([]*ordermodel.OrderItemEntity, error)
	createItems         func(ctx context.Context, tx *gorm.DB, items []*ordermodel.OrderItemEntity) error
	patchOrder          func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error
	createReturn        func(ctx context.Context, tx *gorm.DB, rt *ordermodel.ReturnEntity) error
	createReturnItems   func(ctx context.Context, tx *gorm.DB, rows []*ordermodel.ReturnItemEntity) error
	createReturnInbound func(ctx context.Context, tx *gorm.DB, draft *inventorycontract.ReturnInboundDraft) (string, error)
	createOutbound      func(ctx context.Context, tx *gorm.DB, draft *inventorycontract.OutboundDraft) (string, error)
}

func (s *Service) defaultAftersaleTxOps() aftersaleTxOps {
	return aftersaleTxOps{
		runTx:             s.orders.Transaction,
		lockOrder:         s.orders.LockByIDTx,
		listItems:         s.items.ListByOrderIDTx,
		createItems:       s.items.CreateBatchTx,
		patchOrder:        s.orders.PatchTx,
		createReturn:      s.returns.CreateTx,
		createReturnItems: s.returns.CreateItemsTx,
		createReturnInbound: func(ctx context.Context, tx *gorm.DB, draft *inventorycontract.ReturnInboundDraft) (string, error) {
			if s.inventory == nil {
				return "", orderenums.Err(orderenums.ErrInvalidParam)
			}
			return s.inventory.CreateReturnInboundTx(ctx, tx, draft)
		},
		createOutbound: func(ctx context.Context, tx *gorm.DB, draft *inventorycontract.OutboundDraft) (string, error) {
			if s.inventory == nil {
				return "", orderenums.Err(orderenums.ErrInvalidParam)
			}
			return s.inventory.CreateOutboundTx(ctx, tx, draft)
		},
	}
}

// CreateAftersale 由客服建单并在同一事务中创建仓库单据或记账。
func (s *Service) CreateAftersale(ctx context.Context, req *orderdto.AftersaleCreateForm) (uint64, error) {
	return s.createAftersaleWithOps(ctx, req, s.defaultAftersaleTxOps())
}

func (s *Service) createAftersaleWithOps(ctx context.Context, req *orderdto.AftersaleCreateForm, ops aftersaleTxOps) (uint64, error) {
	if err := validateAftersale(req); err != nil {
		return 0, err
	}
	var id uint64
	err := ops.runTx(ctx, func(tx *gorm.DB) error {
		order, err := ops.lockOrder(ctx, tx, req.ProjectID, req.OrderID)
		if err != nil {
			return err
		}
		if order == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		id, err = s.createAftersaleTxWithOps(ctx, tx, order, req, ops)
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func parseReshipUnitPriceCents(req *orderdto.AftersaleCreateForm) (int64, error) {
	if req == nil {
		return 0, nil
	}
	if req.ReshipUnitPriceCents != nil {
		if *req.ReshipUnitPriceCents < 0 {
			return 0, orderenums.Err(orderenums.ErrInvalidParam)
		}
		return *req.ReshipUnitPriceCents, nil
	}
	raw := strings.TrimSpace(req.ReshipUnitPrice)
	if raw == "" {
		return 0, nil
	}
	cents, err := orderdto.ParseYuanCents(raw)
	if err != nil || cents < 0 {
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return cents, nil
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
	if req.ServiceType == afterReship {
		if _, err := parseReshipUnitPriceCents(req); err != nil {
			return err
		}
		if _, _, err := parseCustomSKULines(req.ReshipSkuLines, req.ReshipSkuLineCodes, req.ReshipSkuLineQtys); err != nil {
			return err
		}
	}
	return nil
}

func validAdjustmentDay(day string) bool {
	_, err := utils.ParseDateOnlyUTC(day)
	return err == nil
}

func (s *Service) createAftersaleTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, req *orderdto.AftersaleCreateForm) (uint64, error) {
	return s.createAftersaleTxWithOps(ctx, tx, order, req, s.defaultAftersaleTxOps())
}

func (s *Service) createAftersaleTxWithOps(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, req *orderdto.AftersaleCreateForm, ops aftersaleTxOps) (uint64, error) {
	ctx = database.WithTxCtx(ctx, tx, order.ProjectID)
	stage := afterPreComplete
	if order.FrozenAt != nil && order.Status == ordermodel.OrderStatusCompleted {
		stage = afterPostComplete
	} else if order.FrozenAt != nil || !aftersaleOrderEligible(order.Status) {
		return 0, orderenums.Err(orderenums.ErrStatusTransition)
	}
	if req.RefundAmount > 0 {
		if order.OriginalRefundRef != "" {
			return 0, orderenums.Err(orderenums.ErrOriginalRefundPending)
		}
		if err := s.checkRefundLimitTx(ctx, tx, order, req.RefundAmount); err != nil {
			return 0, err
		}
	}
	now := time.Now().UTC()
	vouchers, err := json.Marshal(req.AttachmentIDs)
	if err != nil {
		return 0, err
	}
	rt := &ordermodel.ReturnEntity{TaxRefundAmount: -1,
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
	var returns []aftersaleLine
	if req.ServiceType == afterRefundOnly {
		rt.Status, rt.RefundedAt = ordermodel.ReturnStatusCompleted, &now
		if rt.PostAdjustmentID, err = s.recordAftersaleRefundTx(ctx, tx, order, rt, now); err != nil {
			return 0, err
		}
	} else {
		items, err := ops.listItems(ctx, tx, order.ID)
		if err != nil {
			return 0, err
		}
		var reship []aftersaleLine
		var reshipOrderItems []*ordermodel.OrderItemEntity
		if req.ServiceType == afterReturnRefund || req.ServiceType == afterExchange {
			returns, err = aftersaleSelection(items, req.ReturnItemIDs, req.ReturnQuantities)
			if err != nil {
				return 0, err
			}
		}
		if req.ServiceType == afterReship {
			var addedRevenue int64
			reship, reshipOrderItems, addedRevenue, err = s.buildReshipItems(ctx, order, items, req, now)
			if err != nil {
				return 0, err
			}
			// 补发单同事务写入 is_reship=true 订单行，确保补发数量自动进入商品销量统计与利润核算。
			if err := ops.createItems(ctx, tx, reshipOrderItems); err != nil {
				return 0, err
			}
			if addedRevenue > 0 && giftMethod(order.PaymentMethod) {
				return 0, orderenums.Err(orderenums.ErrOrderFrozen)
			}
			if addedRevenue > 0 && order.FrozenAt == nil {
				if err := s.applyReshipOrderRevenueTx(ctx, tx, order, addedRevenue, now, ops); err != nil {
					return 0, err
				}
			}
		} else if req.ServiceType != afterReturnRefund {
			reship, err = aftersaleSelection(items, req.ReshipItemIDs, req.ReshipQuantities)
			if err != nil {
				return 0, err
			}
		}
		if err := s.createAftersaleWarehouseTxWithOps(ctx, tx, order, rt, req, items, returns, reship, reshipOrderItems, ops); err != nil {
			return 0, err
		}
	}
	if err := ops.createReturn(ctx, tx, rt); err != nil {
		return 0, err
	}
	if len(returns) > 0 {
		if err := createAftersaleReturnItemsWithOps(ctx, tx, rt, returns, ops); err != nil {
			return 0, err
		}
	}
	return rt.ID, nil
}

func (s *Service) applyReshipOrderRevenueTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity,
	addedRevenue int64, now time.Time, ops aftersaleTxOps) error {
	if addedRevenue <= 0 {
		return nil
	}
	if addedRevenue > math.MaxInt64-order.Subtotal || addedRevenue > math.MaxInt64-order.Total {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	rate := s.orderBaseRate(order)
	addedBase := convertCents(addedRevenue, rate)
	baseTotal := order.BaseTotal
	if baseTotal == 0 && order.Total != 0 {
		baseTotal = convertCents(order.Total, rate)
	}
	if addedBase > math.MaxInt64-baseTotal {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	return ops.patchOrder(ctx, tx, order.ProjectID, order.ID, map[string]any{
		"subtotal":    order.Subtotal + addedRevenue,
		"total":       order.Total + addedRevenue,
		"base_total":  baseTotal + addedBase,
		"update_time": now,
	})
}

// buildReshipItems 为售后补发构造出库行与待写入 order_items 的补发行（支持原行补发、换品、套餐组件调整及补发单价）。
func (s *Service) buildReshipItems(ctx context.Context, order *ordermodel.OrderEntity, items []*ordermodel.OrderItemEntity,
	req *orderdto.AftersaleCreateForm, now time.Time) (reship []aftersaleLine, created []*ordermodel.OrderItemEntity, addedRevenue int64, err error) {
	selections, err := orderSelections(req.ReshipSelections, req.ReshipSelectionItemIDs, req.ReshipSelectionVariantIDs, req.ReshipSelectionQuantities)
	if err != nil {
		return nil, nil, 0, err
	}
	req.ReshipSelections = selections
	if req.AllowCustomComposition && len(selections) > 0 {
		return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	unitPriceCents, err := parseReshipUnitPriceCents(req)
	if err != nil {
		return nil, nil, 0, err
	}
	customLines, hasCustomLines, err := parseCustomSKULines(req.ReshipSkuLines, req.ReshipSkuLineCodes, req.ReshipSkuLineQtys)
	if err != nil {
		return nil, nil, 0, err
	}
	byID := make(map[uint64]*ordermodel.OrderItemEntity, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}

	newVariantID := strings.TrimSpace(req.ReshipNewVariantID)
	newProductID := strings.TrimSpace(req.ReshipNewProductID)
	newSKUCode := strings.ToUpper(strings.TrimSpace(req.ReshipNewSKUCode))
	wantsReplacement := newVariantID != "" || newSKUCode != "" || req.ReshipNewQuantity > 0

	if wantsReplacement {
		qty := req.ReshipNewQuantity
		if qty <= 0 {
			return nil, nil, 0, orderenums.Err(orderenums.ErrReturnQuantityInvalid)
		}
		var srcItem *ordermodel.OrderItemEntity
		var srcIDPtr *uint64
		if req.ReshipSourceItemID > 0 {
			srcItem = byID[req.ReshipSourceItemID]
			if srcItem == nil {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			srcIDPtr = uint64Ptr(srcItem.ID)
		}

		var snap *productcontract.VariantSnapshot
		var purchaseFrozen json.RawMessage
		if newVariantID != "" && s.product != nil {
			if req.AllowCustomComposition {
				snaps, err := s.product.VariantSnapshots(ctx, []string{newVariantID}, order.ProjectID)
				if err != nil {
					return nil, nil, 0, err
				}
				if len(snaps) != 1 || !snaps[0].Enabled {
					return nil, nil, 0, orderenums.Err(orderenums.ErrVariantNotFound)
				}
				snap = snaps[0]
			} else {
				quoted, err := s.product.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: order.ProjectID}, []productcontract.PurchaseLineReq{{VariantID: newVariantID, Quantity: qty, Selections: selections}})
				if err != nil {
					return nil, nil, 0, err
				}
				q := quoted.Lines[0]
				snap = q.Variant
				q.Snapshot.OverrideUnitPrice = &unitPriceCents
				purchaseFrozen, err = json.Marshal(q.Snapshot)
				if err != nil {
					return nil, nil, 0, err
				}
			}
			if newProductID != "" && snap.ProductID != "" && newProductID != snap.ProductID {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			if newSKUCode != "" && snap.SKU != "" && !strings.EqualFold(newSKUCode, snap.SKU) {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
		} else if newVariantID == "" && newSKUCode == "" {
			if srcItem == nil {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
		}

		var entity *ordermodel.OrderItemEntity
		switch {
		case snap != nil:
			skuLines := snapshotSKULines(snap, snap.SKU)
			if req.AllowCustomComposition {
				if !hasCustomLines {
					return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
				}
				if err := s.validateManualComposition(ctx, order.ProjectID, req.Reason, req.OperatorID, customLines); err != nil {
					return nil, nil, 0, err
				}
				var err error
				purchaseFrozen, err = compositionSnapshot(purchaseFrozen, skuLines, customLines, unitPriceCents, req.Reason, req.OperatorID)
				if err != nil {
					return nil, nil, 0, err
				}
				skuLines = customLines
			} else if hasCustomLines && !equalAdjustSKULines(customLines, skuLines) {
				return nil, nil, 0, orderenums.Err(orderenums.ErrActionDenied)
			}
			if len(skuLines) == 0 {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			lineTotal, ok := checkedMulInt64(unitPriceCents, int64(qty))
			if !ok {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			entity = &ordermodel.OrderItemEntity{
				OrderID:            order.ID,
				ProductID:          snap.ProductID,
				VariantID:          snap.VariantID,
				ProductName:        snap.ProductName,
				VariantLabel:       snap.VariantLabel,
				SKU:                snap.SKU,
				UnitPrice:          unitPriceCents,
				Quantity:           qty,
				LineSubtotal:       lineTotal,
				LineTotal:          lineTotal,
				CategorySnapshot:   json.Or(snap.CategorySnapshot, "[]"),
				BrandSnapshot:      snap.BrandSnapshot,
				ImageURL:           snap.ImageURL,
				IsBundle:           snap.IsBundle || len(skuLines) > 1,
				SKULines:           ordermodel.EncodeSKULines(skuLines),
				PurchaseSnapshot:   purchaseFrozen,
				IsReship:           true,
				ReshipSourceItemID: srcIDPtr,
				CreateTime:         now,
			}
		case srcItem != nil && newVariantID == "" && newSKUCode == "":
			skuLines := effectiveItemSKULines(srcItem)
			frozen, err := overriddenPurchaseSnapshot(srcItem.PurchaseSnapshot, unitPriceCents)
			if err != nil {
				return nil, nil, 0, err
			}
			if hasCustomLines && !equalAdjustSKULines(customLines, skuLines) {
				if !req.AllowCustomComposition {
					return nil, nil, 0, orderenums.Err(orderenums.ErrActionDenied)
				}
				if err := s.validateManualComposition(ctx, order.ProjectID, req.Reason, req.OperatorID, customLines); err != nil {
					return nil, nil, 0, err
				}
				frozen, err = compositionSnapshot(frozen, skuLines, customLines, unitPriceCents, req.Reason, req.OperatorID)
				if err != nil {
					return nil, nil, 0, err
				}
				skuLines = customLines
			}
			if len(skuLines) == 0 {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			lineTotal, ok := checkedMulInt64(unitPriceCents, int64(qty))
			if !ok {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			entity = &ordermodel.OrderItemEntity{
				OrderID:            order.ID,
				ProductID:          srcItem.ProductID,
				VariantID:          srcItem.VariantID,
				ProductName:        srcItem.ProductName,
				VariantLabel:       srcItem.VariantLabel,
				SKU:                srcItem.SKU,
				UnitPrice:          unitPriceCents,
				Quantity:           qty,
				LineSubtotal:       lineTotal,
				LineTotal:          lineTotal,
				CategorySnapshot:   json.Or(srcItem.CategorySnapshot, "[]"),
				BrandSnapshot:      srcItem.BrandSnapshot,
				ImageURL:           srcItem.ImageURL,
				PurchaseSnapshot:   frozen,
				IsBundle:           srcItem.IsBundle || len(skuLines) > 1,
				SKULines:           ordermodel.EncodeSKULines(skuLines),
				IsReship:           true,
				ReshipSourceItemID: srcIDPtr,
				CreateTime:         now,
			}
		default:
			if newProductID == "" || newVariantID == "" || newSKUCode == "" {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			skuLines := []ordermodel.SKULine{{SKUCode: newSKUCode, Qty: 1}}
			if hasCustomLines {
				skuLines = customLines
			}
			lineTotal, ok := checkedMulInt64(unitPriceCents, int64(qty))
			if !ok {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			entity = &ordermodel.OrderItemEntity{
				OrderID:            order.ID,
				ProductID:          newProductID,
				VariantID:          newVariantID,
				ProductName:        newSKUCode,
				SKU:                newSKUCode,
				UnitPrice:          unitPriceCents,
				Quantity:           qty,
				LineSubtotal:       lineTotal,
				LineTotal:          lineTotal,
				CategorySnapshot:   json.RawMessage("[]"),
				IsBundle:           len(skuLines) > 1,
				SKULines:           ordermodel.EncodeSKULines(skuLines),
				IsReship:           true,
				ReshipSourceItemID: srcIDPtr,
				CreateTime:         now,
			}
		}
		if entity.LineTotal > math.MaxInt64-addedRevenue {
			return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
		}
		addedRevenue += entity.LineTotal
		created = append(created, entity)
		reship = append(reship, aftersaleLine{item: entity, quantity: qty})
	}

	// 若同时或单独勾选了原订单行补发数量，按原订单行生成 is_reship=true 补发行。
	hasPositiveOriginal := false
	for _, q := range req.ReshipQuantities {
		if q > 0 {
			hasPositiveOriginal = true
			break
		}
	}
	if hasPositiveOriginal || (!wantsReplacement && len(req.ReshipItemIDs) > 0) {
		origSelected, serr := aftersaleSelection(items, req.ReshipItemIDs, req.ReshipQuantities)
		if serr != nil {
			return nil, nil, 0, serr
		}
		for _, sel := range origSelected {
			src := sel.item
			skuLines := effectiveItemSKULines(src)
			frozen, err := overriddenPurchaseSnapshot(src.PurchaseSnapshot, unitPriceCents)
			if err != nil {
				return nil, nil, 0, err
			}
			if hasCustomLines && !wantsReplacement {
				if len(origSelected) != 1 || !req.AllowCustomComposition {
					return nil, nil, 0, orderenums.Err(orderenums.ErrActionDenied)
				}
				if err := s.validateManualComposition(ctx, order.ProjectID, req.Reason, req.OperatorID, customLines); err != nil {
					return nil, nil, 0, err
				}
				frozen, err = compositionSnapshot(frozen, skuLines, customLines, unitPriceCents, req.Reason, req.OperatorID)
				if err != nil {
					return nil, nil, 0, err
				}
				skuLines = customLines
			}
			lineTotal, ok := checkedMulInt64(unitPriceCents, int64(sel.quantity))
			if !ok || lineTotal > math.MaxInt64-addedRevenue {
				return nil, nil, 0, orderenums.Err(orderenums.ErrInvalidParam)
			}
			entity := &ordermodel.OrderItemEntity{
				OrderID:            order.ID,
				ProductID:          src.ProductID,
				VariantID:          src.VariantID,
				ProductName:        src.ProductName,
				VariantLabel:       src.VariantLabel,
				SKU:                src.SKU,
				UnitPrice:          unitPriceCents,
				Quantity:           sel.quantity,
				LineSubtotal:       lineTotal,
				LineTotal:          lineTotal,
				CategorySnapshot:   json.Or(src.CategorySnapshot, "[]"),
				BrandSnapshot:      src.BrandSnapshot,
				ImageURL:           src.ImageURL,
				PurchaseSnapshot:   frozen,
				IsBundle:           src.IsBundle || len(skuLines) > 1,
				SKULines:           ordermodel.EncodeSKULines(skuLines),
				IsReship:           true,
				ReshipSourceItemID: uint64Ptr(src.ID),
				CreateTime:         now,
			}
			addedRevenue += lineTotal
			created = append(created, entity)
			reship = append(reship, aftersaleLine{item: entity, quantity: sel.quantity})
		}
	}

	if len(reship) == 0 {
		return nil, nil, 0, orderenums.Err(orderenums.ErrReturnItemsRequired)
	}
	return reship, created, addedRevenue, nil
}

func decodeReshipSnapshots(raw json.RawMessage) []aftersaleReshipSnapshot {
	if len(raw) == 0 {
		return nil
	}
	var out []aftersaleReshipSnapshot
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func aftersaleOrderEligible(status string) bool {
	switch status {
	case ordermodel.OrderStatusPaid, ordermodel.OrderStatusReadyToShip, ordermodel.OrderStatusPartialShipped, ordermodel.OrderStatusShipped, ordermodel.OrderStatusReshipping:
		return true
	}
	return false
}

func (s *Service) createAftersaleWarehouseTxWithOps(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity,
	rt *ordermodel.ReturnEntity, req *orderdto.AftersaleCreateForm, items []*ordermodel.OrderItemEntity,
	returns, reship []aftersaleLine, reshipOrderItems []*ordermodel.OrderItemEntity, ops aftersaleTxOps) error {
	if len(returns) > 0 {
		lines, err := s.aftersaleInboundLinesTx(ctx, tx, order, items, returns)
		if err != nil {
			return err
		}
		rt.ReturnInboundRef = "RET-" + rt.ReturnNo
		if _, err := ops.createReturnInbound(ctx, tx, &inventorycontract.ReturnInboundDraft{
			ProjectID: order.ProjectID, SourceRef: rt.ReturnInboundRef, Remark: rt.Reason,
			OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName, Lines: lines,
		}); err != nil {
			return err
		}
	}
	if req.ServiceType == afterReturnRefund {
		return nil
	}
	lines, err := aftersaleOutboundLines(reship)
	if err != nil {
		return err
	}
	if len(reshipOrderItems) > 0 {
		snaps := make([]aftersaleReshipSnapshot, 0, len(lines))
		for _, line := range reship {
			parts := skuLinesToOutbound(line.item, line.quantity)
			for i, p := range parts {
				rec := aftersaleReshipSnapshot{
					ProductName:  p.ProductName,
					VariantLabel: p.VariantLabel,
					SKUCode:      p.SKUCode,
					Quantity:     p.Quantity,
					OrderItemID:  line.item.ID,
				}
				if i == 0 {
					rec.UnitPrice = line.item.UnitPrice
					rec.LineTotal = line.item.LineTotal
				}
				snaps = append(snaps, rec)
			}
		}
		rt.ReshipItems, err = json.Marshal(snaps)
	} else {
		rt.ReshipItems, err = json.Marshal(lines)
	}
	if err != nil {
		return err
	}
	rt.OutboundSourceRef = "AS-" + rt.ReturnNo
	_, err = ops.createOutbound(ctx, tx, &inventorycontract.OutboundDraft{
		ProjectID: order.ProjectID, SourceRef: rt.OutboundSourceRef, Remark: rt.Reason,
		ReceiverName: order.ShipName, ReceiverPhone: order.ShipPhone, ReceiverCountry: order.ShipCountry,
		ReceiverProvince: order.ShipProvince, ReceiverCity: order.ShipCity, ReceiverDistrict: order.ShipDistrict,
		ReceiverAddress: order.ShipAddress, ReceiverZip: order.ShipZip, Currency: order.Currency,
		OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName, Lines: lines,
	})
	return err
}

// 仓库明细与退货记录共用同一组已验证的订单行，零数量也不能覆盖前一行。
type aftersaleLine struct {
	item     *ordermodel.OrderItemEntity
	quantity int
}

func aftersaleSelection(items []*ordermodel.OrderItemEntity, ids []uint64, qty []int) ([]aftersaleLine, error) {
	if len(ids) == 0 || len(ids) != len(qty) {
		return nil, orderenums.Err(orderenums.ErrReturnItemsRequired)
	}
	byID := make(map[uint64]*ordermodel.OrderItemEntity, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	var selected []aftersaleLine
	for i, id := range ids {
		item := byID[id]
		if item == nil {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		delete(byID, id)
		if qty[i] < 0 || qty[i] > item.Quantity {
			return nil, orderenums.Err(orderenums.ErrReturnQuantityInvalid)
		}
		if qty[i] > 0 {
			selected = append(selected, aftersaleLine{item: item, quantity: qty[i]})
		}
	}
	if len(selected) == 0 {
		return nil, orderenums.Err(orderenums.ErrReturnItemsRequired)
	}
	return selected, nil
}

func aftersaleOutboundLines(selected []aftersaleLine) ([]inventorycontract.OutboundLine, error) {
	var lines []inventorycontract.OutboundLine
	for _, line := range selected {
		parts := skuLinesToOutbound(line.item, line.quantity)
		if len(parts) == 0 {
			return nil, orderenums.Err(orderenums.ErrReturnItemsRequired)
		}
		lines = append(lines, parts...)
	}
	return lines, nil
}

func (s *Service) aftersaleInboundLinesTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, items []*ordermodel.OrderItemEntity, selected []aftersaleLine) ([]inventorycontract.ReturnInboundLine, error) {
	left, err := s.returnableByItemTx(ctx, tx, order.ProjectID, order.ID, items)
	if err != nil {
		return nil, err
	}
	for _, line := range selected {
		if line.quantity > left[line.item.ID] {
			return nil, orderenums.Err(orderenums.ErrReturnQuantityExceeded)
		}
	}
	lines, err := aftersaleOutboundLines(selected)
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

func createAftersaleReturnItemsWithOps(ctx context.Context, tx *gorm.DB, rt *ordermodel.ReturnEntity, selected []aftersaleLine, ops aftersaleTxOps) error {
	rows := make([]*ordermodel.ReturnItemEntity, 0, len(selected))
	for _, line := range selected {
		item, qty := line.item, line.quantity
		rows = append(rows, &ordermodel.ReturnItemEntity{
			ReturnID: rt.ID, OrderItemID: item.ID, ProductID: item.ProductID, VariantID: item.VariantID,
			ProductName: item.ProductName, VariantLabel: item.VariantLabel, SKU: item.SKU,
			Quantity: qty, UnitPrice: item.UnitPrice, CreateTime: rt.CreateTime,
		})
	}
	return ops.createReturnItems(ctx, tx, rows)
}

func (s *Service) recordAftersaleRefundTx(ctx context.Context, tx *gorm.DB, order *ordermodel.OrderEntity, rt *ordermodel.ReturnEntity, now time.Time) (*string, error) {
	if rt.RefundAmount == 0 {
		return nil, nil
	}
	if err := s.recordTaxRefundTx(ctx, tx, order, rt.RefundAmount, "aftersale-"+rt.ReturnNo, rt.ReturnNo, now); err != nil {
		return nil, err
	}
	base := convertCents(rt.RefundAmount, s.orderBaseRate(order))
	if rt.OrderStage == afterPostComplete {
		id, err := s.recordAftersaleAdjustmentTx(ctx, tx, rt, "refund", order.Currency, rt.RefundAmount, base, now)
		if err != nil {
			return nil, err
		}
		return id, s.syncBenefitFactTx(ctx, tx, order)
	}
	err := s.orders.InsertFeeTx(ctx, tx, &ordermodel.FeeEntity{
		ID: uuid.NewString(), ProjectID: order.ProjectID, OrderID: order.ID, Kind: "refund",
		Currency: order.Currency, Amount: rt.RefundAmount, BaseAmount: base, Reason: rt.Reason,
		OperatorID: operatorIDText(rt.ReviewerID), OperatorName: rt.ReviewerName, CreateTime: now,
	})
	if err != nil {
		return nil, err
	}
	return nil, s.syncBenefitFactTx(ctx, tx, order)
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
