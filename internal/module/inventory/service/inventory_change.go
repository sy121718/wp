package inventoryservice

import (
	"cmp"
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/database"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
	"go_wp/pkg/web/bulkids"
)

const (
	maxBatchLines = 200

	movementDefaultPageSize = 20
	movementMaxPageSize     = 200
)

type stockKey struct {
	warehouseID string
	skuCode     string
}

type changeItem struct {
	expectedStockID string
	key             stockKey
	variantID       string
	direction       string

	quantity int

	projectID string
	productID string
	skuCode   string
	reason    *inventorymodel.ReasonEntity

	cost       *float64
	skuName    string
	skuImage   string
	warehouse  *inventorymodel.WarehouseEntity
	sourceType string
	sourceRef  string
	remark     string
	operatorID string

	// operatorName 是操作人姓名快照，attachmentIDs 是本次变动凭证；两者都写进流水留痕。
	operatorName  string
	attachmentIDs []int64
}

type changeOutcome struct {
	batchID   string
	movements []*inventorymodel.MovementEntity

	variants map[string]string

	warehouses  map[string]*inventorymodel.WarehouseEntity
	reasonNames map[string]string
}

type stockPolicy int

const (
	stockPolicyExplicit stockPolicy = iota

	stockPolicyRestore
	stockPolicyReservedShipment
)

type changeMeta struct {
	reason        *inventorymodel.ReasonEntity
	sourceType    string
	sourceRef     string
	remark        string
	operatorID    string
	operatorName  string
	attachmentIDs []int64
}

func (s *Service) ChangeStock(ctx context.Context, req *inventorydto.ChangeStockReq) (res *inventorydto.StockChangeResp, err error) {
	return s.changeStockTracking(ctx, req, nil)
}

func (s *Service) ChangeStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq) (err error) {
	_, _, _, err = s.changeStockTrackingTx(ctx, tx, req, nil)
	return err
}

func (s *Service) ChangeStockTxWithBatch(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq) (batchID string, err error) {
	out, _, _, cerr := s.changeStockTrackingTx(ctx, tx, req, nil)
	if cerr != nil {
		return "", cerr
	}
	if out == nil {
		return "", nil
	}
	return out.batchID, nil
}

var _ inventorycontract.BatchStockWriter = (*Service)(nil)

func (s *Service) RestockStock(ctx context.Context, req *inventorydto.ChangeStockReq) (res *inventorydto.StockChangeResp, err error) {
	out, projectID, direction, err := s.changeStockTrackingPolicyTx(ctx, nil, req, nil, stockPolicyRestore)
	if err != nil {
		return nil, err
	}
	return s.finishChange(ctx, projectID, direction, out), nil
}

func (s *Service) RestockStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq) (err error) {
	_, _, _, err = s.changeStockTrackingPolicyTx(ctx, tx, req, nil, stockPolicyRestore)
	return err
}

func (s *Service) changeStockTracking(ctx context.Context, req *inventorydto.ChangeStockReq,
	trackOverride map[stockKey]bool) (res *inventorydto.StockChangeResp, err error) {
	out, projectID, direction, err := s.changeStockTrackingTx(ctx, nil, req, trackOverride)
	if err != nil {
		return nil, err
	}
	return s.finishChange(ctx, projectID, direction, out), nil
}

func (s *Service) changeStockTrackingTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq,
	trackOverride map[stockKey]bool) (out *changeOutcome, projectID, direction string, err error) {
	return s.changeStockTrackingPolicyTx(ctx, tx, req, trackOverride, stockPolicyExplicit)
}

func (s *Service) changeStockTrackingPolicyTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq,
	trackOverride map[stockKey]bool, policy stockPolicy) (out *changeOutcome, projectID, direction string, err error) {
	if req == nil {
		return nil, "", "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if direction, err = normalizeDirection(req.Direction); err != nil {
		return nil, "", "", err
	}
	if len(req.Lines) == 0 {
		return nil, "", "", inventoryenums.Err(inventoryenums.ErrStockLinesRequired)
	}
	if len(req.Lines) > maxBatchLines {
		return nil, "", "", inventoryenums.Err(inventoryenums.ErrStockLinesTooMany)
	}
	if projectID, err = s.resolveProjectID(ctx, req.ProjectID); err != nil {
		return nil, "", "", err
	}
	if tx != nil {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return nil, "", "", err
		}
		ctx = database.WithTxCtx(ctx, tx, projectID)
	}

	reason, err := s.resolveReason(ctx, projectID, req.ReasonCode, direction)
	if err != nil {
		return nil, "", "", err
	}
	meta := changeMeta{reason: reason, sourceType: req.SourceType, sourceRef: req.SourceRef,
		remark: req.Remark, operatorID: req.OperatorID, operatorName: req.OperatorName,
		attachmentIDs: req.AttachmentIDs}
	items, err := s.buildChangeItems(ctx, projectID, direction, req.WarehouseID, req.Lines, meta)
	if err != nil {
		return nil, "", "", err
	}
	if out, err = s.applyStockChangesOn(ctx, tx, projectID, items, trackOverride, policy, req.WeightedCost); err != nil {
		return nil, "", "", err
	}
	return out, projectID, direction, nil
}

func (s *Service) DeductStock(ctx context.Context, req *inventorydto.DeductStockReq) (res *inventorydto.StockChangeResp, err error) {
	out, projectID, err := s.deductStockTx(ctx, nil, req)
	if err != nil {
		return nil, err
	}
	return s.finishChange(ctx, projectID, inventoryenums.DirectionOut, out), nil
}

func (s *Service) DeductStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.DeductStockReq) (err error) {
	_, _, err = s.deductStockTx(ctx, tx, req)
	return err
}

func (s *Service) deductStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.DeductStockReq) (
	out *changeOutcome, projectID string, err error) {
	if req == nil {
		return nil, "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if len(req.Lines) == 0 {
		return nil, "", inventoryenums.Err(inventoryenums.ErrStockLinesRequired)
	}
	if len(req.Lines) > maxBatchLines {
		return nil, "", inventoryenums.Err(inventoryenums.ErrStockLinesTooMany)
	}
	if projectID, err = s.resolveProjectID(ctx, req.ProjectID); err != nil {
		return nil, "", err
	}
	if tx != nil {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return nil, "", err
		}
		ctx = database.WithTxCtx(ctx, tx, projectID)
	}
	reason, err := s.resolveReason(ctx, projectID, req.ReasonCode, inventoryenums.DirectionOut)
	if err != nil {
		return nil, "", err
	}
	meta := changeMeta{reason: reason, sourceType: req.SourceType, sourceRef: req.SourceRef,
		remark: req.Remark, operatorID: req.OperatorID, operatorName: req.OperatorName,
		attachmentIDs: req.AttachmentIDs}

	policy := stockPolicyExplicit
	if req.ReservationRef != "" {
		policy = stockPolicyReservedShipment
		if tx == nil {
			return nil, "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
		}
		claims := make([]inventorydto.ReserveStockLine, 0, len(req.Lines))
		for _, line := range req.Lines {
			claims = append(claims, inventorydto.ReserveStockLine{SKUCode: line.SKUCode, VariantID: line.VariantID, WarehouseID: line.WarehouseID, Quantity: line.Quantity})
		}
		if _, err := s.consumeReservationsTx(ctx, tx, projectID, "order", req.ReservationRef, claims, true); err != nil {
			return nil, "", err
		}
	}
	lines, aerr := s.assignDeductWarehouses(ctx, projectID, inventoryenums.DirectionOut, req.WarehouseID, req.Lines)
	if aerr != nil {
		return nil, "", aerr
	}
	items, err := s.buildChangeItems(ctx, projectID, inventoryenums.DirectionOut, req.WarehouseID, lines, meta)
	if err != nil {
		return nil, "", err
	}
	if out, err = s.applyStockChangesOn(ctx, tx, projectID, items, nil, policy, req.WeightedCost); err != nil {
		return nil, "", err
	}
	return out, projectID, nil
}

func (s *Service) ListMovements(ctx context.Context, req *inventorydto.ListMovementReq) (list []*inventorydto.MovementResp, err error) {
	filter, err := s.movementFilter(ctx, req)
	if err != nil {
		return nil, err
	}
	page, size := pagination.NormalizePageParams(req.Page, req.Size, movementDefaultPageSize, movementMaxPageSize)
	return s.movementRows(ctx, filter, page, size)
}

func (s *Service) movementRows(ctx context.Context, filter inventorymodel.MovementFilter, page, size int) ([]*inventorydto.MovementResp, error) {
	rows, err := s.m.ListMovementRows(ctx, filter, size, pagination.PageOffset(page, size))
	if err != nil {
		return nil, err
	}
	list := make([]*inventorydto.MovementResp, 0, len(rows))
	for _, r := range rows {
		list = append(list, toMovementResp(r))
	}
	return list, nil
}

func (s *Service) ListMovementsPage(ctx context.Context, req *inventorydto.ListMovementReq) (*inventorydto.MovementPageResp, error) {
	filter, err := s.movementFilter(ctx, req)
	if err != nil {
		return nil, err
	}
	// 汇总查询已含总条数，明细沿用同一组过滤条件。
	row, err := s.m.MovementTotals(ctx, filter)
	if err != nil {
		return nil, err
	}
	page, size := pagination.NormalizePageParams(req.Page, req.Size, 50, movementMaxPageSize)
	pg := pagination.NewPage(row.RowCount, page, size)
	result := &inventorydto.MovementPageResp{
		Pagination: pg, Page: pg.Page, Limit: size, Total: row.RowCount, List: []*inventorydto.MovementResp{},
		Totals: &inventorydto.MovementTotalsResp{InQty: row.InQty, OutQty: row.OutQty, AdjustQty: row.AdjustQty, Count: row.RowCount},
	}
	if row.RowCount > 0 {
		result.List, err = s.movementRows(ctx, filter, pg.Page, size)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *Service) movementFilter(ctx context.Context, req *inventorydto.ListMovementReq) (filter inventorymodel.MovementFilter, err error) {
	if req == nil {
		return filter, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	filter = inventorymodel.MovementFilter{
		WarehouseID:  strings.TrimSpace(req.WarehouseID),
		WarehouseIDs: utils.MergeTrimmed(req.WarehouseID, req.WarehouseIDs),
		ProductID:    strings.TrimSpace(req.ProductID),
		VariantID:    strings.TrimSpace(req.VariantID),
		SKUCode:      strings.TrimSpace(req.SKUCode),
		ReasonCode:   strings.TrimSpace(req.ReasonCode),
		ReasonCodes:  utils.MergeTrimmed(req.ReasonCode, req.ReasonCodes),
		SourceType:   strings.TrimSpace(req.SourceType),
		SourceRef:    strings.TrimSpace(req.SourceRef),
		BatchID:      strings.TrimSpace(req.BatchID),
	}
	if filter.Direction, err = normalizeDirectionOrEmpty(req.Direction); err != nil {
		return filter, err
	}

	if filter.TimeFrom, err = parseMovementTime(req.TimeFrom, false); err != nil {
		return filter, err
	}
	if filter.TimeTo, err = parseMovementTime(req.TimeTo, true); err != nil {
		return filter, err
	}
	if filter.TimeFrom != nil && filter.TimeTo != nil && filter.TimeTo.Before(*filter.TimeFrom) {
		return filter, inventoryenums.Err(inventoryenums.ErrMovementTimeRangeInvalid)
	}
	if filter.ProjectID, err = s.resolveProjectID(ctx, strings.TrimSpace(req.ProjectID)); err != nil {
		return filter, err
	}
	return filter, nil
}

func (s *Service) buildChangeItems(ctx context.Context, projectID, direction, defaultWarehouseID string,
	lines []inventorydto.StockChangeLineReq, meta changeMeta) (items []changeItem, err error) {
	// 1. 先校验行级基本合法性并解析仓库与库存键（仓库本地缓存，避免同仓重复查）。
	type resolvedLine struct {
		line      inventorydto.StockChangeLineReq
		variantID string
		quantity  int
		wh        *inventorymodel.WarehouseEntity
		key       stockKey
		cost      *float64
	}
	whCache := make(map[string]*inventorymodel.WarehouseEntity, 4)
	resolved := make([]resolvedLine, 0, len(lines))
	needProductVariantIDs := make([]string, 0, len(lines))
	skuCodes := make([]string, 0, len(lines))

	for i := range lines {
		line := lines[i]
		variantID := strings.TrimSpace(line.VariantID)
		// 仓库域只认 SKU 编码：SKU 非空即可定位库存行，变体仅作可选线索。
		if variantID == "" && strings.TrimSpace(line.SKUCode) == "" {
			return nil, inventoryenums.Err(inventoryenums.ErrStockVariantRequired)
		}
		quantity := line.Quantity
		switch direction {
		case inventoryenums.DirectionIn, inventoryenums.DirectionOut:
			if quantity <= 0 {
				return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
			}
		case inventoryenums.DirectionAdjust:
			if quantity < 0 {
				return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
			}
		}

		want := strings.TrimSpace(line.WarehouseID)
		if want == "" {
			want = defaultWarehouseID
		}
		wh, cached := whCache[want]
		if !cached {
			var werr error
			wh, werr = s.resolveWarehouse(ctx, projectID, want)
			if werr != nil {
				return nil, werr
			}
			whCache[want] = wh
		}

		key, serr := s.resolveLineStockKey(ctx, projectID, wh, variantID, line.SKUCode)
		if serr != nil {
			return nil, serr
		}
		cost, cerr := normalizeExplicitCost(line.CostPrice)
		if cerr != nil {
			return nil, cerr
		}
		if key.skuCode != "" {
			skuCodes = append(skuCodes, key.skuCode)
		}
		if strings.TrimSpace(line.ProductID) == "" && variantID != "" {
			needProductVariantIDs = append(needProductVariantIDs, variantID)
		}
		resolved = append(resolved, resolvedLine{
			line:      line,
			variantID: variantID,
			quantity:  quantity,
			wh:        wh,
			key:       key,
			cost:      cost,
		})
	}

	// 2. 循环外一次性批量取齐 SKU 主档与变体→商品映射（Fetch-First, Compute-Locally）。
	skuMap := map[string]*inventorymodel.SKUEntity{}
	if len(skuCodes) > 0 {
		if m, kerr := s.m.ListSKUsByCodes(ctx, projectID, skuCodes); kerr == nil && m != nil {
			skuMap = m
		}
	}
	byVariant := map[string]string{}
	if len(needProductVariantIDs) > 0 && s.refs != nil {
		if m, perr := s.refs.VariantProductIDs(ctx, projectID, needProductVariantIDs); perr == nil && m != nil {
			byVariant = m
		}
	}

	// 3. 纯内存 O(1) 组装变更明细。
	items = make([]changeItem, 0, len(resolved))
	for _, r := range resolved {
		skuName, skuImage := "", ""
		if sku, ok := skuMap[r.key.skuCode]; ok && sku != nil {
			skuName, skuImage = sku.Name, sku.ImageURL
		}
		productID := strings.TrimSpace(r.line.ProductID)
		if productID == "" && r.variantID != "" {
			productID = byVariant[r.variantID]
		}
		items = append(items, changeItem{
			key:           r.key,
			variantID:     r.variantID,
			direction:     direction,
			quantity:      r.quantity,
			cost:          r.cost,
			skuName:       skuName,
			skuImage:      skuImage,
			projectID:     r.wh.ProjectID,
			productID:     productID,
			skuCode:       r.key.skuCode,
			reason:        meta.reason,
			warehouse:     r.wh,
			sourceType:    meta.sourceType,
			sourceRef:     meta.sourceRef,
			remark:        meta.remark,
			operatorID:    meta.operatorID,
			operatorName:  meta.operatorName,
			attachmentIDs: meta.attachmentIDs,
		})
	}
	return items, nil
}

func (s *Service) resolveLineStockKey(ctx context.Context, projectID string, wh *inventorymodel.WarehouseEntity,
	variantID, raw string) (key stockKey, err error) {
	bare, berr := normalizeStockSKU(strings.TrimSpace(raw), wh.Code)
	if berr != nil {
		bare = ""
	}
	if bare != "" {
		return stockKey{warehouseID: wh.ID, skuCode: bare}, nil
	}
	row, gerr := s.m.GetStockByVariantWarehouse(ctx, variantID, wh.ID, projectID)
	if gerr == nil && row != nil {
		return stockKey{warehouseID: wh.ID, skuCode: strings.ToUpper(row.SKUCode)}, nil
	}
	if gerr != nil && !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return stockKey{}, gerr
	}

	if bare == "" && variantID != "" && s.refs != nil {
		codes, cerr := s.refs.VariantSKUCodes(ctx, projectID, []string{variantID})
		if cerr != nil {
			return stockKey{}, cerr
		}
		bare, _ = normalizeStockSKU(strings.TrimSpace(codes[variantID]), wh.Code)
	}
	if bare == "" {
		return stockKey{}, inventoryenums.Err(inventoryenums.ErrStockSKURequired)
	}
	return stockKey{warehouseID: wh.ID, skuCode: bare}, nil
}

func (s *Service) applyStockChangesOn(ctx context.Context, tx *gorm.DB, projectID string, items []changeItem,
	trackOverride map[stockKey]bool, policy stockPolicy, weighted bool) (out *changeOutcome, err error) {
	if tx != nil {
		return s.applyStockChangesTx(ctx, tx, projectID, items, trackOverride, policy, weighted)
	}
	err = s.m.Transaction(ctx, func(t *gorm.DB) error {
		var e error
		out, e = s.applyStockChangesTx(ctx, t, projectID, items, trackOverride, policy, weighted)
		return e
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) applyStockChangesTx(ctx context.Context, tx *gorm.DB, projectID string, items []changeItem,
	trackOverride map[stockKey]bool, policy stockPolicy, weighted bool) (out *changeOutcome, err error) {
	if len(items) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockLinesRequired)
	}
	now := time.Now().UTC()
	out = &changeOutcome{
		batchID:     uuid.NewString(),
		variants:    map[string]string{},
		warehouses:  map[string]*inventorymodel.WarehouseEntity{},
		reasonNames: map[string]string{},
	}
	for _, it := range items {
		if it.warehouse != nil {
			out.warehouses[it.key.warehouseID] = it.warehouse
		}
		if it.reason != nil {
			out.reasonNames[it.reason.Code] = it.reason.Name
		}
	}
	keys := uniqueSortedKeys(items)
	variantIDs := distinctVariantIDs(items)

	costs := explicitCosts(items)

	err = func() error {

		existing, lerr := s.m.ListStocksByVariantsTx(ctx, tx, variantIDs, projectID)
		if lerr != nil {
			return lerr
		}
		// 采购只认 SKU、可能无变体：再按 SKU 补查已有库存行，避免把已存在的行误判成新建。
		skuCodes := distinctLineSKUs(items)
		bySKU, skuErr := s.m.ListStockEntitiesBySKUsTx(ctx, tx, projectID, skuCodes)
		if skuErr != nil {
			return skuErr
		}
		existing = append(existing, bySKU...)
		byKey := make(map[stockKey]*inventorymodel.StockEntity, len(existing))
		meta := make(map[string]*inventorymodel.StockEntity, len(existing))
		for _, e := range existing {
			// 空 SKU 的行无法按 (仓, SKU) 定位，不能进 byKey（否则会与真实键错配）。
			if strings.TrimSpace(e.SKUCode) != "" {
				k := stockKey{warehouseID: e.WarehouseID, skuCode: strings.ToUpper(e.SKUCode)}
				if prev := byKey[k]; prev != nil && prev.ID != e.ID {
					return inventoryenums.Err(inventoryenums.ErrWarehouseSKUCodeTaken)
				}
				byKey[k] = e
			}
			if variantID := inventorymodel.PtrString(e.VariantID); variantID != "" {
				if _, ok := meta[variantID]; !ok {
					meta[variantID] = e
				}
			}
		}

		// 先收集所有缺失商品/变体线索的 keys，循环外各批量反查一次（不走逐条 N+1）。
		type pendingSpec struct {
			key       stockKey
			item      changeItem
			productID string
			variantID string
			skuCode   string
		}
		specs := make([]pendingSpec, 0, len(keys))
		needSKUCodes := make([]string, 0, len(keys))
		needVariantIDs := make([]string, 0, len(keys))
		for _, k := range keys {
			if _, ok := byKey[k]; ok {
				continue
			}
			item := firstItemOf(items, k)
			if item.direction == inventoryenums.DirectionOut {
				return inventoryenums.Err(inventoryenums.ErrStockNotFound)
			}
			productID, skuCode := item.productID, orString(item.skuCode, k.skuCode)
			variantID := item.variantID
			if src, ok := meta[variantID]; ok && productID == "" {
				productID = inventorymodel.PtrString(src.ProductID)
			}
			if productID == "" && variantID != "" {
				needVariantIDs = append(needVariantIDs, variantID)
			}
			if strings.TrimSpace(variantID) == "" && strings.TrimSpace(skuCode) != "" {
				needSKUCodes = append(needSKUCodes, skuCode)
			}
			specs = append(specs, pendingSpec{
				key: k, item: item, productID: productID, variantID: variantID, skuCode: skuCode,
			})
		}

		variantsBySKU := map[string][]string{}
		if len(needSKUCodes) > 0 && s.refs != nil {
			if m, rerr := s.refs.VariantIDsBySKUCodes(ctx, projectID, needSKUCodes); rerr == nil && m != nil {
				variantsBySKU = m
			}
		}
		for i := range specs {
			if strings.TrimSpace(specs[i].variantID) == "" && strings.TrimSpace(specs[i].skuCode) != "" {
				if ids := variantsBySKU[specs[i].skuCode]; len(ids) > 0 {
					specs[i].variantID = ids[0]
					if specs[i].productID == "" {
						needVariantIDs = append(needVariantIDs, specs[i].variantID)
					}
				}
			}
		}
		productByVariant := map[string]string{}
		if len(needVariantIDs) > 0 && s.refs != nil {
			if m, perr := s.refs.VariantProductIDs(ctx, projectID, needVariantIDs); perr == nil && m != nil {
				productByVariant = m
			}
		}

		pending := make([]*inventorymodel.StockEntity, 0, len(specs))
		for _, sp := range specs {
			productID := sp.productID
			if productID == "" && sp.variantID != "" {
				productID = productByVariant[sp.variantID]
			}
			// 仓库域只认 SKU：product_id / variant_id 仅作可选线索，缺省时库存行照常建。
			pending = append(pending, &inventorymodel.StockEntity{
				ID: uuid.NewString(), ProjectID: orString(sp.item.projectID, projectID),

				WarehouseID: sp.key.warehouseID,
				ProductID:   inventorymodel.StringPtr(productID),
				VariantID:   inventorymodel.StringPtr(sp.variantID),
				SKUCode:     sp.skuCode,

				TrackQuantity: false, Quantity: 0,
				Metadata: json.RawMessage("{}"), CreatedAt: now, UpdatedAt: now,
			})
		}
		if err := s.m.EnsureStocksTx(ctx, tx, pending); err != nil {
			return err
		}

		locked := make(map[stockKey]*inventorymodel.StockEntity, len(keys))
		for _, k := range keys {
			e, lerr := s.m.LockStockBySKUTx(ctx, tx, projectID, k.warehouseID, k.skuCode)
			if lerr != nil {
				return lerr
			}
			locked[k] = e
		}

		changed := make(map[stockKey]bool, len(keys))
		for _, it := range sortItems(items) {
			e := locked[it.key]
			if it.expectedStockID != "" {
				if e.ID != it.expectedStockID {
					return inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)
				}
				if !e.TrackQuantity || availableOf(e.Quantity, e.ReservedQuantity) < it.quantity {
					return inventoryenums.Err(inventoryenums.ErrStockNotEnough)
				}
			}
			if !e.TrackQuantity && it.direction == inventoryenums.DirectionOut {
				if it.sourceType == "purchase_return" || policy == stockPolicyReservedShipment {
					return inventoryenums.Err(inventoryenums.ErrStockInsufficient)
				}
				continue
			}

			if !e.TrackQuantity && policy == stockPolicyRestore {
				continue
			}
			before := e.Quantity
			var delta int
			switch it.direction {
			case inventoryenums.DirectionIn:
				delta = it.quantity
			case inventoryenums.DirectionOut:
				delta = -it.quantity
			case inventoryenums.DirectionAdjust:
				delta = it.quantity - before
			}
			after := before + delta
			if after < 0 {
				return inventoryenums.Err(inventoryenums.ErrStockInsufficient)
			}
			// 订单发货已在同一事务内核销本单预占，剩余预占一律不可动。
			if (it.direction == inventoryenums.DirectionOut || it.direction == inventoryenums.DirectionAdjust) && after < e.ReservedQuantity {
				return inventoryenums.Err(inventoryenums.ErrStockInsufficient)
			}
			switched := false
			if !e.TrackQuantity {
				e.TrackQuantity = true
				switched = true
			}
			if delta == 0 {

				if switched {
					changed[it.key] = true
				}
				continue
			}

			e.Quantity = after
			changed[it.key] = true
			out.variants[it.variantID] = e.SKUCode
			out.movements = append(out.movements, movementOf(it, e, before, after, delta, out.batchID, now))
		}
		for _, k := range keys {
			e := locked[k]

			if target, ok := trackOverride[k]; ok && target != e.TrackQuantity {
				e.TrackQuantity = target
				changed[k] = true
			}
			if !changed[k] {
				continue
			}

			if !e.TrackQuantity && e.Quantity != 0 {
				return inventoryenums.Err(inventoryenums.ErrStockUntrackedQuantity)
			}
			if err := s.m.UpdateStockQuantityAndTrackingTx(ctx, tx, e.ID,
				e.Quantity, e.TrackQuantity, now); err != nil {
				return err
			}
		}

		if err := s.writeStockCostsTx(ctx, tx, items, keys, locked, costs, weighted, now); err != nil {
			return err
		}
		if err := s.m.CreateMovementsTx(ctx, tx, out.movements); err != nil {
			return err
		}
		// 手工入库/盘盈自动建批，手工出库/盘亏自动按 FIFO 扣批；采购/调拨/出库单/退货入库由对应业务显式维护批次，避免重复。
		for _, mv := range out.movements {
			if mv == nil || mv.Delta == 0 || isExternallyBatchManagedSource(mv.SourceType) {
				continue
			}
			if mv.Delta > 0 {
				var unitCost float64
				if mv.UnitCost != nil {
					unitCost = *mv.UnitCost
				}
				if _, berr := s.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
					ProjectID:    mv.ProjectID,
					WarehouseID:  mv.WarehouseID,
					StockID:      inventorymodel.PtrString(mv.StockID),
					SKUCode:      mv.SKUCode,
					SourceType:   batchSourceManual,
					SourceRef:    orString(mv.SourceRef, mv.BatchID),
					ReceivedAt:   now,
					Quantity:     mv.Delta,
					Currency:     defaultCostCurrency,
					UnitCost:     unitCost,
					BaseUnitCost: unitCost,
					Remark:       mv.Remark,
					OperatorID:   mv.OperatorID,
					OperatorName: mv.OperatorName,
				}); berr != nil {
					return berr
				}
			} else {
				action := batchActionAdjustOut
				if mv.SourceType == inventoryenums.MovementSourceOrderShipment {
					action = batchActionOutbound
				}
				if _, berr := s.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
					ProjectID:    mv.ProjectID,
					WarehouseID:  mv.WarehouseID,
					SKUCode:      mv.SKUCode,
					ActionType:   action,
					RefType:      orString(mv.SourceType, "stock_change"),
					RefID:        orString(mv.SourceRef, mv.BatchID),
					Quantity:     -mv.Delta,
					Remark:       mv.Remark,
					OperatorID:   mv.OperatorID,
					OperatorName: mv.OperatorName,
				}); berr != nil {
					return berr
				}
			}
		}
		return nil
	}()
	if err != nil {
		return nil, err
	}
	return out, nil
}

// writeStockCostsTx 回写库存成本：只对入库/盘点调整生效，出库流水（如采购退货）绝不覆写全仓加权平均成本；
// 加权调用按移动加权平均合并，避免高价进货冲掉旧成本。
func (s *Service) writeStockCostsTx(ctx context.Context, tx *gorm.DB, items []changeItem,
	keys []stockKey, locked map[stockKey]*inventorymodel.StockEntity,
	costs map[stockKey]float64, weighted bool, now time.Time) error {
	for _, k := range keys {
		cost, ok := costs[k]
		if !ok {
			continue
		}
		if !hasCostUpdatingDirection(items, k) {
			continue
		}
		prev := locked[k]
		final := cost
		if weighted {
			inQty, inCost, ok := weightedInboundCost(items, k)
			if ok {
				final = movingAverageUnitCost(qtyBeforeOf(prev, items, k), prev.CostPrice, inQty, inCost)
			} else {
				final = movingAverageUnitCost(qtyBeforeOf(prev, items, k), prev.CostPrice, inboundQuantityOf(items, k), cost)
			}
		}
		if err := s.m.UpdateStockCostTx(ctx, tx, prev.ID, final, now); err != nil {
			return err
		}
		prev.CostPrice = &final
	}
	return nil
}

func hasCostUpdatingDirection(items []changeItem, k stockKey) bool {
	for _, it := range items {
		if it.key == k && it.direction != inventoryenums.DirectionOut {
			return true
		}
	}
	return false
}

func (s *Service) finishChange(ctx context.Context, projectID, direction string, out *changeOutcome) *inventorydto.StockChangeResp {
	resp := &inventorydto.StockChangeResp{
		BatchID:   out.batchID,
		Direction: direction,
		Movements: make([]*inventorydto.MovementResp, 0, len(out.movements)),
	}
	for _, m := range out.movements {
		item := toMovementRespFromEntity(m)
		item.ReasonName = out.reasonNames[m.ReasonCode]
		if wh := out.warehouses[m.WarehouseID]; wh != nil {
			item.WarehouseCode, item.WarehouseName = wh.Code, wh.Name
		}
		resp.Movements = append(resp.Movements, item)
	}
	return resp
}

func movementOf(it changeItem, e *inventorymodel.StockEntity, before, after, delta int, batchID string, now time.Time) *inventorymodel.MovementEntity {
	m := &inventorymodel.MovementEntity{
		ID: utils.NewTimeOrderedID(), ProjectID: e.ProjectID, WarehouseID: e.WarehouseID,
		ProductID: e.ProductID, VariantID: e.VariantID,
		SKUCode:   e.SKUCode,
		Direction: it.direction, Quantity: abs(delta), Delta: delta,
		QuantityBefore: before, QuantityAfter: after,

		StockID: &e.ID,

		StockName:     it.skuName,
		StockImageURL: it.skuImage,
		SourceType:    it.sourceType, SourceRef: it.sourceRef,
		Remark: it.remark, OperatorID: it.operatorID, OperatorName: it.operatorName,
		AttachmentIDs: attachmentIDsJSON(it.attachmentIDs),
		BatchID:       batchID, CreatedAt: now,
	}
	if it.reason != nil {
		code, id := it.reason.Code, it.reason.ID
		m.ReasonCode, m.ReasonID = code, &id
	}

	switch {
	case it.cost != nil:
		value := *it.cost
		m.UnitCost = &value
	case e.CostPrice != nil:
		value := *e.CostPrice
		m.UnitCost = &value
	}
	if it.sourceType == inventoryenums.MovementSourceTransfer && m.UnitCost != nil {
		total := float64(delta) * (*m.UnitCost)
		m.TotalCost = &total
	}
	return m
}

// attachmentIDsJSON 把凭证 id 收成 JSONB 数组；空集合落空数组，不落 null。
// decodeAttachmentIDs 把流水的 JSONB 凭证数组读回 id 列表；坏值按空处理，不让一条历史行打断整页。
func decodeAttachmentIDs(raw json.RawMessage) []int64 {
	if len(raw) == 0 {
		return []int64{}
	}
	out := make([]int64, 0, 4)
	if err := json.Unmarshal(raw, &out); err != nil {
		return []int64{}
	}
	return out
}

func attachmentIDsJSON(ids []int64) json.RawMessage {
	clean := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			clean = append(clean, id)
		}
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return json.RawMessage("[]")
	}
	return raw
}

// qtyBeforeOf 还原「本次变动之前」该货行的在库量。
// 变更循环已把 e.Quantity 改成变动后的值，这里按方向把本次数量退回去；
// 调整方向的 quantity 是目标绝对量，退回无意义，直接取变动后的值（调整通常不带显式成本）。
func qtyBeforeOf(e *inventorymodel.StockEntity, items []changeItem, k stockKey) int {
	qty := e.Quantity
	for _, it := range items {
		if it.key != k {
			continue
		}
		switch it.direction {
		case inventoryenums.DirectionIn:
			qty -= it.quantity
		case inventoryenums.DirectionOut:
			qty += it.quantity
		}
	}
	return qty
}

// inboundQuantityOf 汇总本次该货行的入库件数（只有入库参与加权分母）。
func inboundQuantityOf(items []changeItem, k stockKey) int {
	n := 0
	for _, it := range items {
		if it.key == k && it.direction == inventoryenums.DirectionIn {
			n += it.quantity
		}
	}
	return n
}

// weightedInboundCost 按同批次同 (仓, SKU) 所有带单价入库行计算加权入库总量与均价。
func weightedInboundCost(items []changeItem, k stockKey) (qty int, unitCost float64, ok bool) {
	var total float64
	for _, it := range items {
		if it.key == k && it.direction == inventoryenums.DirectionIn && it.cost != nil && it.quantity > 0 {
			qty += it.quantity
			total += float64(it.quantity) * (*it.cost)
		}
	}
	if qty <= 0 {
		return 0, 0, false
	}
	return qty, total / float64(qty), true
}

// movingAverageUnitCost 计算移动加权平均单位成本。
// 旧在库 <= 0 或旧价为空 = 没有可加权基数，直接取本次入库价。
func movingAverageUnitCost(prevQty int, prevCost *float64, inQty int, inCost float64) float64 {
	if prevQty <= 0 || prevCost == nil || *prevCost < 0 || inQty <= 0 {
		return inCost
	}
	total := float64(prevQty)*(*prevCost) + float64(inQty)*inCost
	return total / float64(prevQty+inQty)
}

func uniqueSortedKeys(items []changeItem) []stockKey {
	seen := make(map[stockKey]bool, len(items))
	keys := make([]stockKey, 0, len(items))
	for _, it := range items {
		if seen[it.key] {
			continue
		}
		seen[it.key] = true
		keys = append(keys, it.key)
	}
	slices.SortFunc(keys, func(a, b stockKey) int {
		return cmp.Or(cmp.Compare(a.warehouseID, b.warehouseID), cmp.Compare(a.skuCode, b.skuCode))
	})
	return keys
}

func sortItems(items []changeItem) []changeItem {
	out := make([]changeItem, len(items))
	copy(out, items)
	slices.SortStableFunc(out, func(a, b changeItem) int {
		return cmp.Or(cmp.Compare(a.key.warehouseID, b.key.warehouseID), cmp.Compare(a.key.skuCode, b.key.skuCode))
	})
	return out
}

func distinctVariantIDs(items []changeItem) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, it := range items {
		if seen[it.variantID] {
			continue
		}
		seen[it.variantID] = true
		out = append(out, it.variantID)
	}
	return out
}

func firstItemOf(items []changeItem, k stockKey) changeItem {
	for _, it := range items {
		if it.key == k {
			return it
		}
	}
	return changeItem{}
}

func normalizeExplicitCost(raw *float64) (out *float64, err error) {
	if raw == nil {
		return nil, nil
	}
	value := *raw
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockCostInvalid)
	}
	return &value, nil
}

func explicitCosts(items []changeItem) map[stockKey]float64 {
	out := make(map[stockKey]float64)
	for _, it := range items {
		if it.cost != nil {
			out[it.key] = *it.cost
		}
	}
	return out
}

func normalizeDirection(direction string) (out string, err error) {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case inventoryenums.DirectionIn:
		return inventoryenums.DirectionIn, nil
	case inventoryenums.DirectionOut:
		return inventoryenums.DirectionOut, nil
	case inventoryenums.DirectionAdjust:
		return inventoryenums.DirectionAdjust, nil
	default:
		return "", inventoryenums.Err(inventoryenums.ErrStockDirectionInvalid)
	}
}

func normalizeDirectionOrEmpty(direction string) (out string, err error) {
	if strings.TrimSpace(direction) == "" {
		return "", nil
	}
	return normalizeDirection(direction)
}

func parseMovementTime(raw string, endOfDay bool) (out *time.Time, err error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, nil
	}
	for _, layout := range []string{utils.LayoutDay, utils.LayoutSecond, "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		t, terr := time.ParseInLocation(layout, value, sitetz.Location())
		if terr != nil {
			continue
		}
		if endOfDay && layout == utils.LayoutDay {
			t = t.Add(24*time.Hour - time.Second)
		}
		return &t, nil
	}
	return nil, inventoryenums.Err(inventoryenums.ErrMovementTimeRangeInvalid)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func orString(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return primary
	}
	return fallback
}

func toMovementResp(r *inventorymodel.MovementRow) *inventorydto.MovementResp {
	resp := &inventorydto.MovementResp{
		ID: r.ID, ProjectID: r.ProjectID, WarehouseID: r.WarehouseID,
		WarehouseCode: r.WarehouseCode, WarehouseName: r.WarehouseName,
		ProductID: inventorymodel.PtrString(r.ProductID), VariantID: inventorymodel.PtrString(r.VariantID), SKUCode: r.SKUCode,
		Direction: r.Direction, Quantity: r.Quantity, Delta: r.Delta,
		QuantityBefore: r.QuantityBefore, QuantityAfter: r.QuantityAfter,
		ReasonCode: r.ReasonCode, ReasonName: r.ReasonName,
		StockID:   inventorymodel.PtrString(r.StockID),
		StockName: r.StockName, StockImageURL: r.StockImageURL,
		SourceType: r.SourceType, SourceRef: r.SourceRef,
		Remark: r.Remark, OperatorID: r.OperatorID, OperatorName: r.OperatorName,
		AttachmentIDs: decodeAttachmentIDs(r.AttachmentIDs), BatchID: r.BatchID,

		UnitCost:  r.UnitCost,
		CreatedAt: r.CreatedAt.Format(time.RFC3339),
	}
	if r.ReasonID != nil {
		resp.ReasonID = strconv.FormatInt(*r.ReasonID, 10)
	}
	return resp
}

func toMovementRespFromEntity(m *inventorymodel.MovementEntity) *inventorydto.MovementResp {
	resp := &inventorydto.MovementResp{
		ID: m.ID, ProjectID: m.ProjectID, WarehouseID: m.WarehouseID,
		ProductID: inventorymodel.PtrString(m.ProductID), VariantID: inventorymodel.PtrString(m.VariantID), SKUCode: m.SKUCode,
		Direction: m.Direction, Quantity: m.Quantity, Delta: m.Delta,
		QuantityBefore: m.QuantityBefore, QuantityAfter: m.QuantityAfter,
		ReasonCode: m.ReasonCode,
		StockID:    inventorymodel.PtrString(m.StockID),
		StockName:  m.StockName, StockImageURL: m.StockImageURL,
		SourceType: m.SourceType, SourceRef: m.SourceRef,
		Remark: m.Remark, OperatorID: m.OperatorID, OperatorName: m.OperatorName,
		AttachmentIDs: decodeAttachmentIDs(m.AttachmentIDs), BatchID: m.BatchID,
		UnitCost:  m.UnitCost,
		CreatedAt: m.CreatedAt.Format(time.RFC3339),
	}
	if m.ReasonID != nil {
		resp.ReasonID = strconv.FormatInt(*m.ReasonID, 10)
	}
	return resp
}

const maxReasonCodeLen = 32

const reasonI18nPrefix = "inventory.reason."

func customReasonKey(projectID, code string) string {
	return reasonI18nPrefix + "custom." + strings.ToLower(strings.TrimSpace(projectID)) + "." + strings.ToLower(code)
}

const reasonTextCategory = "inventory"

// customReasonLangs 是自定义原因名称写入的语言集合。
// 原因名称是运营输入的业务事实，不是界面词条：中英两种后台语言都要能读到同一份名称，
// 否则英文后台会退化成原因 code。
var customReasonLangs = []string{"zh-CN", "en-US"}

func saveReasonText(ctx context.Context, key, text string) (err error) {
	for _, lang := range customReasonLangs {
		if serr := i18n.SaveEntry(ctx, i18n.Entry{
			Key:      key,
			Lang:     lang,
			Value:    text,
			Category: reasonTextCategory,
			Remark:   "internal/module/inventory/service/inventory_change.go",
		}); serr != nil {
			return serr
		}
	}
	return nil
}

func writeReasonText(ctx context.Context, key, text string) (ok bool) {
	if err := saveReasonText(ctx, key, text); err != nil {
		logger.Scene("inventory").With("key", key).With("err", err).Warn("变动原因文案写入 sys_i18n 失败")
		return false
	}
	return true
}

func (s *Service) ListReasons(ctx context.Context, req *inventorydto.ListReasonReq) (list []*inventorydto.ReasonResp, err error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	filter := inventorymodel.ReasonFilter{
		Keyword:         strings.TrimSpace(req.Keyword),
		IncludeDisabled: req.IncludeDisabled,
	}
	if filter.Direction, err = normalizeDirectionOrEmpty(req.Direction); err != nil {
		return nil, err
	}
	if filter.ProjectID, err = s.resolveProjectID(ctx, strings.TrimSpace(req.ProjectID)); err != nil {
		return nil, err
	}
	rows, err := s.m.ListReasons(ctx, filter)
	if err != nil {
		return nil, err
	}
	list = make([]*inventorydto.ReasonResp, 0, len(rows))
	for _, r := range rows {
		list = append(list, toReasonResp(r))
	}
	return list, nil
}

func (s *Service) CreateReason(ctx context.Context, req *inventorydto.CreateReasonReq) (res *inventorydto.ReasonResp, err error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonNameRequired)
	}
	code, err := normalizeReasonCode(req.Code)
	if err != nil {
		return nil, err
	}
	direction, err := normalizeDirection(req.Direction)
	if err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonDirectionInvalid)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}

	if taken, cerr := s.m.ReasonCodeExists(ctx, projectID, code, 0); cerr != nil {
		return nil, cerr
	} else if taken {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonCodeTaken)
	}

	key := customReasonKey(projectID, code)
	writeReasonText(ctx, key, name)
	now := time.Now().UTC()
	pid := projectID
	e := &inventorymodel.ReasonEntity{
		ProjectID: &pid, Code: code, Name: key, Direction: direction,
		IsBuiltin: false, Status: inventoryenums.StatusActive, Sort: req.Sort,
		CreateTime: now, UpdatedAt: now,
	}
	if err = s.m.CreateReason(ctx, e); err != nil {
		return nil, err
	}
	return toReasonResp(e), nil
}

func (s *Service) editableReason(ctx context.Context, project, id string) (*inventorymodel.ReasonEntity, error) {
	rid, perr := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if perr != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonNotFound)
	}
	projectID, err := s.resolveProjectID(ctx, project)
	if err != nil {
		return nil, err
	}
	e, err := s.m.GetReason(ctx, rid, projectID)
	if err != nil {
		return nil, mapReasonNotFound(err)
	}

	if e.IsBuiltin || e.ProjectID == nil || *e.ProjectID != projectID {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonBuiltin)
	}
	return e, nil
}

func (s *Service) EditableReason(ctx context.Context, project, id string) (*inventorydto.ReasonResp, error) {
	e, err := s.editableReason(ctx, project, id)
	if err != nil {
		return nil, err
	}
	return toReasonResp(e), nil
}

func (s *Service) UpdateReason(ctx context.Context, req *inventorydto.UpdateReasonReq) (res *inventorydto.ReasonResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	e, err := s.editableReason(ctx, req.ProjectID, req.ID)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, inventoryenums.Err(inventoryenums.ErrReasonNameRequired)
		}

	}
	if req.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*req.Status))
		if status != inventoryenums.StatusActive && status != inventoryenums.StatusDisabled {
			return nil, inventoryenums.Err(inventoryenums.ErrReasonStatusInvalid)
		}
		e.Status = status
	}
	if req.Sort != nil {
		e.Sort = *req.Sort
	}
	e.UpdatedAt = time.Now().UTC()
	if err = s.m.UpdateReason(ctx, e, req.Status != nil, req.Sort != nil); err != nil {
		return nil, mapReasonNotFound(err)
	}
	if req.Name != nil {
		writeReasonText(ctx, e.Name, strings.TrimSpace(*req.Name))
	}
	return toReasonResp(e), nil
}

// DeleteReason 删除自定义变动原因：内置原因与已被流水引用的原因都拒绝，避免流水失去原因溯源。
func (s *Service) DeleteReason(ctx context.Context, req *inventorydto.DeleteReasonReq) (err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	rid, perr := strconv.ParseInt(strings.TrimSpace(req.ID), 10, 64)
	if perr != nil {
		return inventoryenums.Err(inventoryenums.ErrReasonNotFound)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		e, gerr := s.m.GetReasonTx(ctx, tx, rid, projectID)
		if gerr != nil {
			return mapReasonNotFound(gerr)
		}
		if e.IsBuiltin {
			return inventoryenums.Err(inventoryenums.ErrReasonBuiltin)
		}
		used, cerr := s.m.CountMovementsByReasonTx(ctx, tx, projectID, rid)
		if cerr != nil {
			return cerr
		}
		if used > 0 {
			return inventoryenums.Err(inventoryenums.ErrReasonInUse)
		}
		return s.m.DeleteReasonTx(ctx, tx, rid, projectID)
	})
}

func (s *Service) resolveReason(ctx context.Context, projectID, code, direction string) (r *inventorymodel.ReasonEntity, err error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrStockReasonRequired)
	}
	e, ferr := s.m.FindReasonByCode(ctx, projectID, code)
	if ferr != nil {
		return nil, mapReasonNotFound(ferr)
	}
	if e.Direction != direction {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonDirectionMismatch)
	}
	return e, nil
}

func normalizeReasonCode(code string) (out string, err error) {
	out = strings.ToLower(strings.TrimSpace(code))
	if out == "" {
		return "", inventoryenums.Err(inventoryenums.ErrReasonCodeRequired)
	}
	if len(out) > maxReasonCodeLen {
		return "", inventoryenums.Err(inventoryenums.ErrReasonCodeInvalid)
	}
	for _, r := range out {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '_':
		default:
			return "", inventoryenums.Err(inventoryenums.ErrReasonCodeInvalid)
		}
	}
	return out, nil
}

func mapReasonNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return inventoryenums.Err(inventoryenums.ErrReasonNotFound)
	}
	return err
}

// nextInventoryStatus 仅对启用和停用两种已知状态提供切换操作。
func nextInventoryStatus(status string) string {
	switch status {
	case inventoryenums.StatusActive:
		return inventoryenums.StatusDisabled
	case inventoryenums.StatusDisabled:
		return inventoryenums.StatusActive
	default:
		return ""
	}
}

func toReasonResp(e *inventorymodel.ReasonEntity) *inventorydto.ReasonResp {
	if e == nil {
		return nil
	}
	resp := &inventorydto.ReasonResp{
		ID: strconv.FormatInt(e.ID, 10), Code: e.Code, Name: e.Name, Direction: e.Direction,
		IsBuiltin: e.IsBuiltin, Status: e.Status, Sort: e.Sort,
		CreatedAt: e.CreateTime.Format(time.RFC3339), UpdatedAt: e.UpdatedAt.Format(time.RFC3339),
	}
	if e.ProjectID != nil {
		resp.ProjectID = *e.ProjectID
		resp.CanEdit = !e.IsBuiltin && resp.ProjectID != ""
		if resp.CanEdit {
			resp.NextStatus = nextInventoryStatus(e.Status)
		}
	}
	return resp
}

// BulkUpdateReasonStatus 在一个事务里批量改原因启停：任一失败整批回滚。
func (s *Service) BulkUpdateReasonStatus(ctx context.Context, req *inventorydto.BulkReasonStatusReq) error {
	if req == nil || len(req.IDs) == 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != inventoryenums.StatusActive && status != inventoryenums.StatusDisabled {
		return inventoryenums.Err(inventoryenums.ErrReasonStatusInvalid)
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		if len(req.IDs) > bulkids.MaxIDs {
			return &bulkids.IDsError{Count: len(req.IDs), Max: bulkids.MaxIDs}
		}
		ids := make([]int64, 0, len(req.IDs))
		seen := make(map[int64]bool, len(req.IDs))
		for _, raw := range req.IDs {
			id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if err != nil || id <= 0 || seen[id] {
				return inventoryenums.Err(inventoryenums.ErrInvalidParam)
			}
			seen[id] = true
			ids = append(ids, id)
		}
		rows, err := s.m.LockReasonsTx(ctx, tx, projectID, ids)
		if err != nil {
			return err
		}
		byID := make(map[int64]inventorymodel.ReasonEntity, len(rows))
		for _, row := range rows {
			byID[row.ID] = row
		}
		var blocked []facing.BlockedItem
		for _, id := range ids {
			row, ok := byID[id]
			item := facing.BlockedItem{ID: strconv.FormatInt(id, 10), Name: row.Code}
			switch {
			case !ok:
				item.ReasonKey = inventoryenums.ErrReasonNotFound
			case row.IsBuiltin || row.ProjectID == nil:
				item.ReasonKey = inventoryenums.ErrReasonBuiltin
			case nextInventoryStatus(row.Status) == "":
				item.ReasonKey = inventoryenums.ErrReasonStatusInvalid
			default:
				continue
			}
			blocked = append(blocked, item)
		}
		if len(blocked) > 0 {
			return facing.WithBlockedItems(inventoryenums.Err(blocked[0].ReasonKey), blocked)
		}
		n, err := s.m.UpdateReasonStatusesTx(ctx, tx, projectID, ids, status, time.Now().UTC())
		if err != nil {
			return err
		}
		if n != int64(len(ids)) {
			return inventoryenums.Err(inventoryenums.ErrReasonNotFound)
		}
		return nil
	})
}

// BulkDeleteReasons 整批删除可用的自定义变动原因。
func (s *Service) BulkDeleteReasons(ctx context.Context, req *inventorydto.DeleteReasonsReq) error {
	if req == nil {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	ids, err := bulkids.Normalize(req.IDs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	// 同一数字的不同写法必须取得相同的行锁顺序。
	for i, raw := range ids {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			ids[i] = strconv.FormatInt(id, 10)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		var blocked []facing.BlockedItem
		var rejected error
		deletable := make([]int64, 0, len(ids))
		for _, raw := range ids {
			id, err := strconv.ParseInt(raw, 10, 64)
			item := facing.BlockedItem{ID: raw}
			if err != nil || id <= 0 {
				item.ReasonKey = inventoryenums.ErrInvalidParam
			} else {
				row, err := s.m.GetReasonTx(ctx, tx, id, projectID)
				switch {
				case errors.Is(err, gorm.ErrRecordNotFound):
					item.ReasonKey = inventoryenums.ErrReasonNotFound
				case err != nil:
					return err
				case row.IsBuiltin:
					item.Name, item.ReasonKey = row.Code, inventoryenums.ErrReasonBuiltin
				default:
					used, err := s.m.CountMovementsByReasonTx(ctx, tx, projectID, id)
					if err != nil {
						return err
					}
					if used > 0 {
						item.Name, item.ReasonKey = row.Code, inventoryenums.ErrReasonInUse
					} else {
						deletable = append(deletable, id)
					}
				}
			}
			if item.ReasonKey != "" {
				blocked = append(blocked, item)
				if rejected == nil {
					rejected = inventoryenums.Err(item.ReasonKey)
				}
			}
		}
		if rejected != nil {
			return facing.WithBlockedItems(rejected, blocked)
		}
		for _, id := range deletable {
			if err := s.m.DeleteReasonTx(ctx, tx, id, projectID); err != nil {
				return err
			}
		}
		return nil
	})
}

func distinctLineSKUs(items []changeItem) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, it := range items {
		v := strings.TrimSpace(it.skuCode)
		if v == "" || seen[v] {
			continue
		}
		seen[strings.ToUpper(v)] = true
		out = append(out, strings.ToUpper(v))
	}
	return out
}

// AdjustmentOptions 按预选方向过滤可用于当前库存变动的启用原因。
func AdjustmentOptions(rows []inventorydto.ReasonRowResp, direction string) ([]inventorydto.OptionResp, []inventorydto.ReasonRowResp) {
	direction = strings.TrimSpace(direction)
	directions := []inventorydto.OptionResp{{Value: inventoryenums.DirectionIn}, {Value: inventoryenums.DirectionAdjust}, {Value: inventoryenums.DirectionOut}}
	for _, opt := range directions {
		if opt.Value == direction {
			directions = []inventorydto.OptionResp{opt}
			break
		}
	}
	reasons := make([]inventorydto.ReasonRowResp, 0, len(rows))
	for _, row := range rows {
		if row.Status != inventoryenums.StatusActive || (direction != "" && direction != row.Direction) {
			continue
		}
		switch row.Direction {
		case inventoryenums.DirectionIn, inventoryenums.DirectionOut, inventoryenums.DirectionAdjust:
			reasons = append(reasons, row)
		}
	}
	return directions, reasons
}
