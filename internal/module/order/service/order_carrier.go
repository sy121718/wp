package orderservice

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryenums "go_wp/internal/module/inventory/enums"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/bulkids"
)

func (s *Service) carrierProject(ctx context.Context, explicit string) (string, error) {
	if pid := strings.TrimSpace(explicit); pid != "" {
		return pid, nil
	}
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return "", err
	}
	if len(ids) != 1 {
		return "", orderenums.Err(orderenums.ErrProjectRequired)
	}
	return ids[0], nil
}

const trackingPlaceholder = "{tracking_no}"

var invalidPlaceholder = regexp.MustCompile(`\{[A-Za-z0-9_]+\}`)

func (s *Service) ListCarriers(ctx context.Context, req *orderdto.ListCarrierReq) (list []*orderdto.CarrierResp, err error) {
	if s.carriers == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID, perr := s.carrierProject(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	rows, err := s.carriers.List(ctx, projectID, req.IncludeDisabled)
	if err != nil {
		return nil, err
	}
	list = make([]*orderdto.CarrierResp, 0, len(rows))
	for _, r := range rows {
		list = append(list, toCarrierResp(r))
	}
	return list, nil
}

func (s *Service) CreateCarrier(ctx context.Context, req *orderdto.CarrierCreateReq) (res *orderdto.CarrierResp, err error) {
	if s.carriers == nil || req == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	code := strings.TrimSpace(req.Code)
	name := strings.TrimSpace(req.Name)
	if code == "" || name == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	tpl, terr := normalizeTrackingTemplate(req.TrackingURLTemplate)
	if terr != nil {
		return nil, terr
	}
	projectID, perr := s.carrierProject(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	taken, cerr := s.carriers.CodeExists(ctx, projectID, code, "")
	if cerr != nil {
		return nil, cerr
	}
	if taken {
		return nil, orderenums.Err(orderenums.ErrCarrierCodeTaken)
	}
	now := time.Now().UTC()
	e := &ordermodel.OrderCarrierEntity{
		ID: uuid.NewString(), ProjectID: projectID,
		Code: code, Name: name, TrackingURLTemplate: tpl,
		Status: "active", Sort: req.Sort,
		Metadata: []byte("{}"), CreateTime: now, UpdateTime: now,
	}
	if err = s.carriers.Create(ctx, e); err != nil {
		return nil, err
	}
	return toCarrierResp(e), nil
}

func (s *Service) UpdateCarrier(ctx context.Context, req *orderdto.CarrierUpdateReq) (res *orderdto.CarrierResp, err error) {
	if s.carriers == nil || req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID, perr := s.carrierProject(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	e, gerr := s.carriers.Get(ctx, strings.TrimSpace(req.ID), projectID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, orderenums.Err(orderenums.ErrCarrierNotFound)
		}
		return nil, gerr
	}
	if req.Code != nil {
		code := strings.TrimSpace(*req.Code)
		if code == "" {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		taken, cerr := s.carriers.CodeExists(ctx, projectID, code, e.ID)
		if cerr != nil {
			return nil, cerr
		}
		if taken {
			return nil, orderenums.Err(orderenums.ErrCarrierCodeTaken)
		}
		e.Code = code
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
		e.Name = name
	}
	if req.TrackingURLTemplate != nil {
		tpl, terr := normalizeTrackingTemplate(*req.TrackingURLTemplate)
		if terr != nil {
			return nil, terr
		}
		e.TrackingURLTemplate = tpl
	}
	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if status != "active" && status != "disabled" {
			return nil, orderenums.Err(orderenums.ErrCarrierStatusInvalid)
		}
		e.Status = status
	}
	if req.Sort != nil {
		e.Sort = *req.Sort
	}
	e.UpdateTime = time.Now().UTC()
	if err = s.carriers.Update(ctx, e); err != nil {
		return nil, err
	}
	return toCarrierResp(e), nil
}

// DeleteCarrier 删除未被历史发货单引用的承运商。
// 有引用时明确报错（而不是静默软删）：发货单上的 carrier_id 悬空会让
// 「这单是哪家送的」失去事实来源，正确做法是停用（status = disabled）。
func (s *Service) DeleteCarrier(ctx context.Context, req *orderdto.CarrierDeleteReq) (err error) {
	if s.carriers == nil || req == nil || strings.TrimSpace(req.ID) == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID, perr := s.carrierProject(ctx, req.ProjectID)
	if perr != nil {
		return perr
	}
	id := strings.TrimSpace(req.ID)
	if _, gerr := s.carriers.Get(ctx, id, projectID); gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return orderenums.Err(orderenums.ErrCarrierNotFound)
		}
		return gerr
	}
	used, cerr := s.carriers.CountShipmentsByCarrier(ctx, projectID, id)
	if cerr != nil {
		return cerr
	}
	if used > 0 {
		return orderenums.Err(orderenums.ErrCarrierInUse)
	}
	return s.carriers.Delete(ctx, id, projectID)
}

// BulkUpdateCarrierStatus 批量启用/停用承运商（单事务校验全量存在后更新）。
func (s *Service) BulkUpdateCarrierStatus(ctx context.Context, req *orderdto.CarrierBulkStatusReq) (int64, error) {
	if s.carriers == nil || req == nil {
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	status := strings.TrimSpace(req.Status)
	if status != "active" && status != "disabled" {
		return 0, orderenums.Err(orderenums.ErrCarrierStatusInvalid)
	}
	ids, err := carrierBatchIDs(req.IDs)
	if err != nil {
		return 0, err
	}
	projectID, err := s.carrierProject(ctx, req.ProjectID)
	if err != nil {
		return 0, err
	}
	var updated int64
	err = s.carriers.InTx(ctx, projectID, func(tx *gorm.DB) error {
		found, lerr := s.carriers.ListByIDsTx(ctx, tx, projectID, ids)
		if lerr != nil {
			return lerr
		}
		if len(found) != len(ids) {
			present := make(map[string]bool, len(found))
			for _, carrier := range found {
				present[carrier.ID] = true
			}
			var blocked []facing.BlockedItem
			for _, id := range ids {
				if !present[id] {
					blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: orderenums.ErrCarrierNotFound})
				}
			}
			return facing.WithBlockedItems(orderenums.Err(orderenums.ErrCarrierNotFound), blocked)
		}
		updated, lerr = s.carriers.UpdateStatusBatchTx(ctx, tx, projectID, ids, status, time.Now().UTC())
		if lerr == nil && updated != int64(len(ids)) {
			return orderenums.Err(orderenums.ErrCarrierNotFound)
		}
		return lerr
	})
	if err != nil {
		return 0, err
	}
	return updated, nil
}

func carrierBatchIDs(raw []string) ([]string, error) {
	ids, err := bulkids.Normalize(raw)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	for i, id := range ids {
		parsed, err := uuid.Parse(id)
		if err != nil {
			key := orderenums.ErrInvalidParam
			return nil, facing.WithBlockedItems(orderenums.Err(key), []facing.BlockedItem{{ID: id, ReasonKey: key}})
		}
		ids[i] = parsed.String()
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// BulkDeleteCarriers 批量删除未被历史发货单引用的承运商，任一目标缺失或被引用即拒绝整批。
func (s *Service) BulkDeleteCarriers(ctx context.Context, req *orderdto.CarrierBulkDeleteReq) error {
	if s.carriers == nil || req == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	ids, err := carrierBatchIDs(req.IDs)
	if err != nil {
		return err
	}
	projectID, err := s.carrierProject(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.carriers.InTx(ctx, projectID, func(tx *gorm.DB) error {
		found, lerr := s.carriers.ListByIDsTx(ctx, tx, projectID, ids)
		if lerr != nil {
			return lerr
		}
		usedMap, err := s.carriers.CountShipmentsByCarriersTx(ctx, tx, projectID, ids)
		if err != nil {
			return err
		}
		present := make(map[string]string, len(found))
		for _, row := range found {
			present[row.ID] = row.Name
		}
		var blocked []facing.BlockedItem
		reject := orderenums.Err(orderenums.ErrCarrierNotFound)
		for _, id := range ids {
			name, ok := present[id]
			if !ok {
				blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: orderenums.ErrCarrierNotFound})
			} else if usedMap[id] > 0 {
				reject = orderenums.Err(orderenums.ErrCarrierInUse)
				blocked = append(blocked, facing.BlockedItem{ID: id, Name: name, ReasonKey: orderenums.ErrCarrierInUse})
			}
		}
		if len(blocked) != 0 {
			return facing.WithBlockedItems(reject, blocked)
		}
		deleted, err := s.carriers.DeleteBatchTx(ctx, tx, projectID, ids)
		if err == nil && deleted != int64(len(ids)) {
			return orderenums.Err(orderenums.ErrCarrierNotFound)
		}
		return err
	})
}

func normalizeTrackingTemplate(raw string) (string, error) {
	tpl := strings.TrimSpace(raw)
	if tpl == "" {
		return "", nil
	}
	for _, m := range invalidPlaceholder.FindAllString(tpl, -1) {
		if m != trackingPlaceholder {
			return "", orderenums.Err(orderenums.ErrCarrierTemplateInvalid)
		}
	}
	return tpl, nil
}

func toCarrierResp(e *ordermodel.OrderCarrierEntity) *orderdto.CarrierResp {
	if e == nil {
		return nil
	}
	var nextStatus string
	switch e.Status {
	case "active":
		nextStatus = "disabled"
	case "disabled":
		nextStatus = "active"
	}
	return &orderdto.CarrierResp{
		NextStatus: nextStatus,
		ID:         e.ID, Code: e.Code, Name: e.Name,
		TrackingURLTemplate: e.TrackingURLTemplate,
		Status:              e.Status, Sort: e.Sort,
	}
}

type shipProbeLine struct {
	OrderItemID uint64
	VariantID   string
	WarehouseID string
	Quantity    int
}

type shipAvailability struct {
	Available   int
	Infinite    bool
	NoWarehouse bool
	Unmatched   bool
}

type pendingShipProbeLine struct {
	orderID uint64
	line    shipProbeLine
}

func (s *Service) ListPendingShip(ctx context.Context, req *orderdto.PendingShipReq) (res *orderdto.PendingShipPageResp, err error) {
	if s.shipments == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if req == nil {
		req = &orderdto.PendingShipReq{}
	}
	projectID, perr := s.carrierProject(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	limit, offset := resolveListOffset(req.Page, req.Offset, req.Limit, pendingShipPageDefault)
	if limit > pendingShipPageMax {
		limit = pendingShipPageMax
		if req.Page > 0 {
			offset = pagination.PageOffset(req.Page, limit)
		}
	}
	orders, total, lerr := s.orders.ListPendingShipPage(ctx, ordermodel.PendingShipFilter{
		ProjectID: projectID, Keyword: strings.TrimSpace(req.Keyword),
		Offset: offset, Limit: limit,
	})
	if lerr != nil {
		return nil, lerr
	}
	page := req.Page
	if page > 0 {
		if clamped := pagination.ClampPage(page, limit, total); clamped != page {
			page = clamped
			if total > 0 {
				orders, total, lerr = s.orders.ListPendingShipPage(ctx, ordermodel.PendingShipFilter{
					ProjectID: projectID, Keyword: strings.TrimSpace(req.Keyword),
					Offset: pagination.PageOffset(page, limit), Limit: limit,
				})
				if lerr != nil {
					return nil, lerr
				}
			}
		}
	}

	rows := make([]*orderdto.PendingShipRow, 0, len(orders))
	probes := make([]pendingShipProbeLine, 0, len(orders)*2)
	ids := make([]uint64, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	allItems, err := s.items.ListByOrderIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byOrder := make(map[uint64][]*ordermodel.OrderItemEntity, len(orders))
	for _, it := range allItems {
		byOrder[it.OrderID] = append(byOrder[it.OrderID], it)
	}
	facts, err := s.shipments.Progress(ctx, projectID, ids)
	if err != nil {
		return nil, err
	}
	progress := shipmentProgressOf(facts)
	for _, o := range orders {
		items := byOrder[o.ID]
		totalQty, shippedQty, remaining := 0, 0, 0
		for _, it := range items {
			totalQty += it.Quantity
			shippedQty += progress.shipped[it.ID]
			remaining += max(it.Quantity-progress.allocated[it.ID], 0)
		}
		if remaining <= 0 {

			continue
		}
		row := &orderdto.PendingShipRow{
			OrderID: o.ID, OrderNo: o.OrderNo,
			CustomerName:      o.CustomerName,
			CustomerEmail:     o.CustomerEmail,
			Currency:          o.Currency,
			Total:             o.Total,
			LineCount:         len(items),
			ItemQuantity:      totalQty,
			ShippedQuantity:   shippedQty,
			RemainingQuantity: remaining,
			OrderedAt:         utils.NewJSONTime(o.CreateTime),
			CreatedVia:        o.CreatedVia,

			Shippable: true,
		}

		row.LatestShipmentNo = progress.latest[o.ID]
		for _, it := range items {
			left := it.Quantity - progress.allocated[it.ID]
			if left <= 0 {
				continue
			}
			line := shipProbeLine{
				OrderItemID: it.ID, VariantID: it.VariantID, Quantity: left,
			}
			probes = append(probes, pendingShipProbeLine{orderID: o.ID, line: line})
		}
		rows = append(rows, row)
	}
	s.markPendingShippable(ctx, projectID, rows, probes)
	out := &orderdto.PendingShipPageResp{List: rows, Total: total}
	if req.Page > 0 {
		out.Page, out.Limit = page, limit
	}
	return out, nil
}

func pendingShipBlockReason(line shipProbeLine, fact shipAvailability) string {
	switch {
	case line.VariantID == "":
		return "variant_missing"
	case fact.Unmatched:
		return "unmatched"
	case fact.NoWarehouse:
		return "warehouse_missing"
	case !fact.Infinite && fact.Available < line.Quantity:
		return "stock_insufficient"
	default:
		return ""
	}
}

func (s *Service) markPendingShippable(ctx context.Context, projectID string,
	rows []*orderdto.PendingShipRow, probes []pendingShipProbeLine) {
	if s.inventory == nil || len(probes) == 0 {
		return
	}
	lines := make([]shipProbeLine, 0, len(probes))
	for _, p := range probes {
		lines = append(lines, p.line)
	}
	facts, err := s.shipAvailabilityByLine(ctx, projectID, lines)
	if err != nil {
		return
	}
	for _, p := range probes {
		reason := pendingShipBlockReason(p.line, facts[p.line.OrderItemID])
		if reason == "" {
			continue
		}
		for _, r := range rows {
			if r.OrderID != p.orderID || !r.Shippable {
				continue
			}
			r.Shippable = false
			r.ShippableReason = reason
		}
	}
}

func (s *Service) shipAvailabilityByLine(ctx context.Context, projectID string,
	lines []shipProbeLine) (map[uint64]shipAvailability, error) {
	out := make(map[uint64]shipAvailability, len(lines))
	if len(lines) == 0 {
		return out, nil
	}
	variantIDs := make([]string, 0, len(lines))
	for _, line := range lines {
		if line.VariantID != "" {
			variantIDs = append(variantIDs, line.VariantID)
		}
	}
	skuOf := map[string]string{}
	if len(variantIDs) > 0 && s.product != nil {
		skus, serr := s.product.VariantSKUCodes(ctx, projectID, variantIDs)
		if serr != nil {
			return nil, serr
		}
		skuOf = skus
	}
	variantFacts := map[string][]*inventorycontract.StockFact{}
	if len(variantIDs) > 0 {
		list, err := s.inventory.StockFactsByVariants(ctx, projectID, variantIDs)
		if err != nil {
			return nil, err
		}
		for _, f := range list {
			if f != nil {
				variantFacts[f.VariantID] = append(variantFacts[f.VariantID], f)
			}
		}
	}
	defaultWarehouse, resolved := "", false
	for _, line := range lines {
		avail := shipAvailability{}
		switch {
		case line.VariantID == "":
			out[line.OrderItemID] = avail
			continue
		case len(variantFacts[line.VariantID]) == 0 && skuOf[line.VariantID] == "":
			avail.Unmatched = true
			out[line.OrderItemID] = avail
			continue
		}
		warehouseID := line.WarehouseID
		if warehouseID == "" {
			if !resolved {
				resolved = true
				ref, err := s.inventory.ResolveWarehouse(ctx, projectID, "")
				if err != nil && err.Error() != inventoryenums.ErrWarehouseDefaultMissing {
					return nil, err
				}
				if ref != nil {
					defaultWarehouse = ref.ID
				}
			}
			warehouseID = defaultWarehouse
			if warehouseID == "" {
				avail.NoWarehouse = true
				out[line.OrderItemID] = avail
				continue
			}
		}
		tracked, total := 0, 0
		for _, f := range variantFacts[line.VariantID] {
			if f.WarehouseID != warehouseID {
				continue
			}
			tracked++
			total += f.Quantity
		}
		if tracked == 0 {
			avail.Infinite = true
		}
		avail.Available = total
		out[line.OrderItemID] = avail
	}
	return out, nil
}

func (s *Service) BuildShipForm(ctx context.Context, req *orderdto.ListShipmentReq) (form *orderdto.ShipForm, err error) {
	if req == nil || req.OrderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveOrderProject(ctx, req.OrderID, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	var e *ordermodel.OrderEntity
	if e, err = s.orders.GetByID(ctx, req.OrderID, projectID); err != nil {
		return nil, err
	}
	if e == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	items, ierr := s.items.ListByOrderID(ctx, e.ID)
	if ierr != nil {
		return nil, ierr
	}
	facts, err := s.shipments.Progress(ctx, projectID, []uint64{e.ID})
	if err != nil {
		return nil, err
	}
	progress := shipmentProgressOf(facts)
	form = &orderdto.ShipForm{
		OrderID: e.ID, OrderNo: e.OrderNo, CustomerName: e.CustomerName, Total: e.Total,

		RequestID: uuid.NewString(),
		Lines:     make([]*orderdto.ShipFormLine, 0, len(items)),
	}
	for _, it := range items {
		line := &orderdto.ShipFormLine{
			OrderItemID: it.ID, ProductName: it.ProductName, VariantLabel: it.VariantLabel,
			SKU: it.SKU, Quantity: it.Quantity, Shipped: progress.shipped[it.ID],
			Remaining: it.Quantity - progress.allocated[it.ID],
		}

		if line.Remaining > 0 {
			form.Lines = append(form.Lines, line)
		}
	}

	if s.carriers != nil {
		if list, cerr := s.carriers.List(ctx, projectID, false); cerr == nil {
			form.Carriers = make([]*orderdto.CarrierResp, 0, len(list))
			for _, c := range list {
				form.Carriers = append(form.Carriers, toCarrierResp(c))
			}
		}
	}
	return form, nil
}

func (s *Service) warehouseNames(ctx context.Context, projectID string) map[string]string {
	out := map[string]string{}
	if s.inventory == nil {
		return out
	}
	list, err := s.inventory.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return out
	}
	for _, w := range list {
		if w != nil {
			out[w.ID] = w.Name
		}
	}
	return out
}
