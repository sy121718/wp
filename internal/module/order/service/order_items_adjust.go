package orderservice

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
)

const maxAdjustOrderItems = 100

// OrderItemsAdjustDrawer 组装「编辑商品明细」抽屉视图数据（各行已发/已分配进度与删除资格均由 service 给出）。
func (s *Service) OrderItemsAdjustDrawer(ctx context.Context, projectID string, orderID uint64) (*orderdto.OrderItemsAdjustDrawerResp, error) {
	pid, err := s.resolveOrderProject(ctx, orderID, projectID)
	if err != nil {
		return nil, err
	}
	detail, err := s.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: pid, OrderID: orderID})
	if err != nil {
		return nil, err
	}
	if detail == nil || detail.Head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	entities, err := s.items.ListByOrderID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	progressRows, err := s.shipments.Progress(ctx, pid, []uint64{orderID})
	if err != nil {
		return nil, err
	}
	progress := shipmentProgressOf(progressRows)
	rows := make([]orderdto.OrderItemsAdjustRowView, 0, len(entities))
	for _, it := range entities {
		shipped := progress.shipped[it.ID]
		allocated := progress.allocated[it.ID]
		skuLines := effectiveItemSKULines(it)
		dtoLines := make([]orderdto.PackageSkuLine, 0, len(skuLines))
		for _, l := range skuLines {
			dtoLines = append(dtoLines, orderdto.PackageSkuLine{SKUCode: l.SKUCode, Qty: l.Qty})
		}
		linesJSON := "[]"
		if b, merr := json.Marshal(dtoLines); merr == nil {
			linesJSON = string(b)
		}
		minQty := 1
		if shipped > minQty {
			minQty = shipped
		}
		rows = append(rows, orderdto.OrderItemsAdjustRowView{
			ID:            it.ID,
			ProductID:     it.ProductID,
			VariantID:     it.VariantID,
			ProductName:   it.ProductName,
			VariantLabel:  it.VariantLabel,
			SKU:           it.SKU,
			UnitPrice:     it.UnitPrice,
			UnitPriceText: money.FormatCentsFixed(it.UnitPrice),
			Quantity:      it.Quantity,
			AllocatedQty:  allocated,
			ShippedQty:    shipped,
			CanDelete:     shipped == 0 && !it.IsReship,
			MinQuantity:   minQty,
			IsBundle:      it.IsBundle || len(dtoLines) > 1,
			IsReship:      it.IsReship,
			SKULines:      dtoLines,
			SKULinesJSON:  linesJSON,
		})
	}
	canEdit := detail.Head.FrozenAt == nil && isAdjustItemsAllowedStatus(detail.Head.Status)
	return &orderdto.OrderItemsAdjustDrawerResp{
		SelectedProject: pid,
		Order:           detail,
		Rows:            rows,
		Currency:        detail.Head.Currency,
		CanEdit:         canEdit,
	}, nil
}

func isAdjustItemsAllowedStatus(status string) bool {
	switch status {
	case ordermodel.OrderStatusPaid, orderStatusReadyToShip, orderStatusPartialShipped:
		return true
	default:
		return false
	}
}

type adjustItemsTxOps struct {
	runTx                 func(ctx context.Context, fn func(tx *gorm.DB) error) error
	lockOrder             func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error)
	listItems             func(ctx context.Context, tx *gorm.DB, orderID uint64) ([]*ordermodel.OrderItemEntity, error)
	shipmentProgress      func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (shipmentProgress, error)
	cancelPendingPackages func(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity) (int, bool, error)
	releaseStock          func(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error
	reserveStock          func(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error
	deleteItems           func(ctx context.Context, tx *gorm.DB, orderID uint64, ids []uint64) error
	updateItemFields      func(ctx context.Context, tx *gorm.DB, id uint64, fields map[string]any) error
	createItems           func(ctx context.Context, tx *gorm.DB, items []*ordermodel.OrderItemEntity) error
	patchOrder            func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error
	createLog             func(ctx context.Context, tx *gorm.DB, log *ordermodel.OrderStatusLogEntity) error
}

func (s *Service) defaultAdjustItemsTxOps() adjustItemsTxOps {
	return adjustItemsTxOps{
		runTx:                 s.orders.Transaction,
		lockOrder:             s.orders.LockByIDTx,
		listItems:             s.items.ListByOrderIDTx,
		shipmentProgress:      s.shipmentProgressTx,
		cancelPendingPackages: s.cancelPendingPackagePlansTx,
		releaseStock: func(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error {
			if s.inventory == nil {
				return nil
			}
			return s.inventory.ReleaseStockTx(ctx, tx, req)
		},
		reserveStock: func(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error {
			if s.inventory == nil {
				return nil
			}
			return s.inventory.ReserveStockTx(ctx, tx, req)
		},
		deleteItems:      s.items.DeleteByIDsTx,
		updateItemFields: s.items.UpdateFieldsTx,
		createItems:      s.items.CreateBatchTx,
		patchOrder:       s.orders.PatchTx,
		createLog:        s.logs.CreateTx,
	}
}

// AdjustOrderItems 调整待发货 / 部分发货订单的商品明细（未出库行改量、删除完全未出库行、追加新商品行），
// 同事务按差额净增/净减库存预占、自动作废未发待包方案、重算订单小计与总额并写入审计日志；
// 严禁改动或删除已出库行，不改动收货地址与客户运费。
func (s *Service) AdjustOrderItems(ctx context.Context, req *orderdto.AdjustOrderItemsReq) error {
	if req == nil || req.OrderID == 0 || len(req.Items) == 0 || len(req.Items) > maxAdjustOrderItems {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return err
	}
	return s.adjustOrderItemsWithOps(ctx, pid, req, s.defaultAdjustItemsTxOps())
}

func (s *Service) adjustOrderItemsWithOps(ctx context.Context, pid string, req *orderdto.AdjustOrderItemsReq, ops adjustItemsTxOps) error {
	if req == nil || req.OrderID == 0 || len(req.Items) == 0 || len(req.Items) > maxAdjustOrderItems || strings.TrimSpace(pid) == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	newLines := []productcontract.PurchaseLineReq{}
	manualIDs := []string{}
	manualLines := []ordermodel.SKULine{}
	seenItemID := map[uint64]bool{}
	for _, line := range req.Items {
		if line.Quantity < 1 || line.Quantity > maxItemQuantity {
			return orderenums.Err(orderenums.ErrQuantityInvalid)
		}
		if len(line.SkuLines) > 0 && req.AllowCustomComposition {
			if len(line.Selections) > 0 {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			lines, _, err := parseCustomSKULines(line.SkuLines, nil, nil)
			if err != nil {
				return err
			}
			manualLines = append(manualLines, lines...)
			if line.OrderItemID == 0 {
				manualIDs = append(manualIDs, line.VariantID)
			}
		}
		if line.OrderItemID > 0 {
			if seenItemID[line.OrderItemID] {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			seenItemID[line.OrderItemID] = true
			if len(line.Selections) > 0 {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
		} else if !req.AllowCustomComposition || len(line.SkuLines) == 0 {
			newLines = append(newLines, productcontract.PurchaseLineReq{VariantID: strings.TrimSpace(line.VariantID), Quantity: line.Quantity, Selections: line.Selections})
		}
	}

	now := time.Now().UTC()
	reason := strings.TrimSpace(req.Reason)

	return ops.runTx(ctx, func(tx *gorm.DB) error {
		e, err := ops.lockOrder(ctx, tx, pid, req.OrderID)
		if err != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if giftMethod(e.PaymentMethod) {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		if hasFrozenTaxRule(e) {
			return orderenums.Err(orderenums.ErrTaxFrozen)
		}
		if e.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		if !isAdjustItemsAllowedStatus(e.Status) {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		ctx = database.WithTxCtx(ctx, tx, pid)
		if len(manualLines) > 0 {
			if err := s.validateManualComposition(ctx, pid, req.Reason, req.OperatorID, manualLines); err != nil {
				return err
			}
		}
		manualSnaps := map[string]*productcontract.VariantSnapshot{}
		if len(manualIDs) > 0 {
			rows, err := s.product.VariantSnapshots(ctx, manualIDs, pid)
			if err != nil {
				return err
			}
			for _, row := range rows {
				manualSnaps[row.VariantID] = row
			}
		}
		var quoted *productcontract.PurchaseQuote
		if len(newLines) > 0 {
			var qerr error
			quoted, qerr = s.product.QuotePurchaseLinesTx(ctx, tx, productcontract.PurchaseScope{ProjectID: pid}, newLines)
			if qerr != nil {
				return qerr
			}
		}
		quoteIndex := 0
		existing, err := ops.listItems(ctx, tx, e.ID)
		if err != nil {
			return err
		}
		if err := validateFrozenOrderDiscounts(e, existing); err != nil {
			return err
		}
		progress, err := ops.shipmentProgress(ctx, tx, pid, e.ID)
		if err != nil {
			return err
		}

		byID := make(map[uint64]*ordermodel.OrderItemEntity, len(existing))
		for _, it := range existing {
			byID[it.ID] = it
		}

		// 校验已出库行与补发行均不得被删除。
		for _, old := range existing {
			if _, kept := seenItemID[old.ID]; !kept {
				if progress.shipped[old.ID] > 0 || old.IsReship {
					return orderenums.Err(orderenums.ErrStatusTransition)
				}
			}
		}

		type pendingUpdate struct {
			id     uint64
			fields map[string]any
		}
		type skuMeta struct {
			productID string
			variantID string
			qty       int
		}

		oldSKU := make(map[string]*skuMeta)
		newSKU := make(map[string]*skuMeta)
		addSKU := func(m map[string]*skuMeta, productID, variantID string, lines []ordermodel.SKULine, mult int) {
			for _, l := range lines {
				code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
				if code == "" || l.Qty <= 0 || mult <= 0 {
					continue
				}
				entry := m[code]
				if entry == nil {
					entry = &skuMeta{productID: productID, variantID: variantID}
					m[code] = entry
				}
				entry.qty += l.Qty * mult
			}
		}

		// 统计旧未出库非补发行占用的 SKU 数量（已出库行不可变动，差额恒为 0）。
		deletedIDs := make([]uint64, 0)
		for _, old := range existing {
			if progress.shipped[old.ID] > 0 || old.IsReship {
				continue
			}
			addSKU(oldSKU, old.ProductID, old.VariantID, effectiveItemSKULines(old), old.Quantity)
			if _, kept := seenItemID[old.ID]; !kept {
				deletedIDs = append(deletedIDs, old.ID)
			}
		}

		updates := make([]pendingUpdate, 0)
		addedItems := make([]*ordermodel.OrderItemEntity, 0)
		retainedItems := make([]*ordermodel.OrderItemEntity, 0, len(existing))
		var newSubtotal int64

		for _, line := range req.Items {
			if line.OrderItemID > 0 {
				old := byID[line.OrderItemID]
				if old == nil {
					return orderenums.Err(orderenums.ErrInvalidParam)
				}
				shipped := progress.shipped[old.ID]
				locked := shipped > 0 || old.IsReship

				unitPrice, priceProvided, perr := resolveAdjustUnitPrice(line, old.UnitPrice)
				if perr != nil {
					return perr
				}
				customLines, hasCustomLines, lerr := parseCustomSKULines(line.SkuLines, nil, nil)
				if lerr != nil {
					return lerr
				}

				if locked {
					if line.Quantity < shipped {
						return orderenums.Err(orderenums.ErrShipQuantityExceeded)
					}
					if line.Quantity != old.Quantity {
						return orderenums.Err(orderenums.ErrStatusTransition)
					}
					if priceProvided && unitPrice != old.UnitPrice {
						return orderenums.Err(orderenums.ErrStatusTransition)
					}
					if hasCustomLines && !sameSKULines(effectiveItemSKULines(old), customLines) {
						return orderenums.Err(orderenums.ErrStatusTransition)
					}
					if old.LineSubtotal > math.MaxInt64-newSubtotal {
						return orderenums.Err(orderenums.ErrInvalidParam)
					}
					newSubtotal += old.LineSubtotal
					retainedItems = append(retainedItems, old)
					continue
				}

				effLines := effectiveItemSKULines(old)
				if old.LineDiscount > 0 && hasCustomLines && !equalAdjustSKULines(customLines, effLines) {
					return orderenums.Err(orderenums.ErrDiscountFrozen)
				}
				frozen, err := overriddenPurchaseSnapshot(old.PurchaseSnapshot, unitPrice)
				if err != nil {
					return err
				}
				if hasCustomLines && !equalAdjustSKULines(customLines, effLines) {
					if !req.AllowCustomComposition {
						return orderenums.Err(orderenums.ErrActionDenied)
					}
					frozen, err = compositionSnapshot(frozen, effLines, customLines, unitPrice, req.Reason, req.OperatorID)
					if err != nil {
						return err
					}
					effLines = customLines
				}
				addSKU(newSKU, old.ProductID, old.VariantID, effLines, line.Quantity)

				lineSub, ok := checkedMulInt64(unitPrice, int64(line.Quantity))
				if !ok || lineSub > math.MaxInt64-newSubtotal {
					return orderenums.Err(orderenums.ErrInvalidParam)
				}
				newSubtotal += lineSub

				couponDisc, memberDisc, ruleDisc, _, derr := frozenLineDiscounts(old, line.Quantity, unitPrice)
				if derr != nil {
					return derr
				}
				lineDisc := couponDisc + memberDisc + ruleDisc
				if old.LineTax > math.MaxInt64-(lineSub-lineDisc) {
					return orderenums.Err(orderenums.ErrInvalidParam)
				}
				lineTotal := lineSub - lineDisc + old.LineTax
				next := *old
				next.Quantity, next.UnitPrice, next.LineSubtotal = line.Quantity, unitPrice, lineSub
				next.CouponDiscount, next.MembershipDiscount, next.RuleDiscount = couponDisc, memberDisc, ruleDisc
				next.LineDiscount, next.LineTotal = lineDisc, lineTotal
				if couponDisc > 0 || old.CouponDiscount > 0 {
					var fact couponLineSnapshot
					if json.Unmarshal(old.CouponSnapshot, &fact) != nil {
						return orderenums.Err(orderenums.ErrDiscountFrozen)
					}
					fact.Quantity, fact.EligibleSubtotal, fact.Discount = line.Quantity, lineSub, couponDisc
					next.CouponSnapshot, err = json.Marshal(fact)
					if err != nil {
						return err
					}
				}
				retainedItems = append(retainedItems, &next)

				isBundle := old.IsBundle || len(effLines) > 1
				encoded := ordermodel.EncodeSKULines(effLines)

				if line.Quantity != old.Quantity || unitPrice != old.UnitPrice ||
					lineSub != old.LineSubtotal || lineDisc != old.LineDiscount ||
					lineTotal != old.LineTotal || isBundle != old.IsBundle ||
					(hasCustomLines && !sameSKULines(effectiveItemSKULines(old), effLines)) {
					updates = append(updates, pendingUpdate{
						id: old.ID,
						fields: map[string]any{
							"quantity":            line.Quantity,
							"unit_price":          unitPrice,
							"line_subtotal":       lineSub,
							"line_discount":       lineDisc,
							"coupon_discount":     couponDisc,
							"membership_discount": memberDisc,
							"rule_discount":       ruleDisc,
							"coupon_snapshot":     next.CouponSnapshot,
							"line_total":          lineTotal,
							"is_bundle":           isBundle,
							"sku_lines":           encoded,
							"purchase_snapshot":   frozen,
						},
					})
				}
				continue
			}

			// 新增商品行。
			var q *productcontract.PurchaseLineQuote
			manual := req.AllowCustomComposition && len(line.SkuLines) > 0
			if manual {
				sn := manualSnaps[line.VariantID]
				if sn == nil {
					return orderenums.Err(orderenums.ErrVariantNotFound)
				}
				q = &productcontract.PurchaseLineQuote{Variant: sn, UnitPrice: sn.Price, Snapshot: productcontract.PurchaseSnapshot{Version: 1, BaseUnitPrice: sn.Price, UnitPrice: sn.Price, MinimumQuantity: 1, PricingMode: "manual_composition"}}
			} else {
				q = quoted.Lines[quoteIndex]
				quoteIndex++
			}
			sn := q.Variant
			if sn == nil || !sn.Enabled {
				return orderenums.Err(orderenums.ErrVariantNotFound)
			}
			if pidIn := strings.TrimSpace(line.ProductID); pidIn != "" && sn.ProductID != "" && pidIn != sn.ProductID {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			if skuIn := strings.TrimSpace(line.SKUCode); skuIn != "" && sn.SKU != "" && !strings.EqualFold(skuIn, sn.SKU) {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			unitPrice, overridden, perr := resolveAdjustUnitPrice(line, q.UnitPrice)
			if perr != nil {
				return perr
			}
			customLines, hasCustomLines, lerr := parseCustomSKULines(line.SkuLines, nil, nil)
			if lerr != nil {
				return lerr
			}
			effLines := snapshotSKULines(sn, sn.SKU)
			if hasCustomLines && !manual && !equalAdjustSKULines(customLines, effLines) {
				return orderenums.Err(orderenums.ErrActionDenied)
			}
			if overridden {
				q.Snapshot.OverrideUnitPrice = &unitPrice
			}
			frozen, ferr := json.Marshal(q.Snapshot)
			if ferr != nil {
				return ferr
			}
			if manual {
				var err error
				frozen, err = compositionSnapshot(frozen, effLines, customLines, unitPrice, req.Reason, req.OperatorID)
				if err != nil {
					return err
				}
				effLines = customLines
			}
			if len(effLines) == 0 {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			lineSub, ok := checkedMulInt64(unitPrice, int64(line.Quantity))
			if !ok || lineSub > math.MaxInt64-newSubtotal {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			newSubtotal += lineSub
			addSKU(newSKU, sn.ProductID, sn.VariantID, effLines, line.Quantity)

			addedItems = append(addedItems, &ordermodel.OrderItemEntity{
				OrderID:          e.ID,
				ProductID:        sn.ProductID,
				VariantID:        sn.VariantID,
				ProductName:      sn.ProductName,
				VariantLabel:     sn.VariantLabel,
				SKU:              sn.SKU,
				UnitPrice:        unitPrice,
				Quantity:         line.Quantity,
				LineSubtotal:     lineSub,
				LineDiscount:     0,
				LineTax:          0,
				LineTotal:        lineSub,
				CategorySnapshot: json.Or(sn.CategorySnapshot, "[]"),
				BrandSnapshot:    sn.BrandSnapshot,
				ImageURL:         sn.ImageURL,
				IsBundle:         sn.IsBundle || len(effLines) > 1,
				SKULines:         ordermodel.EncodeSKULines(effLines),
				PurchaseSnapshot: frozen,
				CreateTime:       now,
			})
		}

		// 按 SKU 排序计算净增 / 净减库存预占差额。
		allCodes := make([]string, 0, len(oldSKU)+len(newSKU))
		codeSeen := make(map[string]struct{}, len(oldSKU)+len(newSKU))
		for code := range oldSKU {
			codeSeen[code] = struct{}{}
			allCodes = append(allCodes, code)
		}
		for code := range newSKU {
			if _, ok := codeSeen[code]; !ok {
				codeSeen[code] = struct{}{}
				allCodes = append(allCodes, code)
			}
		}
		sort.Strings(allCodes)

		releaseLines := make([]inventorycontract.ReserveStockLine, 0)
		reserveLines := make([]inventorycontract.ReserveStockLine, 0)
		for _, code := range allCodes {
			var oq, nq int
			if om := oldSKU[code]; om != nil {
				oq = om.qty
			}
			if nm := newSKU[code]; nm != nil {
				nq = nm.qty
			}
			if delta := nq - oq; delta < 0 {
				om := oldSKU[code]
				releaseLines = append(releaseLines, inventorycontract.ReserveStockLine{
					ProductID: om.productID, VariantID: om.variantID, SKUCode: code, Quantity: -delta,
				})
			} else if delta > 0 {
				nm := newSKU[code]
				reserveLines = append(reserveLines, inventorycontract.ReserveStockLine{
					ProductID: nm.productID, VariantID: nm.variantID, SKUCode: code, Quantity: delta,
				})
			}
		}

		// 自动作废未发待包方案及关联未发出库单，不影响已发包。
		cancelledPlans, hasPacked, cerr := ops.cancelPendingPackages(ctx, tx, e)
		if cerr != nil {
			return cerr
		}

		// 净释放多余预占，再净追加新增预占；库存不足时整笔事务回滚。
		if len(releaseLines) > 0 {
			if err := ops.releaseStock(ctx, tx, &inventorycontract.ReserveStockReq{
				ProjectID: pid, SourceType: "order", SourceRef: e.OrderNo,
				Remark: "改单释放多余预占", Lines: releaseLines,
			}); err != nil {
				return err
			}
		}
		if len(reserveLines) > 0 {
			if err := ops.reserveStock(ctx, tx, &inventorycontract.ReserveStockReq{
				ProjectID: pid, SourceType: "order", SourceRef: e.OrderNo,
				Remark: "改单追加预占", Lines: reserveLines,
			}); err != nil {
				return mapStockError(err)
			}
		}

		if len(deletedIDs) > 0 {
			if err := ops.deleteItems(ctx, tx, e.ID, deletedIDs); err != nil {
				return err
			}
		}
		for _, u := range updates {
			if err := ops.updateItemFields(ctx, tx, u.id, u.fields); err != nil {
				return err
			}
		}
		if len(addedItems) > 0 {
			if err := ops.createItems(ctx, tx, addedItems); err != nil {
				return err
			}
		}

		// 按保留行的冻结优惠重算，新增行不继承优惠，删除行的优惠不迁移。
		finalItems := append(retainedItems, addedItems...)
		discountTotal, memberTotal, rulesTotal, details, derr := summarizeFrozenDiscounts(finalItems)
		if derr != nil {
			return derr
		}
		if memberTotal > math.MaxInt64-discountTotal || rulesTotal > math.MaxInt64-discountTotal-memberTotal {
			return orderenums.Err(orderenums.ErrDiscountFrozen)
		}
		discountAmount := discountTotal + memberTotal + rulesTotal
		if discountAmount > newSubtotal {
			return orderenums.Err(orderenums.ErrDiscountFrozen)
		}
		afterDiscount := newSubtotal - discountAmount

		if e.ShippingTotal > math.MaxInt64-afterDiscount {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		newTotal := afterDiscount + e.ShippingTotal
		if e.TaxTotal > math.MaxInt64-newTotal {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		newTotal += e.TaxTotal
		if newTotal < 0 {
			newTotal = 0
		}
		newBaseTotal := convertCents(newTotal, s.orderBaseRate(e))

		nextStatus := e.Status
		if e.Status == orderStatusReadyToShip && cancelledPlans > 0 && !hasPacked {
			nextStatus = ordermodel.OrderStatusPaid
		}

		patch := map[string]any{
			"subtotal":                  newSubtotal,
			"discount_total":            discountTotal,
			"discount_amount":           discountAmount,
			"membership_discount_total": memberTotal,
			"discount_details":          details,
			"total":                     newTotal,
			"base_total":                newBaseTotal,
			"status":                    nextStatus,
			"update_time":               now,
		}
		if err := ops.patchOrder(ctx, tx, pid, e.ID, patch); err != nil {
			return err
		}

		remark := fmt.Sprintf("编辑商品明细（修改 %d 行，删除 %d 行，新增 %d 行）", len(updates), len(deletedIDs), len(addedItems))
		if cancelledPlans > 0 {
			remark = fmt.Sprintf("%s，作废待发包 %d 个", remark, cancelledPlans)
		}
		if reason != "" {
			remark += "：" + reason
		}
		return ops.createLog(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID: e.ID, FromStatus: e.Status, ToStatus: nextStatus,
			OperatorType: ordermodel.OperatorTypeAdmin, OperatorID: req.OperatorID,
			OperatorName: req.OperatorName, Remark: remark, CreateTime: now,
		})
	})
}

func resolveAdjustUnitPrice(line orderdto.AdjustOrderItemLine, fallback int64) (cents int64, provided bool, err error) {
	if line.UnitPriceCents != nil {
		if *line.UnitPriceCents < 0 {
			return 0, true, orderenums.Err(orderenums.ErrInvalidParam)
		}
		return *line.UnitPriceCents, true, nil
	}
	raw := strings.TrimSpace(line.UnitPrice)
	if raw != "" {
		parsed, perr := orderdto.ParseYuanCents(raw)
		if perr != nil || parsed < 0 {
			return 0, true, orderenums.Err(orderenums.ErrInvalidParam)
		}
		return parsed, true, nil
	}
	if fallback < 0 {
		return 0, false, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return fallback, false, nil
}

func checkedMulInt64(a, b int64) (int64, bool) {
	if a < 0 || b < 0 {
		return 0, false
	}
	if a == 0 || b == 0 {
		return 0, true
	}
	if a > math.MaxInt64/b {
		return 0, false
	}
	return a * b, true
}

func sameSKULines(a, b []ordermodel.SKULine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(strings.TrimSpace(a[i].SKUCode), strings.TrimSpace(b[i].SKUCode)) || a[i].Qty != b[i].Qty {
			return false
		}
	}
	return true
}

func equalAdjustSKULines(a, b []ordermodel.SKULine) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, x := range a {
		m[strings.ToUpper(x.SKUCode)] += x.Qty
	}
	for _, x := range b {
		m[strings.ToUpper(x.SKUCode)] -= x.Qty
	}
	for _, n := range m {
		if n != 0 {
			return false
		}
	}
	return true
}
