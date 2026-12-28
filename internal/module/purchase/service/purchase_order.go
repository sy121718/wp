package purchaseservice

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventoryenums "go_wp/internal/module/inventory/enums"
	productcontract "go_wp/internal/module/product/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/bulkids"
)

// 采购订单主流程：创建、编辑、状态动作、列表分页与通用归一。

const (
	maxPurchaseLines = 100

	maxPurchaseCodeLen = 32

	defaultPurchasePageSize = 20
	maxPurchasePageSize     = 200

	reasonCodePurchaseIn   = "purchase_in"
	reasonCodeProductionIn = "production_in"
)

func (s *Service) CreatePurchaseOrder(ctx context.Context, req *purchasedto.CreatePurchaseOrderReq) (res *purchasedto.PurchaseOrderResp, err error) {
	return s.createPurchaseOrder(ctx, req, false)
}

func (s *Service) createPurchaseOrder(ctx context.Context, req *purchasedto.CreatePurchaseOrderReq, dryRun bool) (res *purchasedto.PurchaseOrderResp, err error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	code, err := normalizePurchaseCode(req.Code)
	if err != nil {
		return nil, err
	}
	source, err := s.resolvePurchaseSource(ctx, projectID, req.SourceID)
	if err != nil {
		return nil, err
	}

	wh, err := s.inventory.ResolveWarehouse(ctx, projectID, req.WarehouseID)
	if err != nil {
		return nil, err
	}
	if taken, cerr := s.m.PurchaseCodeExists(ctx, projectID, code, ""); cerr != nil {
		return nil, cerr
	} else if taken {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseCodeTaken)
	}

	orderID := uuid.NewString()

	lines, err := buildPurchaseLines(projectID, orderID, wh.Code, req.Lines)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()

	status := derivePurchaseStatus(lines)
	if req.AsDraft {
		status = purchaseenums.PurchaseStatusDraft
	}
	shippingFee, taxFee, otherFee := feeOrZero(req.ShippingFee), feeOrZero(req.TaxFee), feeOrZero(req.OtherFee)
	snapshot, err := s.GetPurchaseSettings(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		snapshot = &PurchaseSettings{AllocMethod: "qty", MatchTolerancePct: 5}
	}
	if snapshot.AllocMethod == "" {
		snapshot.AllocMethod = "qty"
	}
	orderCurrency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if orderCurrency == "" {
		orderCurrency = strings.ToUpper(strings.TrimSpace(snapshot.DefaultCurrency))
	}
	if orderCurrency == "" {
		orderCurrency = "CNY"
	}
	fxRate, fxID, baseTotal, ferr := s.computeOrderBase(ctx, projectID, orderCurrency, shippingFee, taxFee, otherFee, lines)
	if ferr != nil {
		return nil, ferr
	}
	order := &purchasemodel.PurchaseOrderEntity{
		ID: orderID, ProjectID: projectID, Code: code,
		SourceID: source.ID, WarehouseID: wh.ID,
		Status:    status,
		OrderedAt: now, ExpectedAt: normalizeTime(req.ExpectedAt.TimePtr()),
		Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
		Metadata:    json.Or(req.Metadata, "{}"),
		ShippingFee: shippingFee, TaxFee: taxFee, OtherFee: otherFee,
		// 阶段 C：币种/汇率/付款状态与设置快照（建单时固化，后续改设置不回溯）。
		Currency:                  orderCurrency,
		FXRate:                    fxRate,
		FXRateID:                  fxID,
		BaseTotal:                 baseTotal,
		PaymentStatus:             purchaseenums.PaymentStatusUnpaid,
		PaymentTermDaysSnapshot:   snapshot.DefaultTermDays,
		AllocMethodSnapshot:       snapshot.AllocMethod,
		MatchTolerancePctSnapshot: snapshot.MatchTolerancePct,
		CreatedAt:                 now, UpdatedAt: now,
	}
	if dryRun {
		return s.purchaseOrderResp(ctx, order, lines, source, wh), nil
	}
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.CreatePurchaseOrderTx(ctx, tx, order, lines)
	}); err != nil {
		return nil, err
	}

	return s.purchaseOrderResp(ctx, order, lines, source, wh), nil
}

func (s *Service) UpdatePurchaseOrder(ctx context.Context, req *purchasedto.UpdatePurchaseOrderReq) (res *purchasedto.PurchaseOrderResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	order, err := s.m.GetPurchaseOrder(ctx, req.ID, projectID)
	if err != nil {
		return nil, mapPurchaseOrderNotFound(err)
	}

	projectID = order.ProjectID

	if order.FrozenAt != nil {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseOrderFrozen)
	}
	if prr := assertPurchaseEditable(order.Status); prr != nil {
		return nil, prr
	}
	var resolvedSourceID *string
	if req.SourceID != nil {
		source, serr := s.resolvePurchaseSource(ctx, projectID, *req.SourceID)
		if serr != nil {
			return nil, serr
		}
		sid := source.ID
		resolvedSourceID = &sid
	}
	var resolvedWarehouseID *string
	var resolvedWarehouseCode string
	if req.WarehouseID != nil {
		wh, werr := s.inventory.ResolveWarehouse(ctx, projectID, *req.WarehouseID)
		if werr != nil {
			return nil, werr
		}
		wid := wh.ID
		resolvedWarehouseID = &wid
		resolvedWarehouseCode = wh.Code
	}

	var orderWarehouseCode string
	if req.ReplaceLines {
		if resolvedWarehouseCode != "" {
			orderWarehouseCode = resolvedWarehouseCode
		} else {
			orderWarehouse, werr := s.inventory.ResolveWarehouse(ctx, projectID, order.WarehouseID)
			if werr != nil {
				return nil, werr
			}
			orderWarehouseCode = orderWarehouse.Code
		}
	}

	var lines []*purchasemodel.PurchaseLineEntity
	now := time.Now().UTC()
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {

		locked, lerr := s.m.LockPurchaseOrderTx(ctx, tx, order.ID, projectID)
		if lerr != nil {
			return mapPurchaseOrderNotFound(lerr)
		}
		// 加锁后以最新冻结态与状态复查可编辑性，并直接基于 locked 应用变更，避免锁前旧快照覆盖并发修改。
		if locked.FrozenAt != nil {
			return purchaseenums.Err(purchaseenums.ErrPurchaseOrderFrozen)
		}
		if prr := assertPurchaseEditable(locked.Status); prr != nil {
			return prr
		}
		if resolvedSourceID != nil {
			locked.SourceID = *resolvedSourceID
		}
		if resolvedWarehouseID != nil {
			locked.WarehouseID = *resolvedWarehouseID
		}
		if req.ExpectedAt != nil {
			locked.ExpectedAt = normalizeTime(req.ExpectedAt.TimePtr())
		}
		if req.ClearExpectedAt {
			locked.ExpectedAt = nil
		}
		if req.Remark != nil {
			locked.Remark = strings.TrimSpace(*req.Remark)
		}
		if req.OperatorID != nil {
			locked.OperatorID = strings.TrimSpace(*req.OperatorID)
		}
		if req.Metadata != nil {
			locked.Metadata = json.Or(req.Metadata, "{}")
		}
		if req.ShippingFee != nil {
			locked.ShippingFee = feeOrZero(req.ShippingFee)
		}
		if req.TaxFee != nil {
			locked.TaxFee = feeOrZero(req.TaxFee)
		}
		if req.OtherFee != nil {
			locked.OtherFee = feeOrZero(req.OtherFee)
		}
		current, lerr := s.m.ListPurchaseLinesTx(ctx, tx, locked.ID, projectID)
		if lerr != nil {
			return lerr
		}
		lines = current
		if req.ReplaceLines {
			for _, line := range current {
				if line.ReceivedQuantity > 0 {

					return purchaseenums.Err(purchaseenums.ErrPurchaseLinesLocked)
				}
			}
			replaced, berr := buildPurchaseLines(projectID, locked.ID, orderWarehouseCode, req.Lines)
			if berr != nil {
				return berr
			}
			if rerr := s.m.ReplacePurchaseLinesTx(ctx, tx, locked.ID, projectID, replaced); rerr != nil {
				return rerr
			}
			lines = replaced
		}

		locked.Status = statusAfterDerive(locked.Status, derivePurchaseStatus(lines))
		fxRate, fxID, baseTotal, ferr := s.computeOrderBase(
			ctx, projectID, locked.Currency, locked.ShippingFee, locked.TaxFee, locked.OtherFee, lines)
		if ferr != nil {
			return ferr
		}
		locked.FXRate, locked.FXRateID, locked.BaseTotal = fxRate, fxID, baseTotal
		locked.UpdatedAt = now
		if uerr := s.m.UpdatePurchaseOrderEditTx(ctx, tx, locked); uerr != nil {
			return uerr
		}
		order = locked
		return nil
	}); err != nil {
		return nil, err
	}
	return s.purchaseOrderResp(ctx, order, lines, nil, nil), nil
}

func (s *Service) PlacePurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error) {
	return s.settlePurchaseStatus(ctx, req, purchaseenums.PurchaseStatusOrdered)
}

func (s *Service) MarkPurchaseOrderException(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error) {
	return s.settlePurchaseStatus(ctx, req, purchaseenums.PurchaseStatusException)
}

func (s *Service) ResumePurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error) {
	return s.settlePurchaseStatus(ctx, req, purchaseTargetResume)
}

const purchaseTargetResume = "resume"

func (s *Service) FinishPurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error) {
	return s.settlePurchaseStatus(ctx, req, purchaseenums.PurchaseStatusFinished)
}

func (s *Service) CancelPurchaseOrder(ctx context.Context, req *purchasedto.PurchaseStatusReq) (res *purchasedto.PurchaseOrderResp, err error) {
	return s.settlePurchaseStatus(ctx, req, purchaseenums.PurchaseStatusCancelled)
}

// BulkCancelPurchaseOrders 锁定并核对整批采购单，在一个事务内取消。
func (s *Service) BulkCancelPurchaseOrders(ctx context.Context, req *purchasedto.PurchaseBulkCancelReq) error {
	if req == nil {
		return purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	ids, err := bulkids.Normalize(req.IDs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	for i, id := range ids {
		parsed, err := uuid.Parse(id)
		if err != nil {
			return facing.WithBlockedItems(purchaseenums.Err(purchaseenums.ErrInvalidParam), []facing.BlockedItem{{ID: id, ReasonKey: purchaseenums.ErrInvalidParam}})
		}
		ids[i] = parsed.String()
	}
	sort.Strings(ids)
	ids = slices.Compact(ids)
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		orders := make([]*purchasemodel.PurchaseOrderEntity, 0, len(ids))
		var blocked []facing.BlockedItem
		status := http.StatusNotFound
		for _, id := range ids {
			order, err := s.m.LockPurchaseOrderTx(ctx, tx, id, projectID)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: purchaseenums.ErrPurchaseOrderNotFound})
				continue
			}
			if err != nil {
				return err
			}
			if err := assertPurchaseStatusAction(order, purchaseenums.PurchaseStatusCancelled); err != nil {
				fact, _ := facing.FactOf(err)
				blocked = append(blocked, facing.BlockedItem{ID: id, Name: order.Code, ReasonKey: fact.Key})
				status = http.StatusConflict
				continue
			}
			orders = append(orders, order)
		}
		if len(blocked) != 0 {
			key := "ErrBulkRejected"
			if len(ids) == 1 {
				key = blocked[0].ReasonKey
			}
			return facing.WithBlockedItems(facing.WithStatus(facing.New(key), status), blocked)
		}
		remark, now := strings.TrimSpace(req.Remark), time.Now().UTC()
		for _, order := range orders {
			applyPurchaseStatus(order, purchaseenums.PurchaseStatusCancelled, remark, now)
			if err := s.m.UpdatePurchaseOrderTx(ctx, tx, order); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) settlePurchaseStatus(ctx context.Context, req *purchasedto.PurchaseStatusReq,
	target string) (res *purchasedto.PurchaseOrderResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	remark := strings.TrimSpace(req.Remark)
	now := time.Now().UTC()
	var order *purchasemodel.PurchaseOrderEntity
	var lines []*purchasemodel.PurchaseLineEntity
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		locked, lerr := s.m.LockPurchaseOrderTx(ctx, tx, strings.TrimSpace(req.ID), projectID)
		if lerr != nil {
			return mapPurchaseOrderNotFound(lerr)
		}
		// 阶段 C：收齐即自动完结并冻结。对已冻结的单，只有「再次结案」按幂等成功处理，
		// 其余状态动作一律拒绝（录错走更正，质量退回走采购退货）。
		if locked.FrozenAt != nil && target == purchaseenums.PurchaseStatusFinished && locked.Status == purchaseenums.PurchaseStatusReceived {
			order = locked
			if list, qerr := s.m.ListPurchaseLinesTx(ctx, tx, locked.ID, projectID); qerr == nil {
				lines = list
			}
			return nil
		}
		if perr := assertPurchaseStatusAction(locked, target); perr != nil {
			return perr
		}
		list, qerr := s.m.ListPurchaseLinesTx(ctx, tx, locked.ID, projectID)
		if qerr != nil {
			return qerr
		}
		next := target
		if target == purchaseTargetResume {

			next = derivePurchaseStatus(list)
		}

		applyPurchaseStatus(locked, next, remark, now)
		if uerr := s.m.UpdatePurchaseOrderTx(ctx, tx, locked); uerr != nil {
			return uerr
		}
		// 完结即冻结：finished 是终态，落冻结列后只能走更正（不提供解冻/反完结）。
		if next == purchaseenums.PurchaseStatusFinished {
			if ferr := s.m.FreezePurchaseOrderTx(ctx, tx, locked.ID, projectID, now); ferr != nil {
				return ferr
			}
			locked.FrozenAt = &now
		}
		order = locked
		lines = list
		return nil
	}); err != nil {
		return nil, err
	}
	return s.purchaseOrderResp(ctx, order, lines, nil, nil), nil
}

func assertPurchaseStatusAction(order *purchasemodel.PurchaseOrderEntity, target string) error {
	if order.FrozenAt != nil {
		return purchaseenums.Err(purchaseenums.ErrPurchaseOrderFrozen)
	}
	return assertPurchaseTransition(order.Status, target)
}

func applyPurchaseStatus(order *purchasemodel.PurchaseOrderEntity, status, remark string, now time.Time) {
	if remark != "" {
		order.Remark = orJoinRemark(order.Remark, remark)
	}
	order.Status = status
	order.UpdatedAt = now
}

func assertPurchaseEditable(current string) error {
	switch current {
	case purchaseenums.PurchaseStatusFinished, purchaseenums.PurchaseStatusCancelled:
		return purchaseenums.Err(purchaseenums.ErrPurchaseStatusInvalid)
	}
	return nil
}

func assertPurchaseTransition(current, target string) error {
	switch target {
	case purchaseenums.PurchaseStatusOrdered:
		if current == purchaseenums.PurchaseStatusDraft {
			return nil
		}
		return purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotPlaceable)
	case purchaseenums.PurchaseStatusException:
		if isStatusIn(current, purchaseenums.PurchaseStatusOrdered,
			purchaseenums.PurchaseStatusPartial, purchaseenums.PurchaseStatusReceived) {
			return nil
		}
		return purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotExceptionable)
	case purchaseTargetResume:
		if current == purchaseenums.PurchaseStatusException {
			return nil
		}
		return purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotResumable)
	case purchaseenums.PurchaseStatusFinished:
		if isStatusIn(current, purchaseenums.PurchaseStatusReceived, purchaseenums.PurchaseStatusPartial) {
			return nil
		}
		return purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotFinishable)
	case purchaseenums.PurchaseStatusCancelled:
		if isStatusIn(current, purchaseenums.PurchaseStatusDraft, purchaseenums.PurchaseStatusOrdered,
			purchaseenums.PurchaseStatusPartial, purchaseenums.PurchaseStatusException) {
			return nil
		}
		return purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotCancelable)
	}
	return purchaseenums.Err(purchaseenums.ErrPurchaseStatusInvalid)
}

func isStatusIn(current string, candidates ...string) bool {
	for _, c := range candidates {
		if current == c {
			return true
		}
	}
	return false
}

func orJoinRemark(existing, extra string) string {
	if strings.TrimSpace(existing) == "" {
		return extra
	}
	return existing + "；" + extra
}

// GetPurchaseOrder 读取指定工程的采购单及其行项目。
func (s *Service) GetPurchaseOrder(ctx context.Context, req *purchasedto.GetPurchaseOrderReq) (*purchasedto.PurchaseOrderResp, error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	order, lines, err := s.purchaseOrderWithLines(ctx, req.ProjectID, req.ID)
	if err != nil {
		return nil, err
	}
	return s.purchaseOrderResp(ctx, order, lines, nil, nil), nil
}

func (s *Service) purchaseOrderWithLines(ctx context.Context, projectID, orderID string) (*purchasemodel.PurchaseOrderEntity, []*purchasemodel.PurchaseLineEntity, error) {
	if strings.TrimSpace(orderID) == "" {
		return nil, nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	order, err := s.m.GetPurchaseOrder(ctx, orderID, pid)
	if err != nil {
		return nil, nil, mapPurchaseOrderNotFound(err)
	}
	lines, err := s.m.ListPurchaseLines(ctx, order.ID, pid)
	return order, lines, err
}

func (s *Service) ListPurchaseOrders(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (list []*purchasedto.PurchaseOrderResp, err error) {
	filter, page, size, err := s.purchaseOrderFilter(ctx, req)
	if err != nil {
		return nil, err
	}
	return s.purchaseOrderRows(ctx, filter, page, size)
}

func (s *Service) purchaseOrderRows(ctx context.Context, filter purchasemodel.PurchaseOrderFilter, page, size int) (list []*purchasedto.PurchaseOrderResp, err error) {
	rows, err := s.m.ListPurchaseOrderRows(ctx, filter, size, pagination.PageOffset(page, size))
	if err != nil {
		return nil, err
	}
	orderIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		orderIDs = append(orderIDs, r.ID)
	}

	allLines, err := s.m.ListPurchaseLinesByOrders(ctx, orderIDs, filter.ProjectID)
	if err != nil {
		return nil, err
	}
	byOrder := make(map[string][]*purchasemodel.PurchaseLineEntity, len(orderIDs))
	for _, line := range allLines {
		byOrder[line.OrderID] = append(byOrder[line.OrderID], line)
	}

	names := s.warehouseNames(ctx, filter.ProjectID)
	list = make([]*purchasedto.PurchaseOrderResp, 0, len(rows))
	for _, r := range rows {
		lines := byOrder[r.ID]
		resp := purchaseOrderRespFromRow(r)
		resp.WarehouseName = names[r.WarehouseID]
		resp.Lines = toPurchaseLineResps(lines)
		list = append(list, resp)
	}
	return list, nil
}

func (s *Service) CountPurchaseOrders(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (n int64, err error) {
	filter, _, _, err := s.purchaseOrderFilter(ctx, req)
	if err != nil {
		return 0, err
	}
	return s.m.CountPurchaseOrders(ctx, filter)
}

func (s *Service) ListPurchaseOrdersPage(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (*purchasedto.PurchaseOrderPageResp, error) {
	if req != nil && req.Size <= 0 {
		copyReq := *req
		copyReq.Size = 100
		req = &copyReq
	}
	filter, page, size, err := s.purchaseOrderFilter(ctx, req)
	if err != nil {
		return nil, err
	}
	total, err := s.m.CountPurchaseOrders(ctx, filter)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, page, size)
	result := &purchasedto.PurchaseOrderPageResp{
		Pagination: pg, List: []*purchasedto.PurchaseOrderResp{}, Total: total, Page: pg.Page, Limit: size,
		FilterStatuses: filter.Statuses, FilterSources: filter.SourceIDs, FilterKeyword: filter.Keyword,
	}
	if total > 0 {
		result.List, err = s.purchaseOrderRows(ctx, filter, pg.Page, size)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Service) purchaseOrderFilter(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (filter purchasemodel.PurchaseOrderFilter, page, size int, err error) {
	if req == nil {
		return filter, page, size, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	statuses, serr := normalizePurchaseStatusFilters(req.Status, req.Statuses)
	if serr != nil {
		return filter, page, size, serr
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return filter, page, size, perr
	}
	sourceIDs := utils.MergeTrimmed(req.SourceID, req.SourceIDs)
	filter = purchasemodel.PurchaseOrderFilter{
		ProjectID: projectID, Statuses: statuses,
		SourceIDs: sourceIDs, Keyword: strings.TrimSpace(req.Keyword),
		IDs: req.IDs,
	}
	if len(statuses) == 1 {
		filter.Status = statuses[0]
	}
	if len(sourceIDs) == 1 {
		filter.SourceID = sourceIDs[0]
	}
	page, size = purchasePageArgs(req.Page, req.Size)
	return filter, page, size, nil
}

func buildPurchaseLines(projectID, orderID, warehouseCode string, rows []purchasedto.PurchaseLineReq) (lines []*purchasemodel.PurchaseLineEntity, err error) {
	if len(rows) == 0 {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseLinesRequired)
	}
	if len(rows) > maxPurchaseLines {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseLinesTooMany)
	}
	now := time.Now().UTC()
	seen := make(map[string]bool, len(rows))
	lines = make([]*purchasemodel.PurchaseLineEntity, 0, len(rows))
	for i, row := range rows {
		// 阶段 C 起采购行只认 SKU 编码，变体/商品只是可选线索；先剥仓前缀归一再判重。
		if strings.TrimSpace(row.SKUCode) == "" {
			// 给了变体却没给 SKU：这是「缺仓库侧 SKU 编码」，比「行缺失」更精确。
			if strings.TrimSpace(row.VariantID) != "" {
				return nil, inventoryenums.Err(inventoryenums.ErrStockSKURequired)
			}
			return nil, purchaseenums.Err(purchaseenums.ErrPurchaseLineRequired)
		}
		skuCode, serr := normalizeStockSKU(row.SKUCode, warehouseCode)
		if serr != nil {
			return nil, serr
		}
		if seen[skuCode] {
			return nil, purchaseenums.Err(purchaseenums.ErrPurchaseLineDuplicate)
		}
		seen[skuCode] = true
		if row.Quantity <= 0 {
			return nil, purchaseenums.Err(purchaseenums.ErrPurchaseQuantityInvalid)
		}
		if row.UnitPrice <= 0 {
			return nil, purchaseenums.Err(purchaseenums.ErrPurchasePriceInvalid)
		}
		sortValue := row.Sort
		if sortValue == 0 {
			sortValue = i
		}
		lines = append(lines, &purchasemodel.PurchaseLineEntity{
			ID: uuid.NewString(), OrderID: orderID, ProjectID: projectID,
			SKUCode:  skuCode,
			Quantity: row.Quantity, ReceivedQuantity: 0, UnitPrice: row.UnitPrice,
			Sort: sortValue, Remark: strings.TrimSpace(row.Remark),
			Metadata: json.Or(nil, "{}"), CreatedAt: now, UpdatedAt: now,
		})
	}
	return lines, nil
}

func derivePurchaseStatus(lines []*purchasemodel.PurchaseLineEntity) (status string) {
	if len(lines) == 0 {
		return purchaseenums.PurchaseStatusOrdered
	}
	receivedAll := true
	receivedAny := false
	for _, line := range lines {
		if line.ReceivedQuantity >= line.Quantity {
			receivedAny = true
			continue
		}
		receivedAll = false
		if line.ReceivedQuantity > 0 {
			receivedAny = true
		}
	}
	switch {
	case receivedAll:
		return purchaseenums.PurchaseStatusReceived
	case receivedAny:
		return purchaseenums.PurchaseStatusPartial
	default:
		return purchaseenums.PurchaseStatusOrdered
	}
}

func statusAfterDerive(current, derived string) string {
	for _, s := range purchaseenums.PurchaseDerivedStatuses {
		if current == s {
			return derived
		}
	}
	return current
}

func (s *Service) resolvePurchaseSource(ctx context.Context, projectID, sourceID string) (e *purchasemodel.SourceEntity, err error) {
	id := strings.TrimSpace(sourceID)
	if id == "" {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseSourceRequired)
	}
	e, err = s.m.GetSource(ctx, id, projectID)
	if err != nil {
		return nil, mapSourceNotFound(err)
	}
	if e.ProjectID != projectID {
		return nil, purchaseenums.Err(purchaseenums.ErrSourceNotFound)
	}
	if e.Status != purchaseenums.SourceStatusActive {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseSourceDisabled)
	}
	return e, nil
}

func (s *Service) purchaseOrderResp(ctx context.Context, e *purchasemodel.PurchaseOrderEntity,
	lines []*purchasemodel.PurchaseLineEntity, source *purchasemodel.SourceEntity,
	wh *productcontract.WarehouseRef) *purchasedto.PurchaseOrderResp {
	if source == nil {
		if got, err := s.m.GetSource(ctx, e.SourceID, e.ProjectID); err == nil {
			source = got
		}
	}
	if wh == nil {
		if got, err := s.inventory.ResolveWarehouse(ctx, e.ProjectID, e.WarehouseID); err == nil {
			wh = got
		}
	}
	resp := &purchasedto.PurchaseOrderResp{
		ID: e.ID, ProjectID: e.ProjectID, Code: e.Code,
		CanReceipt: e.FrozenAt == nil && purchaseenums.IsReceivableStatus(e.Status),
		SourceID:   e.SourceID, WarehouseID: e.WarehouseID,
		Status: e.Status, OrderedAt: utils.NewJSONTime(e.OrderedAt), ExpectedAt: utils.NewJSONTimePtr(e.ExpectedAt),
		Remark: e.Remark, OperatorID: e.OperatorID,
		ShippingFee: e.ShippingFee, TaxFee: e.TaxFee, OtherFee: e.OtherFee,
		Frozen: e.FrozenAt != nil,
		Lines:  toPurchaseLineResps(lines), CreatedAt: utils.NewJSONTime(e.CreatedAt), UpdatedAt: utils.NewJSONTime(e.UpdatedAt),
	}
	if source != nil {
		resp.SourceName, resp.SourceType = source.Name, source.Type
	}
	if wh != nil {
		resp.WarehouseName = wh.Name
	}
	fillPurchaseQuantities(resp, lines)
	return resp
}

func fillPurchaseQuantities(resp *purchasedto.PurchaseOrderResp, lines []*purchasemodel.PurchaseLineEntity) {
	resp.TotalQuantity, resp.ReceivedQuantity = sumPurchaseLines(lines)
	resp.OutstandingQuantity = resp.TotalQuantity - resp.ReceivedQuantity
	if resp.TotalQuantity > 0 {
		resp.ProgressPercent = resp.ReceivedQuantity * 100 / resp.TotalQuantity
	}
}

func purchaseOrderRespFromRow(row *purchasemodel.PurchaseOrderRow) *purchasedto.PurchaseOrderResp {
	resp := &purchasedto.PurchaseOrderResp{
		ID: row.ID, ProjectID: row.ProjectID, Code: row.Code,
		Frozen: row.FrozenAt != nil, CanReceipt: row.FrozenAt == nil && purchaseenums.IsReceivableStatus(row.Status),
		SourceID: row.SourceID, SourceName: row.SourceName, SourceType: row.SourceType,
		WarehouseID: row.WarehouseID, WarehouseName: row.WarehouseName,
		Status: row.Status, OrderedAt: utils.NewJSONTime(row.OrderedAt), ExpectedAt: utils.NewJSONTimePtr(row.ExpectedAt),
		Remark: row.Remark, OperatorID: row.OperatorID,
		TotalQuantity: row.TotalQuantity, ReceivedQuantity: row.ReceivedQuantity,
		CreatedAt: utils.NewJSONTime(row.CreatedAt), UpdatedAt: utils.NewJSONTime(row.UpdatedAt),
	}
	resp.OutstandingQuantity = row.TotalQuantity - row.ReceivedQuantity
	if row.TotalQuantity > 0 {
		resp.ProgressPercent = row.ReceivedQuantity * 100 / row.TotalQuantity
	}
	return resp
}

func toPurchaseLineResps(lines []*purchasemodel.PurchaseLineEntity) []*purchasedto.PurchaseLineResp {
	out := make([]*purchasedto.PurchaseLineResp, 0, len(lines))
	for _, line := range lines {
		out = append(out, &purchasedto.PurchaseLineResp{
			ID: line.ID, SKUCode: line.SKUCode, Quantity: line.Quantity,
			ReceivedQuantity:    line.ReceivedQuantity,
			OutstandingQuantity: line.Quantity - line.ReceivedQuantity,
			UnitPrice:           line.UnitPrice, Sort: line.Sort, Remark: line.Remark,
		})
	}
	return out
}

func sumPurchaseLines(lines []*purchasemodel.PurchaseLineEntity) (total, received int) {
	for _, line := range lines {
		total += line.Quantity
		received += line.ReceivedQuantity
	}
	return total, received
}

func normalizePurchaseCode(code string) (out string, err error) {
	out = strings.ToUpper(strings.TrimSpace(code))
	if out == "" {
		return "", purchaseenums.Err(purchaseenums.ErrPurchaseCodeRequired)
	}
	if len(out) > maxPurchaseCodeLen {
		return "", purchaseenums.Err(purchaseenums.ErrPurchaseCodeInvalid)
	}
	for _, r := range out {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return "", purchaseenums.Err(purchaseenums.ErrPurchaseCodeInvalid)
	}
	return out, nil
}

func normalizePurchaseStatusFilter(status string) (out string, err error) {
	normalized := strings.ToLower(strings.TrimSpace(status))
	if normalized == "" {
		return "", nil
	}
	if !purchaseenums.IsKnownPurchaseStatus(normalized) {
		return "", purchaseenums.Err(purchaseenums.ErrPurchaseStatusInvalid)
	}
	return normalized, nil
}

func normalizePurchaseStatusFilters(single string, many []string) ([]string, error) {
	raw := utils.MergeTrimmed(single, many, utils.Lower())
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		norm, err := normalizePurchaseStatusFilter(s)
		if err != nil {
			return nil, err
		}
		if norm != "" {
			out = append(out, norm)
		}
	}
	return out, nil
}

func purchasePageArgs(page, size int) (outPage, outSize int) {
	outPage, outSize = 1, defaultPurchasePageSize
	if page > 0 {
		outPage = page
	}
	if size > 0 {
		outSize = size
		if outSize > maxPurchasePageSize {
			outSize = maxPurchasePageSize
		}
	}
	return outPage, outSize
}

func normalizeTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}

func mapPurchaseOrderNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return purchaseenums.Err(purchaseenums.ErrPurchaseOrderNotFound)
	}
	return err
}

const (
	maxRequestIDLen = 64

	defaultHistoryPageSize = 50
	maxHistoryPageSize     = 200

	maxReceiptLines = 200
)
