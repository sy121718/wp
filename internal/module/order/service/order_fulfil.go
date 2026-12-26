package orderservice

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
)

const orderStatusReadyToShip = ordermodel.OrderStatusReadyToShip

const orderStatusPartialShipped = ordermodel.OrderStatusPartialShipped

const orderStatusReshipping = ordermodel.OrderStatusReshipping

// 订单与凭据使用数据库的有符号大整数，件数和包号要能放入 int。
// 空白与非数字沿用未填写语义，超范围数字拒绝整次请求，防止截断后命中其他记录。
func fulfilNumber(raw string, bits int) (uint64, error) {
	n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, bits)
	if errors.Is(err, strconv.ErrRange) {
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if err != nil {
		return 0, nil
	}
	return n, nil
}

// packagePlan 保留包裹首次出现顺序与同包行序，未填件数跳过，未填包号归入第一包。
func packagePlan(form *orderdto.DispatchPackagesForm) ([]orderdto.PackagePlanReq, error) {
	if form == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	packages := make([]orderdto.PackagePlanReq, 0)
	indexes := make(map[int]int)
	for i, item := range form.LineItemID {
		id, err := fulfilNumber(item, 63)
		if err != nil {
			return nil, err
		}
		if id == 0 || i >= len(form.LineQuantity) {
			continue
		}
		quantity, err := fulfilNumber(form.LineQuantity[i], strconv.IntSize-1)
		if err != nil {
			return nil, err
		}
		if quantity == 0 {
			continue
		}
		number := 1
		if i < len(form.LinePackage) {
			pkg, err := fulfilNumber(form.LinePackage[i], strconv.IntSize-1)
			if err != nil {
				return nil, err
			}
			if pkg > 0 {
				number = int(pkg)
			}
		}
		index, ok := indexes[number]
		if !ok {
			index = len(packages)
			indexes[number] = index
			packages = append(packages, orderdto.PackagePlanReq{PackageNo: number})
		}
		packages[index].Lines = append(packages[index].Lines, orderdto.PackagePlanLine{OrderItemID: id, Quantity: int(quantity)})
	}
	return packages, nil
}

func (s *Service) DispatchPackageLines(ctx context.Context, form *orderdto.DispatchPackagesForm, operatorID uint64, operatorName string) error {
	packages, err := packagePlan(form)
	if err != nil {
		return err
	}
	_, err = s.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: form.ProjectID, OrderID: form.OrderID, Packages: packages,
		OperatorID: operatorID, OperatorName: operatorName,
	})
	return err
}

// DispatchPackages 运营分包推单：拆成 1..N 包并建出库单，订单转 ready_to_ship（不扣库存）。
func (s *Service) DispatchPackages(ctx context.Context, req *orderdto.DispatchPackagesReq) (*orderdto.DispatchPackagesResp, error) {
	if req == nil || req.OrderID == 0 || len(req.Packages) == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if s.inventory == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	now := time.Now()
	if err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.orders.LockByIDTx(ctx, tx, pid, req.OrderID)
		if lerr != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		if e.Status != ordermodel.OrderStatusPaid && e.Status != orderStatusReadyToShip &&
			e.Status != orderStatusPartialShipped && e.Status != orderStatusReshipping {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		items, ierr := s.items.ListByOrderIDTx(ctx, tx, e.ID)
		if ierr != nil {
			return ierr
		}
		byItem := make(map[uint64]*ordermodel.OrderItemEntity, len(items))
		for _, it := range items {
			byItem[it.ID] = it
		}
		previous, err := s.orders.ListPackagePlansTx(ctx, tx, pid, e.ID)
		if err != nil {
			return err
		}
		progress, err := s.shipmentProgressTx(ctx, tx, pid, e.ID)
		if err != nil {
			return err
		}
		lastNumber := 0
		for _, plan := range previous {
			lastNumber = max(lastNumber, plan.PackageNo)
		}
		planned := make([]*ordermodel.PackagePlanEntity, 0, len(req.Packages))
		planItems := make([]*ordermodel.PackagePlanItemEntity, 0)
		for i, p := range req.Packages {
			planID := uuid.NewString()
			plan := &ordermodel.PackagePlanEntity{
				ID: planID, ProjectID: pid, OrderID: e.ID,
				PackageNo: lastNumber + i + 1, Sort: len(previous) + i, Status: "planned",
				OutboundSourceRef: fmt.Sprintf("%s/P%d", e.OrderNo, lastNumber+i+1),
				CreateTime:        now, UpdateTime: now,
			}
			planned = append(planned, plan)
			lines := make([]inventorycontract.OutboundLine, 0, len(p.Lines))
			for _, l := range p.Lines {
				it := byItem[l.OrderItemID]
				if it == nil || l.Quantity <= 0 || l.Quantity > it.Quantity-progress.allocated[l.OrderItemID] {
					return orderenums.Err(orderenums.ErrInvalidParam)
				}
				progress.allocated[l.OrderItemID] += l.Quantity
				planItems = append(planItems, &ordermodel.PackagePlanItemEntity{
					ID: uuid.NewString(), ProjectID: pid, PackagePlanID: planID,
					OrderItemID: l.OrderItemID, Quantity: l.Quantity, CreateTime: now,
				})
				// 按订单行冻结的 SKU 构成展开：多 SKU 变体 / 套装必须逐 SKU 出库，不能只发父 SKU。
				lines = append(lines, skuLinesToOutbound(it, l.Quantity)...)
			}
			// 为每包经仓库契约建出库单（不扣库存，仓库发包时才扣）。
			if _, berr := s.inventory.CreateOutboundTx(ctx, tx, &inventorycontract.OutboundDraft{
				ProjectID: pid, SourceRef: plan.OutboundSourceRef, ReservationRef: e.OrderNo,
				ReceiverName: e.ShipName, ReceiverPhone: e.ShipPhone, ReceiverCountry: e.ShipCountry,
				ReceiverProvince: e.ShipProvince, ReceiverCity: e.ShipCity, ReceiverDistrict: e.ShipDistrict,
				ReceiverAddress: e.ShipAddress, ReceiverZip: e.ShipZip,
				Currency: e.Currency, Remark: req.Remark,
				OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName,
				Lines: lines,
			}); berr != nil {
				return berr
			}
		}
		if cerr := s.orders.CreatePackagePlansTx(ctx, tx, planned, planItems); cerr != nil {
			return cerr
		}
		next := orderStatusReadyToShip
		if e.Status == orderStatusPartialShipped || e.Status == orderStatusReshipping {
			next = e.Status
		}
		fields := map[string]any{
			"status": next, "update_time": now,
		}
		if uerr := s.orders.UpdateFieldsTx(ctx, tx, pid, e.ID, fields); uerr != nil {
			return uerr
		}
		return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID: e.ID, FromStatus: e.Status, ToStatus: next,
			OperatorType: ordermodel.OperatorTypeAdmin, OperatorID: req.OperatorID,
			OperatorName: req.OperatorName, Remark: "分包推单 " + strings.TrimSpace(req.Remark), CreateTime: now,
		})
	}); err != nil {
		return nil, err
	}
	s.notifyOrderStatusMail(ctx, pid, req.OrderID, orderStatusReadyToShip)
	return &orderdto.DispatchPackagesResp{OrderID: req.OrderID, Status: orderStatusReadyToShip, PackageCount: len(req.Packages)}, nil
}

// SyncFulfillment 仓库发包后订单侧刷新履约进度（按出库单 source_ref 回读已发包）→ partial_shipped / shipped。
func (s *Service) SyncFulfillment(ctx context.Context, projectID string, orderID uint64) error {
	if s.inventory == nil {
		return nil
	}
	var transitionedTo string
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.orders.LockByIDTx(ctx, tx, projectID, orderID)
		if lerr != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.FrozenAt != nil || e.Status == ordermodel.OrderStatusCompleted || e.Status == ordermodel.OrderStatusCancelled || e.Status == ordermodel.OrderStatusRefunded {
			return nil
		}
		plans, perr := s.orders.ListPackagePlansTx(ctx, tx, projectID, orderID)
		if perr != nil {
			return perr
		}
		if len(plans) == 0 {
			return nil
		}
		refs := make([]string, 0, len(plans))
		for _, p := range plans {
			if p.Status == "cancelled" || p.OutboundSourceRef == "" {
				continue
			}
			refs = append(refs, p.OutboundSourceRef)
		}
		factsByRef, ferr := s.inventory.OutboundFactsByRefsTx(ctx, tx, projectID, refs)
		if ferr != nil {
			return ferr
		}
		shipped, total := 0, 0
		for _, p := range plans {
			if p.Status == "cancelled" {
				continue
			}
			total++
			facts := factsByRef[p.OutboundSourceRef]
			if facts != nil {
				shipped++
				// 回填包裹运单号 / 承运商，并置已打包。
				if uerr := s.orders.UpdatePackagePlanShipmentTx(ctx, tx, projectID, p.ID,
					"packed", facts.CarrierName, facts.TrackingNo); uerr != nil {
					return uerr
				}
			}
		}
		next := e.Status
		switch {
		case shipped == 0:
			next = orderStatusReadyToShip
		case shipped == total:
			complete, err := s.allItemsAllocatedTx(ctx, tx, e)
			if err != nil {
				return err
			}
			next = orderStatusPartialShipped
			if complete {
				next = ordermodel.OrderStatusShipped
			}
		default:
			next = orderStatusPartialShipped
		}
		if next == e.Status {
			return nil
		}
		now := time.Now().UTC()
		fields := map[string]any{
			"status": next, "update_time": now,
		}
		if next == ordermodel.OrderStatusShipped {
			fields["shipped_at"] = now
		}
		if uerr := s.orders.UpdateFieldsTx(ctx, tx, projectID, e.ID, fields); uerr != nil {
			return uerr
		}
		if cerr := s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID: e.ID, FromStatus: e.Status, ToStatus: next,
			OperatorType: ordermodel.OperatorTypeSystem, CreateTime: time.Now(),
		}); cerr != nil {
			return cerr
		}
		transitionedTo = next
		return nil
	})
	if err != nil {
		return err
	}
	if transitionedTo == ordermodel.OrderStatusShipped || transitionedTo == orderStatusPartialShipped {
		s.notifyOrderStatusMail(ctx, projectID, orderID, transitionedTo)
	}
	return nil
}

// OutboundShipped 是仓库发包回执（inventorycontract.OutboundShippedListener）：
// source_ref 形如 <order_no>/P<n>；据订单号定位订单并推进履约。未找到订单时静默（非本次订单）。
func (s *Service) OutboundShipped(ctx context.Context, projectID, sourceRef string) error {
	orderNo := strings.TrimSpace(sourceRef)
	if i := strings.Index(orderNo, "/"); i >= 0 {
		orderNo = orderNo[:i]
	}
	if orderNo == "" {
		return nil
	}
	e, gerr := s.orders.GetByNo(ctx, projectID, orderNo)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil
		}
		return gerr
	}
	if e == nil || e.ID == 0 {
		return nil
	}
	return s.SyncFulfillment(ctx, projectID, e.ID)
}

// RefundNoReturn 退款不退货：金额 + 必填原因，记 order_fees(refund) 并追加备注，不动库存。
func (s *Service) RefundNoReturn(ctx context.Context, req *orderdto.RefundNoReturnReq) error {
	if req == nil || req.OrderID == 0 || strings.TrimSpace(req.Reason) == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	amount, ok := money.YuanFloatToCentsChecked(req.Amount)
	if !ok || amount <= 0 {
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
		if e.OriginalRefundRef != "" {
			return orderenums.Err(orderenums.ErrOriginalRefundPending)
		}
		if e.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		switch e.Status {
		case ordermodel.OrderStatusPending, ordermodel.OrderStatusCancelled, ordermodel.OrderStatusRefunded, ordermodel.OrderStatusFailed:
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		currency := orFallback(e.Currency, "CNY")
		if err := s.checkRefundLimitTx(ctx, tx, e, amount); err != nil {
			return err
		}
		if ferr := s.orders.InsertFeeTx(ctx, tx, &ordermodel.FeeEntity{
			ID: uuid.NewString(), ProjectID: pid, OrderID: e.ID, Kind: "refund",
			Currency: currency, Amount: amount, BaseAmount: convertCents(amount, s.orderBaseRate(e)),
			Reason: req.Reason, OperatorID: operatorIDText(req.OperatorID), OperatorName: req.OperatorName,
			CreateTime: now,
		}); ferr != nil {
			return ferr
		}
		remark := "退款（不退货）：" + req.Reason
		return s.orders.UpdateFieldsTx(ctx, tx, pid, e.ID, map[string]any{
			"remark": orAppendRemark(e.Remark, remark), "update_time": now,
		})
	})
}

func replacementVouchers(values []string) ([]int64, error) {
	var ids []int64
	for _, value := range values {
		for part := range strings.SplitSeq(value, ",") {
			id, err := fulfilNumber(part, 63)
			if err != nil {
				return nil, err
			}
			if id > 0 {
				ids = append(ids, int64(id))
			}
		}
	}
	return ids, nil
}

// ReplaceOrderItem 凭证换品：释放旧预占、预占新品、保留原购记录（追加）。
func (s *Service) ReplaceOrderItem(ctx context.Context, form *orderdto.ReplaceItemForm, operatorID uint64, operatorName string) error {
	if form == nil || form.OrderID == 0 || form.OrderItemID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := *form
	req.Reason = strings.TrimSpace(req.Reason)
	attachments, err := replacementVouchers(req.VoucherIDs)
	if err != nil {
		return err
	}
	if len(attachments) == 0 || req.Reason == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return err
	}
	if req.Quantity <= 0 {
		req.Quantity = 1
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
		switch e.Status {
		case ordermodel.OrderStatusPaid, orderStatusReadyToShip:
		default:
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		items, ierr := s.items.ListByOrderIDTx(ctx, tx, e.ID)
		if ierr != nil {
			return ierr
		}
		var old *ordermodel.OrderItemEntity
		for _, it := range items {
			if it.ID == req.OrderItemID {
				old = it
				break
			}
		}
		if old == nil {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		// 已分配分包或已发货的订单行禁止整行换品，避免与出库/预占账本失配。
		progress, perr := s.shipmentProgressTx(ctx, tx, pid, e.ID)
		if perr != nil {
			return perr
		}
		if progress.allocated[old.ID] > 0 || progress.shipped[old.ID] > 0 {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		newCode := strings.ToUpper(strings.TrimSpace(req.NewSKUCode))
		newVariantID := strings.TrimSpace(req.NewVariantID)
		newProductID := strings.TrimSpace(req.NewProductID)
		// 换品直接改写整行 SKU 与预占：必须提供完整新商品/变体/SKU 且数量与原行一致，防止部分换品破坏预占账。
		if newCode == "" || newVariantID == "" || newProductID == "" || req.Quantity != old.Quantity {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		// 校验新变体快照并按组合商品 SKU 构成展开预占与订单行快照。
		newSKULines := []ordermodel.SKULine{{SKUCode: newCode, Qty: 1}}
		if s.product != nil {
			snaps, serr := s.product.VariantSnapshots(ctx, []string{newVariantID}, pid)
			if serr != nil {
				return serr
			}
			if len(snaps) == 0 || snaps[0] == nil {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			sn := snaps[0]
			if sn.ProductID != "" && sn.ProductID != newProductID {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			if sn.SKU != "" && !strings.EqualFold(sn.SKU, newCode) {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			if len(sn.SKULines) > 0 {
				expanded := make([]ordermodel.SKULine, 0, len(sn.SKULines))
				for _, l := range sn.SKULines {
					if strings.TrimSpace(l.SKUCode) == "" || l.Qty <= 0 {
						continue
					}
					expanded = append(expanded, ordermodel.SKULine{SKUCode: strings.ToUpper(strings.TrimSpace(l.SKUCode)), Qty: l.Qty})
				}
				if len(expanded) > 0 {
					newSKULines = expanded
				}
			}
		}
		// 释放旧预占（按旧 SKU 构成，必须带 VariantID）。
		oldReserveLines := make([]inventorycontract.ReserveStockLine, 0)
		for _, l := range ordermodel.DecodeSKULines(old.SKULines) {
			oldReserveLines = append(oldReserveLines, inventorycontract.ReserveStockLine{
				ProductID: old.ProductID, VariantID: old.VariantID,
				SKUCode: l.SKUCode, Quantity: l.Qty * req.Quantity,
			})
		}
		if s.inventory != nil && len(oldReserveLines) > 0 {
			if rerr := s.inventory.ReleaseStockTx(ctx, tx, &inventorycontract.ReserveStockReq{
				ProjectID: pid, SourceType: "order", SourceRef: e.OrderNo,
				Remark: "换品释放旧预占", Lines: oldReserveLines,
			}); rerr != nil {
				return rerr
			}
		}
		// 预占新品（按展开后的 SKU 构成逐行预占）。
		newReserveLines := make([]inventorycontract.ReserveStockLine, 0, len(newSKULines))
		for _, l := range newSKULines {
			newReserveLines = append(newReserveLines, inventorycontract.ReserveStockLine{
				ProductID: newProductID, VariantID: newVariantID,
				SKUCode: l.SKUCode, Quantity: l.Qty * req.Quantity,
			})
		}
		if s.inventory != nil {
			if rerr := s.inventory.ReserveStockTx(ctx, tx, &inventorycontract.ReserveStockReq{
				ProjectID: pid, SourceType: "order", SourceRef: e.OrderNo,
				Remark: "换品预占新品", Lines: newReserveLines,
			}); rerr != nil {
				return rerr
			}
		}
		// 保留原购记录（追加，不可改删）。
		if rerr := s.orders.InsertItemReplacementTx(ctx, tx, &ordermodel.ItemReplacementEntity{
			ID: uuid.NewString(), ProjectID: pid, OrderID: e.ID, OrderItemID: uint64Ptr(old.ID),
			OldProductID: stringPtr(old.ProductID), OldVariantID: stringPtr(old.VariantID), OldSKUCode: old.SKU,
			NewProductID: newProductID, NewVariantID: newVariantID, NewSKUCode: newCode,
			Quantity: req.Quantity, Reason: req.Reason,
			VoucherAttachmentIDs: attachmentJSON(attachments),
			OperatorID:           operatorIDText(operatorID), OperatorName: operatorName, CreateTime: now,
		}); rerr != nil {
			return rerr
		}
		// 同步当前展示与分包使用的 SKU 构成（原购历史留在 item_replacements 不可删）。
		updateFields := map[string]any{
			"sku": newCode, "variant_id": newVariantID, "product_id": newProductID,
			"sku_lines": ordermodel.EncodeSKULines(newSKULines),
		}
		return s.items.UpdateFieldsTx(ctx, tx, old.ID, updateFields)
	})
}

func operatorIDText(id uint64) string {
	if id == 0 {
		return ""
	}
	return fmt.Sprintf("%d", id)
}

func orFallback(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func orAppendRemark(base, extra string) string {
	if strings.TrimSpace(base) == "" {
		return extra
	}
	return base + "；" + extra
}

func attachmentJSON(ids []int64) json.RawMessage {
	if len(ids) == 0 {
		return json.RawMessage("[]")
	}
	if b, err := json.Marshal(ids); err == nil {
		return b
	}
	return json.RawMessage("[]")
}

// skuLinesToOutbound 把订单行冻结的 SKU 构成（sku_code × qty）按行数量展开成出库明细。
// 无构成时退回父 SKU 一行（简单商品）。
func skuLinesToOutbound(it *ordermodel.OrderItemEntity, quantity int) []inventorycontract.OutboundLine {
	decoded := ordermodel.DecodeSKULines(it.SKULines)
	if len(decoded) == 0 {
		return []inventorycontract.OutboundLine{{
			ProductName: it.ProductName, VariantLabel: it.VariantLabel, SKUCode: it.SKU, Quantity: quantity,
		}}
	}
	out := make([]inventorycontract.OutboundLine, 0, len(decoded))
	for _, l := range decoded {
		if strings.TrimSpace(l.SKUCode) == "" || l.Qty <= 0 {
			continue
		}
		out = append(out, inventorycontract.OutboundLine{
			ProductName: it.ProductName, VariantLabel: it.VariantLabel,
			SKUCode: l.SKUCode, Quantity: l.Qty * quantity,
		})
	}
	if len(out) == 0 {
		return []inventorycontract.OutboundLine{{
			ProductName: it.ProductName, VariantLabel: it.VariantLabel, SKUCode: it.SKU, Quantity: quantity,
		}}
	}
	return out
}

func uint64Ptr(v uint64) *uint64 { return &v }

func stringPtr(v string) *string { return &v }

func (s *Service) allItemsAllocatedTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity) (bool, error) {
	items, err := s.items.ListByOrderIDTx(ctx, tx, e.ID)
	if err != nil {
		return false, err
	}
	progress, err := s.shipmentProgressTx(ctx, tx, e.ProjectID, e.ID)
	if err != nil {
		return false, err
	}
	for _, item := range items {
		if item.ParentItemID == nil && progress.allocated[item.ID] < item.Quantity {
			return false, nil
		}
	}
	return true, nil
}
