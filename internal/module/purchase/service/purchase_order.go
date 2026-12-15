package purchaseservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/database"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/bulkids"
)

const (
	maxPurchaseLines = 100

	maxPurchaseCodeLen = 32

	defaultPurchasePageSize = 20
	maxPurchasePageSize     = 200

	reasonCodePurchaseIn   = "purchase_in"
	reasonCodeProductionIn = "production_in"
)

func (s *Service) CreatePurchaseOrder(ctx context.Context, req *purchasedto.CreatePurchaseOrderReq) (res *purchasedto.PurchaseOrderResp, err error) {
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
	snapshot, _ := s.GetPurchaseSettings(ctx, projectID)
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
	fxRate, fxID, baseTotal := s.computeOrderBase(ctx, projectID, orderCurrency, shippingFee, taxFee, otherFee, lines)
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

	if prr := assertPurchaseEditable(order.Status); prr != nil {
		return nil, prr
	}
	if req.SourceID != nil {
		source, serr := s.resolvePurchaseSource(ctx, projectID, *req.SourceID)
		if serr != nil {
			return nil, serr
		}
		order.SourceID = source.ID
	}
	if req.WarehouseID != nil {
		wh, werr := s.inventory.ResolveWarehouse(ctx, projectID, *req.WarehouseID)
		if werr != nil {
			return nil, werr
		}
		order.WarehouseID = wh.ID
	}

	var orderWarehouseCode string
	if req.ReplaceLines {
		orderWarehouse, werr := s.inventory.ResolveWarehouse(ctx, projectID, order.WarehouseID)
		if werr != nil {
			return nil, werr
		}
		orderWarehouseCode = orderWarehouse.Code
	}
	if req.ExpectedAt != nil {
		order.ExpectedAt = normalizeTime(req.ExpectedAt.TimePtr())
	}
	if req.ClearExpectedAt {
		order.ExpectedAt = nil
	}
	if req.Remark != nil {
		order.Remark = strings.TrimSpace(*req.Remark)
	}
	if req.OperatorID != nil {
		order.OperatorID = strings.TrimSpace(*req.OperatorID)
	}
	if req.Metadata != nil {
		order.Metadata = json.Or(req.Metadata, "{}")
	}
	if req.ShippingFee != nil {
		order.ShippingFee = feeOrZero(req.ShippingFee)
	}
	if req.TaxFee != nil {
		order.TaxFee = feeOrZero(req.TaxFee)
	}
	if req.OtherFee != nil {
		order.OtherFee = feeOrZero(req.OtherFee)
	}

	var lines []*purchasemodel.PurchaseLineEntity
	now := time.Now().UTC()
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {

		if _, lerr := s.m.LockPurchaseOrderTx(ctx, tx, order.ID, projectID); lerr != nil {
			return mapPurchaseOrderNotFound(lerr)
		}
		current, lerr := s.m.ListPurchaseLinesTx(ctx, tx, order.ID, projectID)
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
			replaced, berr := buildPurchaseLines(projectID, order.ID, orderWarehouseCode, req.Lines)
			if berr != nil {
				return berr
			}
			if rerr := s.m.ReplacePurchaseLinesTx(ctx, tx, order.ID, projectID, replaced); rerr != nil {
				return rerr
			}
			lines = replaced
		}

		order.Status = statusAfterDerive(order.Status, derivePurchaseStatus(lines))
		order.FXRate, order.FXRateID, order.BaseTotal = s.computeOrderBase(
			ctx, projectID, order.Currency, order.ShippingFee, order.TaxFee, order.OtherFee, lines)
		order.UpdatedAt = now
		return s.m.UpdatePurchaseOrderTx(ctx, tx, order)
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

func (s *Service) GetPurchaseOrder(ctx context.Context, req *purchasedto.GetPurchaseOrderReq) (res *purchasedto.PurchaseOrderResp, err error) {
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
	lines, err := s.m.ListPurchaseLines(ctx, order.ID, order.ProjectID)
	if err != nil {
		return nil, err
	}
	return s.purchaseOrderResp(ctx, order, lines, nil, nil), nil
}

func (s *Service) ListPurchaseOrders(ctx context.Context, req *purchasedto.ListPurchaseOrderReq) (list []*purchasedto.PurchaseOrderResp, err error) {
	filter, page, size, err := s.purchaseOrderFilter(ctx, req)
	if err != nil {
		return nil, err
	}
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
	filter, page, size, err := s.purchaseOrderFilter(ctx, req)
	if err != nil {
		return nil, err
	}
	total, err := s.m.CountPurchaseOrders(ctx, filter)
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, size, total)
	if total == 0 {
		return &purchasedto.PurchaseOrderPageResp{
			List:  []*purchasedto.PurchaseOrderResp{},
			Total: 0,
			Page:  1,
			Limit: size,
		}, nil
	}
	scoped := *req
	scoped.Page, scoped.Size = page, size
	list, err := s.ListPurchaseOrders(ctx, &scoped)
	if err != nil {
		return nil, err
	}
	return &purchasedto.PurchaseOrderPageResp{
		List:  list,
		Total: total,
		Page:  page,
		Limit: size,
	}, nil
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
	sourceIDs := mergePurchaseFilterValues(req.SourceID, req.SourceIDs, false)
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
		// 阶段 C 起采购行只认 SKU 编码，变体/商品只是可选线索。
		lineKey := strings.ToUpper(strings.TrimSpace(row.SKUCode))
		if lineKey == "" {
			// 给了变体却没给 SKU：这是「缺仓库侧 SKU 编码」，比「行缺失」更精确。
			if strings.TrimSpace(row.VariantID) != "" {
				return nil, inventoryenums.Err(inventoryenums.ErrStockSKURequired)
			}
			return nil, purchaseenums.Err(purchaseenums.ErrPurchaseLineRequired)
		}
		if seen[lineKey] {
			return nil, purchaseenums.Err(purchaseenums.ErrPurchaseLineDuplicate)
		}
		seen[lineKey] = true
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

		skuCode, serr := normalizeStockSKU(row.SKUCode, warehouseCode)
		if serr != nil {
			return nil, serr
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
		SourceID: e.SourceID, WarehouseID: e.WarehouseID,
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
	raw := mergePurchaseFilterValues(single, many, true)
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

func mergePurchaseFilterValues(single string, many []string, lower bool) []string {
	seen := make(map[string]struct{}, len(many)+1)
	out := make([]string, 0, len(many)+1)
	appendVal := func(v string) {
		v = strings.TrimSpace(v)
		if lower {
			v = strings.ToLower(v)
		}
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	appendVal(single)
	for _, v := range many {
		appendVal(v)
	}
	return out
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

func (s *Service) RegisterReceipt(ctx context.Context, req *purchasedto.RegisterReceiptReq) (res *purchasedto.ReceiptResp, err error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	requestID, err := normalizeRequestID(req.RequestID)
	if err != nil {
		return nil, err
	}

	replay, err := s.idempotentReceipt(ctx, projectID, requestID)
	if err != nil {
		return nil, err
	}
	if replay != nil {

		s.replayReceiptCosts(ctx, replay)
		return s.receiptResp(ctx, replay, true)
	}
	if len(req.Lines) == 0 {
		return nil, purchaseenums.Err(purchaseenums.ErrReceiptLinesRequired)
	}
	if len(req.Lines) > maxReceiptLines {
		return nil, purchaseenums.Err(purchaseenums.ErrStockLinesTooMany)
	}
	receivedAt, now := time.Now().UTC(), time.Now().UTC()
	if req.ReceivedAt != nil {
		receivedAt = req.ReceivedAt.Time().UTC()
	}
	if ps, serr := s.m.GetPurchaseSettings(ctx, projectID); serr == nil && ps != nil && ps.RequireReceiptVoucher && len(req.AttachmentIDs) == 0 {
		return nil, purchaseenums.Err(purchaseenums.ErrAttachmentRequired)
	}
	attachmentIDs, aerr := s.resolveReceiptAttachments(ctx, projectID, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}

	var (
		receipt    *purchasemodel.ReceiptEntity
		items      []*purchasemodel.ReceiptItemEntity
		stockLines []inventorydto.StockChangeLineReq
	)
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {

		locked, lerr := s.m.LockPurchaseOrderTx(ctx, tx, strings.TrimSpace(req.OrderID), projectID)
		if lerr != nil {
			return mapPurchaseOrderNotFound(lerr)
		}
		if locked.ProjectID != projectID {
			return purchaseenums.Err(purchaseenums.ErrPurchaseOrderNotFound)
		}
		source, lerr := s.resolvePurchaseSource(ctx, projectID, locked.SourceID)
		if lerr != nil {
			return lerr
		}

		wantWarehouse := strings.TrimSpace(req.WarehouseID)
		if wantWarehouse == "" {
			wantWarehouse = locked.WarehouseID
		}
		wh, lerr := s.inventory.ResolveWarehouse(ctx, projectID, wantWarehouse)
		if lerr != nil {
			return lerr
		}
		lines, lerr := s.m.ListPurchaseLinesTx(ctx, tx, locked.ID, projectID)
		if lerr != nil {
			return lerr
		}
		if len(lines) == 0 {
			return purchaseenums.Err(purchaseenums.ErrPurchaseLinesRequired)
		}
		// 收货时刻冻结汇率：单据币种 → 站点主币种；缺失直接报错，绝不按 1。
		orderCurrency := strings.ToUpper(strings.TrimSpace(locked.Currency))
		if orderCurrency == "" {
			orderCurrency = "CNY"
		}
		fxRate, fxID, _, fxErr := s.freezeFX(ctx, projectID, orderCurrency, 1)
		if fxErr != nil {
			return fxErr
		}
		byID := make(map[string]*purchasemodel.PurchaseLineEntity, len(lines))
		outstanding := false
		for _, line := range lines {
			byID[line.ID] = line
			if line.ReceivedQuantity < line.Quantity {
				outstanding = true
			}
		}
		if !outstanding {

			return purchaseenums.Err(purchaseenums.ErrReceiptOrderDone)
		}

		if !purchaseenums.IsReceivableStatus(locked.Status) {
			return purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotReceivable)
		}
		receiptID := uuid.NewString()
		seq, cerr := s.m.CountOrderReceiptsTx(ctx, tx, locked.ID, projectID)
		if cerr != nil {
			return cerr
		}
		items = make([]*purchasemodel.ReceiptItemEntity, 0, len(req.Lines))
		stockLines = make([]inventorydto.StockChangeLineReq, 0, len(req.Lines))
		seenLineIDs := make(map[string]struct{}, len(req.Lines))
		for _, row := range req.Lines {
			lineID := strings.TrimSpace(row.LineID)
			if _, exists := seenLineIDs[lineID]; exists {
				return purchaseenums.Err(purchaseenums.ErrReceiptLineDuplicate)
			}
			seenLineIDs[lineID] = struct{}{}
			line, ok := byID[lineID]
			if !ok {
				return purchaseenums.Err(purchaseenums.ErrPurchaseLineNotFound)
			}
			if row.Quantity <= 0 {
				return purchaseenums.Err(purchaseenums.ErrReceiptQuantityInvalid)
			}

			skuCode, nerr := normalizeStockSKU(line.SKUCode, wh.Code)
			if nerr != nil {
				return nerr
			}

			unitPrice := line.UnitPrice
			if row.UnitPrice != nil {
				if *row.UnitPrice <= 0 {
					return purchaseenums.Err(purchaseenums.ErrPurchasePriceInvalid)
				}
				unitPrice = *row.UnitPrice
			}

			affected, ierr := s.m.IncrPurchaseLineReceivedTx(ctx, tx, line.ID, row.Quantity, projectID, now)
			if ierr != nil {
				return ierr
			}
			if affected == 0 {
				return purchaseenums.Err(purchaseenums.ErrReceiptOverReceive)
			}
			receiptLineID := line.ID
			items = append(items, &purchasemodel.ReceiptItemEntity{
				ID: uuid.NewString(), ReceiptID: receiptID, ProjectID: projectID,
				LineID: &receiptLineID, SKUCode: skuCode, Quantity: row.Quantity, UnitPrice: unitPrice,
				CostUpdated: false, CostError: "", FXRate: fxRate, FXRateID: fxID, CreatedAt: now,
			})

			lineCost := unitPrice
			stockLines = append(stockLines, inventorydto.StockChangeLineReq{
				SKUCode: skuCode, WarehouseID: wh.ID, Quantity: row.Quantity,
				CostPrice: &lineCost,
			})
		}

		// 到岸成本：整单运费 / 税费 / 其他费按**整单订购总件数**平均摊到每件，
		// 而不是按本批到货件数 —— 否则一笔 100 件、运费 100 元的单分两批（20 + 80）收，
		// 每批都会按 100 元摊，运费被重复计入库存成本 200 元。
		// 按件分摊（而非按金额）是因为运费/报关按件计更接近物流事实。
		orderTotalQty := 0
		for _, line := range lines {
			orderTotalQty += line.Quantity
		}
		landedPerUnit := (locked.ShippingFee + locked.TaxFee + locked.OtherFee) / float64(max(orderTotalQty, 1))
		// 只把到岸成本算进「库存行成本」（成本真源），不改入库单行的成交单价：
		// 行单价是供货商报价（账要对得上），运费税费是另外一笔账，两者别混。
		for i := range stockLines {
			if stockLines[i].CostPrice == nil {
				continue
			}
			v := *stockLines[i].CostPrice + landedPerUnit
			stockLines[i].CostPrice = &v
		}
		// 把分摊费用与主币种单位成本冻结进收货行（收货确认时刻的事实，后续改汇率不回溯）。
		rate := 1.0
		if fxRate != nil {
			rate = *fxRate
		}
		for i := range items {
			items[i].AllocatedFee = landedPerUnit * float64(items[i].Quantity)
			base := (items[i].UnitPrice + landedPerUnit) * rate
			items[i].BaseUnitCost = &base
		}

		fresh, lerr := s.m.ListPurchaseLinesTx(ctx, tx, locked.ID, projectID)
		if lerr != nil {
			return lerr
		}
		status := statusAfterDerive(locked.Status, derivePurchaseStatus(fresh))
		receipt = &purchasemodel.ReceiptEntity{
			ID: receiptID, ProjectID: projectID,
			Code: fmt.Sprintf("%s-R%d", locked.Code, seq+1),
			Kind: purchaseenums.ReceiptKindPurchase, OrderID: &locked.ID,
			SourceID: source.ID, WarehouseID: wh.ID, RequestID: requestID,
			Status: purchaseenums.ReceiptStatusPending,
			Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
			ReceivedAt: receivedAt, Metadata: json.Or(nil, "{}"),
			AttachmentIDs: receiptAttachmentIDsJSON(attachmentIDs), CreatedAt: now,
		}
		if cerr := s.m.CreateReceiptTx(ctx, tx, receipt, items); cerr != nil {
			return cerr
		}
		if uerr := s.m.UpdatePurchaseOrderStatusTx(ctx, tx, locked.ID, status, projectID, now); uerr != nil {
			return uerr
		}
		// 所有订购行收齐 → 自动完结并冻结（冻结后只能走更正，不提供解冻）。
		if status == purchaseenums.PurchaseStatusReceived {
			if ferr := s.m.FreezePurchaseOrderTx(ctx, tx, locked.ID, projectID, now); ferr != nil {
				return ferr
			}
		}

		batchID, cerr := s.inventory.ChangeStockTxWithBatch(ctx, tx, &inventorydto.ChangeStockReq{
			ProjectID: projectID, Direction: purchaseenums.DirectionIn,
			ReasonCode: reasonCodePurchaseIn,
			SourceType: purchaseenums.MovementSourcePurchaseOrder, SourceRef: locked.Code,
			Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
			// 采购收货按移动加权平均合并成本：旧库存 + 新到货价加权，而不是直接覆盖。
			WeightedCost: true,
			Lines:        stockLines,
		})
		if cerr != nil {
			return cerr
		}

		receipt.MovementBatchID = batchID
		receipt.Status = purchaseenums.ReceiptStatusPosted
		return s.m.SetReceiptMovementTx(ctx, tx, receipt.ID, batchID,
			purchaseenums.ReceiptStatusPosted, projectID)
	})
	if err != nil {

		if database.IsUniqueViolation(err) {
			if replay, rerr := s.idempotentReceipt(ctx, projectID, requestID); rerr == nil && replay != nil {
				s.replayReceiptCosts(ctx, replay)
				return s.receiptResp(ctx, replay, true)
			}
		}
		return nil, err
	}

	s.applyReceiptCosts(ctx, items, receipt.OperatorID)
	return s.receiptResp(ctx, receipt, false)
}

func (s *Service) RegisterProductionInbound(ctx context.Context, req *purchasedto.ProductionInboundReq) (res *purchasedto.ReceiptResp, err error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	requestID, err := normalizeRequestID(req.RequestID)
	if err != nil {
		return nil, err
	}
	replay, err := s.idempotentReceipt(ctx, projectID, requestID)
	if err != nil {
		return nil, err
	}
	if replay != nil {

		s.replayReceiptCosts(ctx, replay)
		return s.receiptResp(ctx, replay, true)
	}
	variantID := strings.TrimSpace(req.VariantID)
	if variantID == "" {
		return nil, purchaseenums.Err(purchaseenums.ErrProductionVariantRequired)
	}
	if req.Quantity <= 0 {
		return nil, purchaseenums.Err(purchaseenums.ErrReceiptQuantityInvalid)
	}
	if req.UnitCost == nil || *req.UnitCost < 0 {

		return nil, purchaseenums.Err(purchaseenums.ErrProductionCostInvalid)
	}
	source, err := s.resolvePurchaseSource(ctx, projectID, req.SourceID)
	if err != nil {
		return nil, err
	}
	if source.Type != purchaseenums.SourceTypeInternal {

		return nil, purchaseenums.Err(purchaseenums.ErrProductionSourceNotInternal)
	}
	wh, err := s.inventory.ResolveWarehouse(ctx, projectID, req.WarehouseID)
	if err != nil {
		return nil, err
	}

	skuCode, err := normalizeStockSKU(req.SKUCode, wh.Code)
	if err != nil {
		return nil, err
	}
	receivedAt, now := time.Now().UTC(), time.Now().UTC()
	if req.ReceivedAt != nil {
		receivedAt = req.ReceivedAt.Time().UTC()
	}
	receiptID := uuid.NewString()
	code := productionReceiptCode(receiptID)
	receipt := &purchasemodel.ReceiptEntity{
		ID: receiptID, ProjectID: projectID, Code: code,
		Kind: purchaseenums.ReceiptKindProduction, OrderID: nil,
		SourceID: source.ID, WarehouseID: wh.ID, RequestID: requestID,
		Status: purchaseenums.ReceiptStatusPending,
		Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
		ReceivedAt: receivedAt, Metadata: json.Or(nil, "{}"),
		AttachmentIDs: receiptAttachmentIDsJSON(nil), CreatedAt: now,
	}
	item := &purchasemodel.ReceiptItemEntity{
		ID: uuid.NewString(), ReceiptID: receiptID, ProjectID: projectID, LineID: nil,
		SKUCode: skuCode, Quantity: req.Quantity,
		UnitPrice: *req.UnitCost, CostUpdated: false, CostError: "", CreatedAt: now,
	}

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if cerr := s.m.CreateReceiptTx(ctx, tx, receipt, []*purchasemodel.ReceiptItemEntity{item}); cerr != nil {
			return cerr
		}
		batchID, cerr := s.inventory.ChangeStockTxWithBatch(ctx, tx, &inventorydto.ChangeStockReq{
			ProjectID: projectID, Direction: purchaseenums.DirectionIn,
			ReasonCode: reasonCodeProductionIn,
			SourceType: purchaseenums.MovementSourceProduction, SourceRef: code,
			Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
			Lines: []inventorydto.StockChangeLineReq{{
				VariantID: variantID, ProductID: strings.TrimSpace(req.ProductID),
				SKUCode: skuCode, WarehouseID: wh.ID, Quantity: req.Quantity,

				CostPrice: req.UnitCost,
			}},
		})
		if cerr != nil {
			return cerr
		}
		receipt.MovementBatchID = batchID
		receipt.Status = purchaseenums.ReceiptStatusPosted
		return s.m.SetReceiptMovementTx(ctx, tx, receipt.ID, batchID,
			purchaseenums.ReceiptStatusPosted, projectID)
	}); err != nil {
		if database.IsUniqueViolation(err) {
			if replay, rerr := s.idempotentReceipt(ctx, projectID, requestID); rerr == nil && replay != nil {
				s.replayReceiptCosts(ctx, replay)
				return s.receiptResp(ctx, replay, true)
			}
		}
		return nil, err
	}
	s.applyReceiptCosts(ctx, []*purchasemodel.ReceiptItemEntity{item}, receipt.OperatorID)
	return s.receiptResp(ctx, receipt, false)
}

func (s *Service) ListPurchaseHistory(ctx context.Context, req *purchasedto.ListPurchaseHistoryReq) (list []*purchasedto.PurchaseHistoryResp, err error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	filter := purchasemodel.HistoryFilter{
		ProjectID: projectID,
		SKUCode:   strings.TrimSpace(req.SKUCode),
		VariantID: strings.TrimSpace(req.VariantID),
		SourceID:  strings.TrimSpace(req.SourceID),
		OrderID:   strings.TrimSpace(req.OrderID),
	}
	page, size := historyPageArgs(req.Page, req.Size)
	rows, err := s.m.ListHistoryRows(ctx, filter, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	names := s.warehouseNames(ctx, projectID)
	list = make([]*purchasedto.PurchaseHistoryResp, 0, len(rows))
	for _, r := range rows {
		orderID := ""
		if r.OrderID != nil {
			orderID = *r.OrderID
		}
		list = append(list, &purchasedto.PurchaseHistoryResp{
			ReceiptID: r.ReceiptID, ReceiptCode: r.ReceiptCode, Kind: r.Kind,
			OrderID: orderID, OrderCode: r.OrderCode,
			SourceID: r.SourceID, SourceName: r.SourceName, SourceType: r.SourceType,
			WarehouseID: r.WarehouseID, WarehouseName: names[r.WarehouseID],
			SKUCode:  r.SKUCode,
			Quantity: r.Quantity, UnitPrice: r.UnitPrice, CostUpdated: r.CostUpdated,
			MovementBatchID: r.MovementBatchID, Remark: r.Remark,
			OperatorID: r.OperatorID, ReceivedAt: utils.NewJSONTime(r.ReceivedAt),
		})
	}
	return list, nil
}

func (s *Service) idempotentReceipt(ctx context.Context, projectID, requestID string) (e *purchasemodel.ReceiptEntity, err error) {
	if requestID == "" {
		return nil, nil
	}
	got, gerr := s.m.FindReceiptByRequestID(ctx, projectID, requestID)
	if gerr == nil {
		return got, nil
	}
	if errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return nil, gerr
}

func (s *Service) applyReceiptCosts(ctx context.Context, items []*purchasemodel.ReceiptItemEntity, operatorID string) {
	// 阶段 D：成本真源只在库存行（收货时已按移动加权写入），不再回写商品变体成本。
	for _, it := range items {
		if it.CostUpdated {
			continue
		}
		it.CostUpdated, it.CostError = true, ""
		s.recordReceiptCost(ctx, it)
	}
}

func (s *Service) recordReceiptCost(ctx context.Context, it *purchasemodel.ReceiptItemEntity) {
	if err := s.m.UpdateReceiptItemCost(ctx, it.ID, it.CostUpdated, it.CostError, it.ProjectID); err != nil {
		logger.Scene("inventory").With("receipt_item_id", it.ID).
			Error(err, "入库单行的成本回写结果写入失败（该行的 cost_updated 与事实不符，需人工核对）")
	}
}

func (s *Service) replayReceiptCosts(ctx context.Context, receipt *purchasemodel.ReceiptEntity) {
	if receipt == nil {
		return
	}
	items, err := s.m.ListReceiptItems(ctx, receipt.ID, receipt.ProjectID)
	if err != nil {
		logger.Scene("inventory").With("receipt_id", receipt.ID).
			Error(err, "重放成本回写前读取入库单行失败")
		return
	}
	s.applyReceiptCosts(ctx, items, receipt.OperatorID)
}

func (s *Service) receiptResp(ctx context.Context, e *purchasemodel.ReceiptEntity, idempotent bool) (res *purchasedto.ReceiptResp, err error) {
	items, err := s.m.ListReceiptItems(ctx, e.ID, e.ProjectID)
	if err != nil {
		return nil, err
	}
	resp := &purchasedto.ReceiptResp{
		ID: e.ID, Code: e.Code, Kind: e.Kind, SourceID: e.SourceID,
		WarehouseID: e.WarehouseID, Status: e.Status, MovementBatchID: e.MovementBatchID,
		Remark: e.Remark, OperatorID: e.OperatorID, ReceivedAt: utils.NewJSONTime(e.ReceivedAt),
		Idempotent: idempotent, CostUpdated: true,
		Items: make([]*purchasedto.ReceiptItemResp, 0, len(items)),
	}
	if e.OrderID != nil {
		resp.OrderID = *e.OrderID
		if order, oerr := s.m.GetPurchaseOrder(ctx, *e.OrderID, e.ProjectID); oerr == nil {
			resp.OrderCode = order.Code
		}
	}
	if source, serr := s.m.GetSource(ctx, e.SourceID, e.ProjectID); serr == nil {
		resp.SourceName = source.Name
	}
	if wh, werr := s.inventory.ResolveWarehouse(ctx, e.ProjectID, e.WarehouseID); werr == nil {
		resp.WarehouseName = wh.Name
	}
	for _, it := range items {
		lineID := ""
		if it.LineID != nil {
			lineID = *it.LineID
		}
		if !it.CostUpdated {
			resp.CostUpdated = false
		}
		resp.Items = append(resp.Items, &purchasedto.ReceiptItemResp{
			LineID: lineID, SKUCode: it.SKUCode, Quantity: it.Quantity, UnitPrice: it.UnitPrice,
			CostUpdated: it.CostUpdated, CostError: it.CostError,
		})
	}
	resp.AttachmentIDs = decodeReceiptAttachmentIDs(e.AttachmentIDs)
	return resp, nil
}

func normalizeRequestID(raw string) (out string, err error) {
	out = strings.TrimSpace(raw)
	if out == "" {
		return "", nil
	}
	if len(out) > maxRequestIDLen {
		return "", purchaseenums.Err(purchaseenums.ErrReceiptRequestInvalid)
	}
	for _, r := range out {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' {
			continue
		}
		return "", purchaseenums.Err(purchaseenums.ErrReceiptRequestInvalid)
	}
	return out, nil
}

func productionReceiptCode(receiptID string) (code string) {
	short := strings.ToUpper(strings.ReplaceAll(receiptID, "-", ""))
	if len(short) > 8 {
		short = short[:8]
	}
	return "PROD-" + short
}

func historyPageArgs(page, size int) (outPage, outSize int) {
	outPage, outSize = 1, defaultHistoryPageSize
	if page > 0 {
		outPage = page
	}
	if size > 0 {
		outSize = size
		if outSize > maxHistoryPageSize {
			outSize = maxHistoryPageSize
		}
	}
	return outPage, outSize
}

func (s *Service) warehouseNames(ctx context.Context, projectID string) map[string]string {
	if s.inventory == nil || projectID == "" {
		return map[string]string{}
	}
	list, err := s.inventory.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(list))
	for _, wh := range list {
		if wh != nil {
			out[wh.ID] = wh.Name
		}
	}
	return out
}

// feeOrZero 把可选费用收成非负数值；负数按 0 处理（schema 同为 >= 0）。
func feeOrZero(v *float64) float64 {
	if v == nil || *v < 0 {
		return 0
	}
	return *v
}

// resolveReceiptAttachments 校验收货凭证：给了就必须在媒体库里真实存在。
// 本批不强制「至少一张」（任务书把强制凭证放在订单出库那一环）；
// 采购收货允许先录数量、凭证后补，这里只保证写进单据的引用都真的指向一张图。
func (s *Service) resolveReceiptAttachments(ctx context.Context, projectID string, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if s.media == nil || len(out) == 0 {
		return out, nil
	}
	uids := make([]uint64, 0, len(out))
	for _, id := range out {
		uids = append(uids, uint64(id))
	}
	resolved, err := s.media.ListByIDs(ctx, uids)
	if err != nil {
		if strings.Contains(err.Error(), "ErrAttMissing") {
			return nil, purchaseenums.Err(purchaseenums.ErrAttachmentNotFound)
		}
		return nil, err
	}
	found := make(map[int64]struct{}, len(resolved))
	for _, brief := range resolved {
		if brief != nil && brief.ID > 0 {
			found[int64(brief.ID)] = struct{}{}
		}
	}
	for _, id := range out {
		if _, ok := found[id]; !ok {
			return nil, purchaseenums.Err(purchaseenums.ErrAttachmentNotFound)
		}
	}
	return out, nil
}

func receiptAttachmentIDsJSON(ids []int64) json.RawMessage {
	raw, err := json.Marshal(ids)
	if err != nil {
		return json.RawMessage("[]")
	}
	return raw
}

// decodeReceiptAttachmentIDs 把回执的 JSONB 凭证数组读回 id 列表；坏值按空处理。
func decodeReceiptAttachmentIDs(raw json.RawMessage) []int64 {
	if len(raw) == 0 {
		return []int64{}
	}
	out := make([]int64, 0, 4)
	if err := json.Unmarshal(raw, &out); err != nil {
		return []int64{}
	}
	return out
}

// PurchaseDetailPage 聚合采购单详情页所需的业务事实：订单、动作可用性、三单对照。
// 控制器只做绑定与出口，页面数据的取数与判定归 service。
func (s *Service) PurchaseDetailPage(ctx context.Context, req *purchasedto.GetPurchaseOrderReq,
	projectID string, projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseDetailPageResp, error) {
	q := &purchasedto.GetPurchaseOrderReq{ProjectID: projectID, ID: req.ID}
	order, err := s.GetPurchaseOrder(ctx, q)
	if err != nil {
		return nil, err
	}
	view := purchasedto.BuildOrderView(order)
	d := &purchasedto.PurchaseDetailPageResp{
		Projects: projects, SelectedProject: projectID, Order: view, HasOrder: true, ListQuery: listQuery,
	}
	d.ApplyCapabilities(view.Status)
	if m, merr := s.ThreeWayCompare(ctx, projectID, req.ID); merr == nil {
		d.Match = m
	}
	d.Bills, d.Payments = s.orderFinanceRecords(ctx, projectID, req.ID)
	d.Returns = s.orderReturnViews(ctx, projectID, req.ID)
	s.fillCorrectionView(ctx, d, order)
	return d, nil
}

func (s *Service) computeOrderBase(ctx context.Context, projectID, currency string,
	shippingFee, taxFee, otherFee float64, lines []*purchasemodel.PurchaseLineEntity) (*float64, *int64, float64) {
	total := shippingFee + taxFee + otherFee
	for _, l := range lines {
		if l != nil {
			total += float64(l.Quantity) * l.UnitPrice
		}
	}
	if total <= 0 {
		return nil, nil, 0
	}
	if fxRate, fxID, base, err := s.freezeFX(ctx, projectID, currency, total); err == nil {
		return fxRate, fxID, base
	}
	return nil, nil, total
}

func (s *Service) orderBaseTotalOf(ctx context.Context, projectID string, o *purchasemodel.PurchaseOrderEntity) float64 {
	if o == nil {
		return 0
	}
	if o.BaseTotal > 0 {
		return o.BaseTotal
	}
	lines, err := s.m.ListPurchaseLines(ctx, o.ID, projectID)
	if err != nil {
		return 0
	}
	total := o.ShippingFee + o.TaxFee + o.OtherFee
	for _, l := range lines {
		if l != nil {
			total += float64(l.Quantity) * l.UnitPrice
		}
	}
	if o.FXRate != nil && *o.FXRate > 0 {
		return total * *o.FXRate
	}
	return total
}

func (s *Service) orderFinanceRecords(ctx context.Context, projectID, orderID string) ([]purchasedto.OrderBillView, []purchasedto.OrderPaymentView) {
	var billsOut []purchasedto.OrderBillView
	if bills, err := s.m.ListBills(ctx, projectID, 500, 0); err == nil {
		for _, b := range bills {
			if b == nil || b.IsReversal || !containsID(b.OrderIDs, orderID) {
				continue
			}
			dueAt := ""
			if b.DueAt != nil {
				dueAt = b.DueAt.Format("2006-01-02")
			}
			billsOut = append(billsOut, purchasedto.OrderBillView{
				BillNo: b.BillNo, Currency: b.Currency,
				Amount: purchasedto.FormatMoney(b.Amount), BaseAmount: purchasedto.FormatMoney(b.BaseAmount),
				BookedAt: b.BookedAt.Format("2006-01-02"), DueAt: dueAt, Remark: b.Remark,
			})
		}
	}
	var paysOut []purchasedto.OrderPaymentView
	if pays, err := s.m.ListPayments(ctx, projectID, 500, 0); err == nil {
		for _, p := range pays {
			if p == nil || p.IsReversal || !containsID(p.OrderIDs, orderID) {
				continue
			}
			paysOut = append(paysOut, purchasedto.OrderPaymentView{
				PaymentNo: p.PaymentNo, Method: p.Method, Currency: p.Currency,
				Amount: purchasedto.FormatMoney(p.Amount), BaseAmount: purchasedto.FormatMoney(p.BaseAmount),
				PaidAt: p.PaidAt.Format("2006-01-02"), Remark: p.Remark,
			})
		}
	}
	return billsOut, paysOut
}

// orderReturnViews 取本单的退货记录（退货单已冻结，只读展示）。
func (s *Service) orderReturnViews(ctx context.Context, projectID, orderID string) []purchasedto.OrderReturnView {
	rows, err := s.m.ListReturnsByOrder(ctx, projectID, orderID)
	if err != nil {
		return nil
	}
	out := make([]purchasedto.OrderReturnView, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		out = append(out, purchasedto.OrderReturnView{
			ID: r.ID, ReturnNo: r.ReturnNo, WarehouseID: r.WarehouseID,
			Currency: r.Currency, BaseTotal: r.BaseTotal, Reason: r.Reason,
			OperatorName: r.OperatorName, CreateTime: r.CreateTime.Format("2006-01-02 15:04"),
		})
	}
	return out
}

// fillCorrectionView 在冻结态下补更正字段白名单与版本历史；未冻结不下发（走常规编辑）。
func (s *Service) fillCorrectionView(ctx context.Context, d *purchasedto.PurchaseDetailPageResp,
	order *purchasedto.PurchaseOrderResp) {
	d.Frozen = order.Frozen
	if !order.Frozen || s.corrections == nil {
		return
	}
	d.CorrectionFields = []purchasedto.CorrectionFieldView{
		{Key: "remark", Label: "corrRemark", Value: order.Remark},
		{Key: "shipping_fee", Label: "corrShipping", Value: purchasedto.FormatMoney(order.ShippingFee)},
		{Key: "tax_fee", Label: "corrTax", Value: purchasedto.FormatMoney(order.TaxFee)},
		{Key: "other_fee", Label: "corrOther", Value: purchasedto.FormatMoney(order.OtherFee)},
	}
	if versions, herr := s.corrections.History(ctx, "purchase_order", order.ID); herr == nil {
		for _, v := range versions {
			d.Versions = append(d.Versions, purchasedto.CorrectionVersionView{
				Version: v.Version, CreateTime: v.CreateTime, OperatorName: v.OperatorName,
				Reason: v.Reason, Diff: v.Diff,
			})
		}
	}
}

// PurchaseReceiptPage 聚合登记入库抽屉所需的业务事实：可收货校验、落仓候选。
func (s *Service) PurchaseReceiptPage(ctx context.Context, req *purchasedto.GetPurchaseOrderReq,
	projectID string, projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseReceiptPageResp, error) {
	q := &purchasedto.GetPurchaseOrderReq{ProjectID: projectID, ID: req.ID}
	order, err := s.GetPurchaseOrder(ctx, q)
	if err != nil {
		return nil, err
	}
	if !purchaseenums.IsReceivableStatus(order.Status) {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotReceivable)
	}
	warehouses, werr := s.inventory.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if werr != nil {
		return nil, werr
	}
	options := make([]purchasedto.ReceiptWarehouseOption, 0, len(warehouses))
	for _, w := range warehouses {
		if w == nil {
			continue
		}
		options = append(options, purchasedto.ReceiptWarehouseOption{
			ID: w.ID, Code: w.Code, Name: w.Name, IsDefault: w.IsDefault,
		})
	}
	return &purchasedto.PurchaseReceiptPageResp{
		Projects: projects, SelectedProject: projectID,
		Order:      purchasedto.BuildOrderView(order),
		HasOrder:   true,
		RequestID:  purchasedto.NewRequestID(),
		ListQuery:  listQuery,
		Warehouses: options,
	}, nil
}
