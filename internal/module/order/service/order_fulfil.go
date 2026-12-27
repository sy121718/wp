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
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/database"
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
		if uerr := s.orders.PatchTx(ctx, tx, pid, e.ID, fields); uerr != nil {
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
		if uerr := s.orders.PatchTx(ctx, tx, projectID, e.ID, fields); uerr != nil {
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
		if err := s.checkRefundLimitTx(ctx, tx, e, amount); err != nil {
			return err
		}
		if err := s.recordRefundFeeTx(ctx, tx, e, amount, req.Reason, req.OperatorID, req.OperatorName, now); err != nil {
			return err
		}

		remark := "退款（不退货）：" + req.Reason
		return s.orders.PatchTx(ctx, tx, pid, e.ID, map[string]any{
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

// effectiveItemSKULines 返回订单行实际生效的 SKU 构成；无构成快照时退回父 SKU × 1。
func effectiveItemSKULines(it *ordermodel.OrderItemEntity) []ordermodel.SKULine {
	if it == nil {
		return nil
	}
	if decoded := ordermodel.DecodeSKULines(it.SKULines); len(decoded) > 0 {
		out := make([]ordermodel.SKULine, 0, len(decoded))
		for _, l := range decoded {
			code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
			if code == "" || l.Qty <= 0 {
				continue
			}
			out = append(out, ordermodel.SKULine{SKUCode: code, Qty: l.Qty})
		}
		if len(out) > 0 {
			return out
		}
	}
	if code := strings.ToUpper(strings.TrimSpace(it.SKU)); code != "" {
		return []ordermodel.SKULine{{SKUCode: code, Qty: 1}}
	}
	return nil
}

// snapshotSKULines 从商品变体快照展开默认 SKU 构成。
func snapshotSKULines(sn *productcontract.VariantSnapshot, fallbackSKU string) []ordermodel.SKULine {
	if sn != nil && len(sn.SKULines) > 0 {
		out := make([]ordermodel.SKULine, 0, len(sn.SKULines))
		for _, l := range sn.SKULines {
			code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
			if code == "" || l.Qty <= 0 {
				continue
			}
			out = append(out, ordermodel.SKULine{SKUCode: code, Qty: l.Qty})
		}
		if len(out) > 0 {
			return mergeSKULines(out)
		}
	}
	code := strings.ToUpper(strings.TrimSpace(fallbackSKU))
	if sn != nil && strings.TrimSpace(sn.SKU) != "" {
		code = strings.ToUpper(strings.TrimSpace(sn.SKU))
	}
	if code == "" {
		return nil
	}
	return []ordermodel.SKULine{{SKUCode: code, Qty: 1}}
}

// parseCustomSKULines 解析表单或 JSON 传入的自定义套餐组件构成（保留首次出现顺序并合并重复 SKU）。
func parseCustomSKULines(direct []orderdto.PackageSkuLine, codes, qtys []string) ([]ordermodel.SKULine, bool, error) {
	if len(direct) > 0 {
		raw := make([]ordermodel.SKULine, 0, len(direct))
		for _, l := range direct {
			code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
			if code == "" || l.Qty <= 0 {
				return nil, true, orderenums.Err(orderenums.ErrInvalidParam)
			}
			raw = append(raw, ordermodel.SKULine{SKUCode: code, Qty: l.Qty})
		}
		return mergeSKULines(raw), true, nil
	}
	n := max(len(codes), len(qtys))
	if n == 0 {
		return nil, false, nil
	}
	raw := make([]ordermodel.SKULine, 0, n)
	sawAny := false
	for i := 0; i < n; i++ {
		var codeRaw, qtyRaw string
		if i < len(codes) {
			codeRaw = strings.TrimSpace(codes[i])
		}
		if i < len(qtys) {
			qtyRaw = strings.TrimSpace(qtys[i])
		}
		if codeRaw == "" && qtyRaw == "" {
			continue
		}
		sawAny = true
		if codeRaw == "" || qtyRaw == "" {
			return nil, true, orderenums.Err(orderenums.ErrInvalidParam)
		}
		qty, err := strconv.ParseInt(qtyRaw, 10, 32)
		if err != nil || qty <= 0 {
			return nil, true, orderenums.Err(orderenums.ErrInvalidParam)
		}
		raw = append(raw, ordermodel.SKULine{SKUCode: strings.ToUpper(codeRaw), Qty: int(qty)})
	}
	if !sawAny {
		return nil, false, nil
	}
	return mergeSKULines(raw), true, nil
}

func mergeSKULines(in []ordermodel.SKULine) []ordermodel.SKULine {
	out := make([]ordermodel.SKULine, 0, len(in))
	idxByCode := make(map[string]int, len(in))
	for _, l := range in {
		code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
		if code == "" || l.Qty <= 0 {
			continue
		}
		if idx, ok := idxByCode[code]; ok {
			out[idx].Qty += l.Qty
			continue
		}
		idxByCode[code] = len(out)
		out = append(out, ordermodel.SKULine{SKUCode: code, Qty: l.Qty})
	}
	return out
}

// cancelPendingPackagePlansTx 作废订单尚未发包的待发包裹方案及关联未发出库单，不影响已发包（packed）。
func (s *Service) cancelPendingPackagePlansTx(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity) (cancelled int, hasPacked bool, err error) {
	plans, err := s.orders.ListPackagePlansTx(ctx, tx, e.ProjectID, e.ID)
	if err != nil {
		return 0, false, err
	}
	if len(plans) == 0 {
		return 0, false, nil
	}
	refs := make([]string, 0, len(plans))
	toCancel := make([]*ordermodel.PackagePlanEntity, 0, len(plans))
	for _, p := range plans {
		if p.Status == "cancelled" {
			continue
		}
		if p.Status == "packed" {
			hasPacked = true
			continue
		}
		toCancel = append(toCancel, p)
		if p.OutboundSourceRef != "" {
			refs = append(refs, p.OutboundSourceRef)
		}
	}
	if len(refs) > 0 && s.inventory != nil {
		if err := s.inventory.CancelOutboundDraftsTx(ctx, tx, e.ProjectID, refs); err != nil {
			return 0, hasPacked, err
		}
	}
	for _, p := range toCancel {
		if err := s.orders.UpdatePackagePlanStatusTx(ctx, tx, e.ProjectID, p.ID, "cancelled"); err != nil {
			return 0, hasPacked, err
		}
	}
	return len(toCancel), hasPacked, nil
}

type replaceOrderItemTxOps struct {
	runTx                 func(ctx context.Context, fn func(tx *gorm.DB) error) error
	lockOrder             func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error)
	listItems             func(ctx context.Context, tx *gorm.DB, orderID uint64) ([]*ordermodel.OrderItemEntity, error)
	shipmentProgress      func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64) (shipmentProgress, error)
	cancelPendingPackages func(ctx context.Context, tx *gorm.DB, e *ordermodel.OrderEntity) (int, bool, error)
	releaseStock          func(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error
	reserveStock          func(ctx context.Context, tx *gorm.DB, req *inventorycontract.ReserveStockReq) error
	insertReplacement     func(ctx context.Context, tx *gorm.DB, e *ordermodel.ItemReplacementEntity) error
	updateItemFields      func(ctx context.Context, tx *gorm.DB, id uint64, fields map[string]any) error
	patchOrder            func(ctx context.Context, tx *gorm.DB, projectID string, orderID uint64, fields map[string]any) error
	createLog             func(ctx context.Context, tx *gorm.DB, log *ordermodel.OrderStatusLogEntity) error
}

func (s *Service) defaultReplaceOrderItemTxOps() replaceOrderItemTxOps {
	return replaceOrderItemTxOps{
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
		insertReplacement: s.orders.InsertItemReplacementTx,
		updateItemFields:  s.items.UpdateFieldsTx,
		patchOrder:        s.orders.PatchTx,
		createLog:         s.logs.CreateTx,
	}
}

// ReplaceOrderItem 凭证换品与套餐组件调整：释放旧预占、预占新组件 SKU、自动作废未发待包方案、追加原购记录与状态审计。
func (s *Service) ReplaceOrderItem(ctx context.Context, form *orderdto.ReplaceItemForm, operatorID uint64, operatorName string) error {
	if form == nil || form.OrderID == 0 || form.OrderItemID == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	pid, err := s.resolveOrderProject(ctx, form.OrderID, form.ProjectID)
	if err != nil {
		return err
	}
	return s.replaceOrderItemWithOps(ctx, pid, form, operatorID, operatorName, s.defaultReplaceOrderItemTxOps())
}

func (s *Service) replaceOrderItemWithOps(ctx context.Context, pid string, form *orderdto.ReplaceItemForm,
	operatorID uint64, operatorName string, ops replaceOrderItemTxOps) error {
	if form == nil || form.OrderID == 0 || form.OrderItemID == 0 || strings.TrimSpace(pid) == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := *form
	selections, err := orderSelections(req.Selections, req.SelectionItemIDs, req.SelectionVariantIDs, req.SelectionQuantities)
	if err != nil {
		return err
	}
	if req.AllowCustomComposition && len(selections) > 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	req.Reason = strings.TrimSpace(req.Reason)
	attachments, err := replacementVouchers(req.VoucherIDs)
	if err != nil {
		return err
	}
	if len(attachments) == 0 || req.Reason == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	customLines, hasCustomLines, err := parseCustomSKULines(req.SkuLines, req.SkuLineCodes, req.SkuLineQtys)
	if err != nil {
		return err
	}
	now := time.Now()
	return ops.runTx(ctx, func(tx *gorm.DB) error {
		ctx = database.WithTxCtx(ctx, tx, pid)
		e, lerr := ops.lockOrder(ctx, tx, pid, req.OrderID)
		if lerr != nil || e == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if e.TaxTotal > 0 {
			return orderenums.Err(orderenums.ErrTaxFrozen)
		}
		if e.FrozenAt != nil {
			return orderenums.Err(orderenums.ErrOrderFrozen)
		}
		switch e.Status {
		case ordermodel.OrderStatusPaid, orderStatusReadyToShip, orderStatusPartialShipped:
		default:
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		items, ierr := ops.listItems(ctx, tx, e.ID)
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
		if old == nil || old.IsReship {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		progress, perr := ops.shipmentProgress(ctx, tx, pid, e.ID)
		if perr != nil {
			return perr
		}
		// 已发包/直发出库的订单行禁止整行换品，未发待包方案则同事务自动作废。
		if progress.shipped[old.ID] > 0 {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		qty := req.Quantity
		if qty == 0 {
			qty = old.Quantity
		}
		if qty <= 0 || qty != old.Quantity {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}

		newCode := strings.ToUpper(strings.TrimSpace(req.NewSKUCode))
		newVariantID := strings.TrimSpace(req.NewVariantID)
		newProductID := strings.TrimSpace(req.NewProductID)
		newProductName := old.ProductName
		newVariantLabel := old.VariantLabel
		isBundle := old.IsBundle

		if newVariantID == "" && newCode == "" && newProductID == "" {
			if !hasCustomLines {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			// 仅调整原套餐组件（增删组件 SKU 或修改每套件数），沿用原商品/变体标识。
			newProductID = old.ProductID
			newVariantID = old.VariantID
			newCode = strings.ToUpper(strings.TrimSpace(old.SKU))
		} else if newCode == "" || newVariantID == "" || newProductID == "" {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}

		var snap *productcontract.VariantSnapshot
		frozen := append(json.RawMessage(nil), old.PurchaseSnapshot...)
		if req.AllowCustomComposition {
			if !hasCustomLines {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			if err := s.validateManualComposition(ctx, pid, req.Reason, operatorID, customLines); err != nil {
				return err
			}
			if newVariantID != old.VariantID {
				snaps, err := s.product.VariantSnapshots(ctx, []string{newVariantID}, pid)
				if err != nil {
					return err
				}
				if len(snaps) != 1 || !snaps[0].Enabled {
					return orderenums.Err(orderenums.ErrVariantNotFound)
				}
				snap = snaps[0]
			}
		} else {
			quoted, err := s.product.QuotePurchaseLinesTx(ctx, tx, productcontract.PurchaseScope{ProjectID: pid}, []productcontract.PurchaseLineReq{{VariantID: newVariantID, Quantity: qty, Selections: selections}})
			if err != nil {
				return err
			}
			q := quoted.Lines[0]
			snap = q.Variant
			q.Snapshot.OverrideUnitPrice = &old.UnitPrice
			frozen, err = json.Marshal(q.Snapshot)
			if err != nil {
				return err
			}
		}
		if snap != nil {
			if snap.ProductID != "" && snap.ProductID != newProductID || snap.SKU != "" && !strings.EqualFold(snap.SKU, newCode) {
				return orderenums.Err(orderenums.ErrInvalidParam)
			}
			newProductName, newVariantLabel, isBundle = snap.ProductName, snap.VariantLabel, snap.IsBundle
		}
		newSKULines := effectiveItemSKULines(old)
		if snap != nil {
			newSKULines = snapshotSKULines(snap, snap.SKU)
		}
		if req.AllowCustomComposition {
			var err error
			frozen, err = compositionSnapshot(frozen, newSKULines, customLines, old.UnitPrice, req.Reason, operatorID)
			if err != nil {
				return err
			}
			newSKULines = customLines
		} else if hasCustomLines && !equalAdjustSKULines(customLines, newSKULines) {
			return orderenums.Err(orderenums.ErrActionDenied)
		}

		if len(newSKULines) == 0 {
			return orderenums.Err(orderenums.ErrInvalidParam)
		}
		if len(newSKULines) > 1 {
			isBundle = true
		}

		// 自动作废尚未发包的待发包裹方案及关联未发出库单，不影响已发包。
		cancelledPlans, hasPacked, cerr := ops.cancelPendingPackages(ctx, tx, e)
		if cerr != nil {
			return cerr
		}

		// 释放旧预占（按旧 SKU 构成，兼容无 sku_lines 快照的历史简单商品行）。
		oldLines := effectiveItemSKULines(old)
		oldReserveLines := make([]inventorycontract.ReserveStockLine, 0, len(oldLines))
		for _, l := range oldLines {
			oldReserveLines = append(oldReserveLines, inventorycontract.ReserveStockLine{
				ProductID: old.ProductID, VariantID: old.VariantID,
				SKUCode: l.SKUCode, Quantity: l.Qty * qty,
			})
		}
		if len(oldReserveLines) > 0 {
			if rerr := ops.releaseStock(ctx, tx, &inventorycontract.ReserveStockReq{
				ProjectID: pid, SourceType: "order", SourceRef: e.OrderNo,
				Remark: "换品释放旧预占", Lines: oldReserveLines,
			}); rerr != nil {
				return rerr
			}
		}
		// 预占新品或调整后的套餐组件 SKU；库存不足时返回映射错误并回滚整笔事务。
		newReserveLines := make([]inventorycontract.ReserveStockLine, 0, len(newSKULines))
		for _, l := range newSKULines {
			newReserveLines = append(newReserveLines, inventorycontract.ReserveStockLine{
				ProductID: newProductID, VariantID: newVariantID,
				SKUCode: l.SKUCode, Quantity: l.Qty * qty,
			})
		}
		if rerr := ops.reserveStock(ctx, tx, &inventorycontract.ReserveStockReq{
			ProjectID: pid, SourceType: "order", SourceRef: e.OrderNo,
			Remark: "换品预占新品", Lines: newReserveLines,
		}); rerr != nil {
			return mapStockError(rerr)
		}
		// 保留原购记录（追加，不可改删）。
		if rerr := ops.insertReplacement(ctx, tx, &ordermodel.ItemReplacementEntity{
			ID: uuid.NewString(), ProjectID: pid, OrderID: e.ID, OrderItemID: uint64Ptr(old.ID),
			OldProductID: stringPtr(old.ProductID), OldVariantID: stringPtr(old.VariantID), OldSKUCode: old.SKU,
			NewProductID: newProductID, NewVariantID: newVariantID, NewSKUCode: newCode,
			Quantity: qty, Reason: req.Reason,
			VoucherAttachmentIDs: attachmentJSON(attachments),
			OperatorID:           operatorIDText(operatorID), OperatorName: operatorName, CreateTime: now,
		}); rerr != nil {
			return rerr
		}
		updateFields := map[string]any{
			"sku": newCode, "variant_id": newVariantID, "product_id": newProductID,
			"product_name": newProductName, "variant_label": newVariantLabel,
			"is_bundle": isBundle, "sku_lines": ordermodel.EncodeSKULines(newSKULines), "purchase_snapshot": frozen,
		}
		if uerr := ops.updateItemFields(ctx, tx, old.ID, updateFields); uerr != nil {
			return uerr
		}
		nextStatus := e.Status
		if e.Status == orderStatusReadyToShip && cancelledPlans > 0 && !hasPacked {
			nextStatus = ordermodel.OrderStatusPaid
			if perr := ops.patchOrder(ctx, tx, pid, e.ID, map[string]any{
				"status": nextStatus, "update_time": now,
			}); perr != nil {
				return perr
			}
		}
		logRemark := fmt.Sprintf("凭证换品 %s -> %s：%s", old.SKU, newCode, req.Reason)
		if cancelledPlans > 0 {
			logRemark = fmt.Sprintf("%s（作废待发包 %d 个）", logRemark, cancelledPlans)
		}
		return ops.createLog(ctx, tx, &ordermodel.OrderStatusLogEntity{
			OrderID: e.ID, FromStatus: e.Status, ToStatus: nextStatus,
			OperatorType: ordermodel.OperatorTypeAdmin, OperatorID: operatorID,
			OperatorName: operatorName, Remark: logRemark, CreateTime: now,
		})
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
		// 售后补发行走独立 AS- 出库单，不计入原单分包推单进度。
		if item.ParentItemID == nil && !item.IsReship && progress.allocated[item.ID] < item.Quantity {
			return false, nil
		}
	}
	return true, nil
}
