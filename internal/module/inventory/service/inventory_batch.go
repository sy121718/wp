package inventoryservice

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

var _ inventorycontract.BatchInventoryPort = (*Service)(nil)

const (
	batchStatusActive   = "active"
	batchStatusDepleted = "depleted"

	batchSourcePurchase  = "purchase"
	batchSourceTransfer  = "transfer"
	batchSourceManual    = "manual"
	batchSourceImport    = "import"
	batchSourceReturn    = "return"
	batchSourceReconcile = "reconcile"

	batchActionInbound        = "inbound"
	batchActionOutbound       = "outbound"
	batchActionReturnIn       = "return_in"
	batchActionReverseIn      = "reverse_in"
	batchActionPurchaseReturn = "purchase_return"
	batchActionTransferOut    = "transfer_out"
	batchActionTransferIn     = "transfer_in"
	batchActionAdjustOut      = "adjust_out"
	batchActionAdjustIn       = "adjust_in"

	adjustTypeOutboundReverse = "outbound_reverse"
	adjustTypeOrderCostAdjust = "order_cost_adjust"
	adjustTypeBatchReconcile  = "batch_reconcile"
)

// CreateInboundBatchTx 在事务内生成唯一批次号 BAT-YYYYMMDD-XXXXXX，写入批次主表与 inbound 追溯流水。
func (s *Service) CreateInboundBatchTx(ctx context.Context, tx *gorm.DB, req *inventorydto.CreateInboundBatchReq) (*inventorydto.InventoryBatchItemResp, error) {
	if tx == nil || req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if req.Quantity <= 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
	}
	warehouseID := strings.TrimSpace(req.WarehouseID)
	if _, err := uuid.Parse(warehouseID); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	skuCode := strings.ToUpper(strings.TrimSpace(req.SKUCode))
	if skuCode == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrStockSKURequired)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		var err error
		if projectID, err = s.resolveProjectID(ctx, req.ProjectID); err != nil {
			return nil, err
		}
	}
	sourceType, err := normalizeBatchSourceType(req.SourceType)
	if err != nil {
		return nil, err
	}
	if err := validateNonNegativeCost(req.UnitCost); err != nil {
		return nil, err
	}
	if err := validateNonNegativeCost(req.UnitFreight); err != nil {
		return nil, err
	}
	if err := validateNonNegativeCost(req.BaseUnitCost); err != nil {
		return nil, err
	}
	if req.FXRate != nil && (math.IsNaN(*req.FXRate) || math.IsInf(*req.FXRate, 0) || *req.FXRate <= 0) {
		return nil, inventoryenums.Err(inventoryenums.ErrStockFXRateInvalid)
	}

	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}
	stockID := strings.TrimSpace(req.StockID)
	if stockID == "" {
		st, lerr := s.m.LockStockBySKUTx(ctx, tx, projectID, warehouseID, skuCode)
		if lerr != nil {
			return nil, mapStockNotFound(lerr)
		}
		stockID = st.ID
	}

	now := time.Now().UTC()
	receivedAt := req.ReceivedAt.UTC()
	if receivedAt.IsZero() {
		receivedAt = now
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = defaultCostCurrency
	}
	baseUnitCost := computeBatchBaseUnitCost(req.UnitCost, req.UnitFreight, req.BaseUnitCost, req.FXRate)

	batchID := uuid.NewString()
	batchNo := newBatchNo(receivedAt)
	entity := &inventorymodel.BatchEntity{
		ID:                batchID,
		ProjectID:         projectID,
		WarehouseID:       warehouseID,
		StockID:           stockID,
		SKUCode:           skuCode,
		BatchNo:           batchNo,
		SourceType:        sourceType,
		SourceRef:         strings.TrimSpace(req.SourceRef),
		ReceivedAt:        receivedAt,
		InitialQuantity:   req.Quantity,
		RemainingQuantity: req.Quantity,
		Currency:          currency,
		FXRate:            req.FXRate,
		UnitCost:          roundCost4(req.UnitCost),
		UnitFreight:       roundCost4(req.UnitFreight),
		BaseUnitCost:      baseUnitCost,
		Status:            batchStatusActive,
		Remark:            strings.TrimSpace(req.Remark),
		OperatorID:        strings.TrimSpace(req.OperatorID),
		OperatorName:      strings.TrimSpace(req.OperatorName),
		CreateTime:        now,
		UpdateTime:        now,
	}
	if err := s.m.CreateBatchTx(ctx, tx, entity); err != nil {
		return nil, err
	}

	allocAction := batchActionInbound
	if sourceType == batchSourceTransfer {
		allocAction = batchActionTransferIn
	}
	alloc := &inventorymodel.BatchAllocationEntity{
		ID:            uuid.NewString(),
		ProjectID:     projectID,
		BatchID:       entity.ID,
		WarehouseID:   warehouseID,
		SKUCode:       skuCode,
		ActionType:    allocAction,
		RefType:       sourceType,
		RefID:         orString(strings.TrimSpace(req.SourceRef), entity.ID),
		RefItemID:     "",
		Quantity:      req.Quantity,
		UnitCost:      entity.UnitCost,
		BaseUnitCost:  entity.BaseUnitCost,
		TotalBaseCost: roundCost4(entity.BaseUnitCost * float64(req.Quantity)),
		Remark:        entity.Remark,
		OperatorID:    entity.OperatorID,
		OperatorName:  entity.OperatorName,
		CreateTime:    now,
	}
	if err := s.m.CreateBatchAllocationsTx(ctx, tx, []*inventorymodel.BatchAllocationEntity{alloc}); err != nil {
		return nil, err
	}

	return batchEntityToResp(entity, ""), nil
}

// DeductBatchTx 在事务内加行锁按指定批次或最早入库时间 (FIFO) 扣减批次余量；
// 若存量老数据批次总余量不足，优先扣完可用批次并以仓库当前均价补足成本核算，避免阻塞业务。
func (s *Service) DeductBatchTx(ctx context.Context, tx *gorm.DB, req *inventorydto.DeductBatchReq) (*inventorydto.DeductBatchResult, error) {
	if tx == nil || req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if req.Quantity <= 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
	}
	warehouseID := strings.TrimSpace(req.WarehouseID)
	if _, err := uuid.Parse(warehouseID); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	skuCode := strings.ToUpper(strings.TrimSpace(req.SKUCode))
	if skuCode == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrStockSKURequired)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		var err error
		if projectID, err = s.resolveProjectID(ctx, req.ProjectID); err != nil {
			return nil, err
		}
	}
	actionType, err := normalizeBatchDeductAction(req.ActionType)
	if err != nil {
		return nil, err
	}
	refType := strings.TrimSpace(req.RefType)
	if refType == "" {
		refType = "outbound_order"
	}
	refID := strings.TrimSpace(req.RefID)
	if refID == "" {
		refID = uuid.NewString()
	}

	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}

	now := time.Now().UTC()
	var (
		allocRows     []*inventorymodel.BatchAllocationEntity
		facts         []inventorydto.BatchAllocationFact
		totalBaseCost float64
	)

	if len(req.Picks) > 0 {
		picks, perr := normalizeBatchPicks(req.Picks, req.Quantity)
		if perr != nil {
			return nil, perr
		}
		ids := make([]string, 0, len(picks))
		for _, p := range picks {
			ids = append(ids, p.BatchID)
		}
		slices.Sort(ids)
		locked, lerr := s.m.LockBatchesByIDsTx(ctx, tx, projectID, ids)
		if lerr != nil {
			return nil, lerr
		}
		byID := make(map[string]*inventorymodel.BatchEntity, len(locked))
		for _, b := range locked {
			if b != nil {
				byID[b.ID] = b
			}
		}
		for _, p := range picks {
			b := byID[p.BatchID]
			if b == nil || b.WarehouseID != warehouseID || !strings.EqualFold(b.SKUCode, skuCode) {
				return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
			}
			if b.Status != batchStatusActive || b.RemainingQuantity < p.Quantity {
				return nil, inventoryenums.Err(inventoryenums.ErrStockInsufficient)
			}
			nextRem := b.RemainingQuantity - p.Quantity
			nextStatus := batchStatusActive
			if nextRem == 0 {
				nextStatus = batchStatusDepleted
			}
			if uerr := s.m.UpdateBatchRemainingTx(ctx, tx, projectID, b.ID, nextRem, nextStatus, now); uerr != nil {
				return nil, uerr
			}
			b.RemainingQuantity = nextRem
			b.Status = nextStatus
			lineTotal := roundCost4(b.BaseUnitCost * float64(p.Quantity))
			totalBaseCost += lineTotal
			allocRows = append(allocRows, &inventorymodel.BatchAllocationEntity{
				ID:            uuid.NewString(),
				ProjectID:     projectID,
				BatchID:       b.ID,
				WarehouseID:   warehouseID,
				SKUCode:       skuCode,
				ActionType:    actionType,
				RefType:       refType,
				RefID:         refID,
				RefItemID:     strings.TrimSpace(req.RefItemID),
				Quantity:      p.Quantity,
				UnitCost:      b.UnitCost,
				BaseUnitCost:  b.BaseUnitCost,
				TotalBaseCost: lineTotal,
				Remark:        strings.TrimSpace(req.Remark),
				OperatorID:    strings.TrimSpace(req.OperatorID),
				OperatorName:  strings.TrimSpace(req.OperatorName),
				CreateTime:    now,
			})
			facts = append(facts, inventorydto.BatchAllocationFact{
				BatchID:       b.ID,
				BatchNo:       b.BatchNo,
				Quantity:      p.Quantity,
				UnitCost:      b.UnitCost,
				BaseUnitCost:  b.BaseUnitCost,
				TotalBaseCost: lineTotal,
			})
		}
	} else {
		batches, lerr := s.m.LockActiveBatchesFIFOTx(ctx, tx, projectID, warehouseID, skuCode)
		if lerr != nil {
			return nil, lerr
		}
		remaining := req.Quantity
		for _, b := range batches {
			if remaining <= 0 {
				break
			}
			if b == nil || b.RemainingQuantity <= 0 {
				continue
			}
			take := min(b.RemainingQuantity, remaining)
			nextRem := b.RemainingQuantity - take
			nextStatus := batchStatusActive
			if nextRem == 0 {
				nextStatus = batchStatusDepleted
			}
			if uerr := s.m.UpdateBatchRemainingTx(ctx, tx, projectID, b.ID, nextRem, nextStatus, now); uerr != nil {
				return nil, uerr
			}
			b.RemainingQuantity = nextRem
			b.Status = nextStatus
			lineTotal := roundCost4(b.BaseUnitCost * float64(take))
			totalBaseCost += lineTotal
			allocRows = append(allocRows, &inventorymodel.BatchAllocationEntity{
				ID:            uuid.NewString(),
				ProjectID:     projectID,
				BatchID:       b.ID,
				WarehouseID:   warehouseID,
				SKUCode:       skuCode,
				ActionType:    actionType,
				RefType:       refType,
				RefID:         refID,
				RefItemID:     strings.TrimSpace(req.RefItemID),
				Quantity:      take,
				UnitCost:      b.UnitCost,
				BaseUnitCost:  b.BaseUnitCost,
				TotalBaseCost: lineTotal,
				Remark:        strings.TrimSpace(req.Remark),
				OperatorID:    strings.TrimSpace(req.OperatorID),
				OperatorName:  strings.TrimSpace(req.OperatorName),
				CreateTime:    now,
			})
			facts = append(facts, inventorydto.BatchAllocationFact{
				BatchID:       b.ID,
				BatchNo:       b.BatchNo,
				Quantity:      take,
				UnitCost:      b.UnitCost,
				BaseUnitCost:  b.BaseUnitCost,
				TotalBaseCost: lineTotal,
			})
			remaining -= take
		}
		// 存量老数据批次总余量不足：按可用批次优先扣完，不足部分回退仓库当前移动加权均价补足成本核算。
		if remaining > 0 {
			fallbackUnit := s.lookupStockUnitCostTx(ctx, tx, projectID, warehouseID, skuCode)
			totalBaseCost += roundCost4(fallbackUnit * float64(remaining))
		}
	}

	if err := s.m.CreateBatchAllocationsTx(ctx, tx, allocRows); err != nil {
		return nil, err
	}

	totalBaseCost = roundCost4(totalBaseCost)
	avgBaseUnitCost := roundCost4(totalBaseCost / float64(req.Quantity))
	return &inventorydto.DeductBatchResult{
		TotalQuantity:   req.Quantity,
		TotalBaseCost:   totalBaseCost,
		AvgBaseUnitCost: avgBaseUnitCost,
		Allocations:     facts,
	}, nil
}

// ReturnToBatchTx 退货回库：优先按 SourceRef 查原出库消耗批次按比例加回（写 return_in），
// 找不到原批或超出原批可回补上限时，按 FallbackCost 兜底新建退货批。
func (s *Service) ReturnToBatchTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReturnToBatchReq) (*inventorydto.DeductBatchResult, error) {
	if tx == nil || req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if req.Quantity <= 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
	}
	warehouseID := strings.TrimSpace(req.WarehouseID)
	if _, err := uuid.Parse(warehouseID); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	skuCode := strings.ToUpper(strings.TrimSpace(req.SKUCode))
	if skuCode == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrStockSKURequired)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		var err error
		if projectID, err = s.resolveProjectID(ctx, req.ProjectID); err != nil {
			return nil, err
		}
	}
	if err := validateNonNegativeCost(req.FallbackCost); err != nil {
		return nil, err
	}
	if serr := rls.ScopeTx(tx, projectID); serr != nil {
		return nil, serr
	}

	now := time.Now().UTC()
	refType := orString(strings.TrimSpace(req.RefType), "return_inbound")
	refID := orString(strings.TrimSpace(req.RefID), uuid.NewString())
	remaining := req.Quantity

	var (
		allocRows        []*inventorymodel.BatchAllocationEntity
		facts            []inventorydto.BatchAllocationFact
		totalBaseCost    float64
		origWeightedCost float64
		origTotalQty     int
	)

	if sourceRef := strings.TrimSpace(req.SourceRef); sourceRef != "" {
		origAllocs, aerr := s.m.FindOutboundAllocationsBySourceRefTx(ctx, tx, projectID, sourceRef, skuCode)
		if aerr != nil {
			return nil, aerr
		}
		// 按批次汇总原出库消耗量，同时统计原出库加权均价（跨仓退货兜底建批时可参考）。
		type origBatchSum struct {
			batchID string
			qty     int
		}
		sameWhOrder := make([]string, 0, len(origAllocs))
		sameWhQty := make(map[string]int, len(origAllocs))
		var origCostSum float64
		for _, a := range origAllocs {
			if a == nil || a.Quantity <= 0 {
				continue
			}
			origTotalQty += a.Quantity
			origCostSum += a.TotalBaseCost
			if a.WarehouseID != warehouseID {
				continue
			}
			if _, ok := sameWhQty[a.BatchID]; !ok {
				sameWhOrder = append(sameWhOrder, a.BatchID)
			}
			sameWhQty[a.BatchID] += a.Quantity
		}
		if origTotalQty > 0 {
			origWeightedCost = roundCost4(origCostSum / float64(origTotalQty))
		}

		if len(sameWhOrder) > 0 {
			lockIDs := slices.Clone(sameWhOrder)
			slices.Sort(lockIDs)
			locked, lerr := s.m.LockBatchesByIDsTx(ctx, tx, projectID, lockIDs)
			if lerr != nil {
				return nil, lerr
			}
			byID := make(map[string]*inventorymodel.BatchEntity, len(locked))
			for _, b := range locked {
				if b != nil {
					byID[b.ID] = b
				}
			}

			candidates := make([]proportionalReturnCandidate, 0, len(sameWhOrder))
			for _, bid := range sameWhOrder {
				b := byID[bid]
				if b == nil || b.WarehouseID != warehouseID {
					continue
				}
				capQty := min(sameWhQty[bid], b.InitialQuantity-b.RemainingQuantity)
				if capQty <= 0 {
					continue
				}
				candidates = append(candidates, proportionalReturnCandidate{
					batchID:  bid,
					weight:   sameWhQty[bid],
					capacity: capQty,
				})
			}

			plan := allocateProportionalReturn(remaining, candidates)
			for _, bid := range sameWhOrder {
				addQty := plan[bid]
				if addQty <= 0 {
					continue
				}
				b := byID[bid]
				nextRem := b.RemainingQuantity + addQty
				if uerr := s.m.UpdateBatchRemainingTx(ctx, tx, projectID, b.ID, nextRem, batchStatusActive, now); uerr != nil {
					return nil, uerr
				}
				b.RemainingQuantity = nextRem
				b.Status = batchStatusActive
				lineTotal := roundCost4(b.BaseUnitCost * float64(addQty))
				totalBaseCost += lineTotal
				allocRows = append(allocRows, &inventorymodel.BatchAllocationEntity{
					ID:            uuid.NewString(),
					ProjectID:     projectID,
					BatchID:       b.ID,
					WarehouseID:   warehouseID,
					SKUCode:       skuCode,
					ActionType:    batchActionReturnIn,
					RefType:       refType,
					RefID:         refID,
					RefItemID:     strings.TrimSpace(req.RefItemID),
					Quantity:      addQty,
					UnitCost:      b.UnitCost,
					BaseUnitCost:  b.BaseUnitCost,
					TotalBaseCost: lineTotal,
					Remark:        strings.TrimSpace(req.Remark),
					OperatorID:    strings.TrimSpace(req.OperatorID),
					OperatorName:  strings.TrimSpace(req.OperatorName),
					CreateTime:    now,
				})
				facts = append(facts, inventorydto.BatchAllocationFact{
					BatchID:       b.ID,
					BatchNo:       b.BatchNo,
					Quantity:      addQty,
					UnitCost:      b.UnitCost,
					BaseUnitCost:  b.BaseUnitCost,
					TotalBaseCost: lineTotal,
				})
				remaining -= addQty
			}
		}
	}

	if len(allocRows) > 0 {
		if err := s.m.CreateBatchAllocationsTx(ctx, tx, allocRows); err != nil {
			return nil, err
		}
	}

	// 无原批或原批可回补容量不足时，按 FallbackCost 兜底新建退货批。
	if remaining > 0 {
		unitCost := req.FallbackCost
		if unitCost <= 0 && origWeightedCost > 0 {
			unitCost = origWeightedCost
		}
		if unitCost <= 0 {
			unitCost = s.lookupStockUnitCostTx(ctx, tx, projectID, warehouseID, skuCode)
		}
		created, cerr := s.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID:    projectID,
			WarehouseID:  warehouseID,
			StockID:      strings.TrimSpace(req.StockID),
			SKUCode:      skuCode,
			SourceType:   batchSourceReturn,
			SourceRef:    orString(strings.TrimSpace(req.SourceRef), refID),
			ReceivedAt:   now,
			Quantity:     remaining,
			Currency:     defaultCostCurrency,
			UnitCost:     unitCost,
			BaseUnitCost: unitCost,
			Remark:       strings.TrimSpace(req.Remark),
			OperatorID:   strings.TrimSpace(req.OperatorID),
			OperatorName: strings.TrimSpace(req.OperatorName),
		})
		if cerr != nil {
			return nil, cerr
		}
		lineTotal := roundCost4(created.BaseUnitCost * float64(remaining))
		totalBaseCost += lineTotal
		facts = append(facts, inventorydto.BatchAllocationFact{
			BatchID:       created.ID,
			BatchNo:       created.BatchNo,
			Quantity:      remaining,
			UnitCost:      created.UnitCost,
			BaseUnitCost:  created.BaseUnitCost,
			TotalBaseCost: lineTotal,
		})
	}

	totalBaseCost = roundCost4(totalBaseCost)
	avgBaseUnitCost := roundCost4(totalBaseCost / float64(req.Quantity))
	return &inventorydto.DeductBatchResult{
		TotalQuantity:   req.Quantity,
		TotalBaseCost:   totalBaseCost,
		AvgBaseUnitCost: avgBaseUnitCost,
		Allocations:     facts,
	}, nil
}

// BatchOptions 返回某仓某 SKU 的可用批次（FIFO 排序）与按需求量计算的 FIFO 预分配事实。
func (s *Service) BatchOptions(ctx context.Context, projectID, warehouseID, skuCode string, need int) (*inventorydto.BatchOptionsResp, error) {
	batches, err := s.ListActiveBatchesBySKU(ctx, projectID, warehouseID, skuCode)
	if err != nil {
		return nil, err
	}
	if need < 0 {
		need = 0
	}
	resp := &inventorydto.BatchOptionsResp{Batches: batches, Picks: make([]inventorydto.BatchAllocationPick, 0)}
	remaining := need
	for _, b := range batches {
		resp.TotalAvailable += b.RemainingQuantity
		if remaining <= 0 || b.RemainingQuantity <= 0 {
			continue
		}
		take := b.RemainingQuantity
		if take > remaining {
			take = remaining
		}
		resp.Picks = append(resp.Picks, inventorydto.BatchAllocationPick{BatchID: b.ID, Quantity: take})
		remaining -= take
	}
	resp.Shortfall = remaining
	resp.HasEnough = remaining == 0
	return resp, nil
}

// ListActiveBatchesBySKU 按 FIFO 顺序返回某仓某 SKU 的可用批次列表。
func (s *Service) ListActiveBatchesBySKU(ctx context.Context, projectID, warehouseID, skuCode string) ([]inventorydto.InventoryBatchItemResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	whID := strings.TrimSpace(warehouseID)
	if _, err := uuid.Parse(whID); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	sku := strings.ToUpper(strings.TrimSpace(skuCode))
	if sku == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrStockSKURequired)
	}
	rows, err := s.m.ListActiveBatchesBySKU(ctx, pid, whID, sku)
	if err != nil {
		return nil, err
	}
	out := make([]inventorydto.InventoryBatchItemResp, 0, len(rows))
	for _, r := range rows {
		if r != nil {
			out = append(out, batchRowToResp(r))
		}
	}
	return out, nil
}

// ReverseOutbound 发货冲销：不修改已冻结的 inventory_outbound_orders 行（遵守 doc_freeze_guard），
// 同事务原路回补对应批次余量（reverse_in）、增加仓库在库数与反向流水，并写入不可变 inventory_cost_adjustments。
func (s *Service) ReverseOutbound(ctx context.Context, req *inventorydto.ReverseOutboundReq) (*inventorydto.CostAdjustmentItemResp, error) {
	if req == nil || strings.TrimSpace(req.Reason) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	outboundID := strings.TrimSpace(req.OutboundID)
	if _, err := uuid.Parse(outboundID); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	reasonText := strings.TrimSpace(req.Reason)
	now := time.Now().UTC()
	var adjEntity *inventorymodel.CostAdjustmentEntity

	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, pid); serr != nil {
			return serr
		}
		// 行锁读出库单（SELECT ... FOR UPDATE 不触发 doc_freeze_guard），保证并发冲销串行化。
		outbound, lerr := s.m.LockOutboundTx(ctx, tx, pid, outboundID)
		if lerr != nil || outbound == nil || outbound.ID == "" {
			return inventoryenums.Err(inventoryenums.ErrOutboundNotFound)
		}
		if outbound.Status != outboundStatusShipped {
			return inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)
		}
		reversed, herr := s.m.HasCostAdjustmentTx(ctx, tx, pid, adjustTypeOutboundReverse, outbound.ID)
		if herr != nil {
			return herr
		}
		if reversed {
			return inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)
		}

		items, ierr := s.m.ListOutboundItemsTx(ctx, tx, pid, outbound.ID)
		if ierr != nil {
			return ierr
		}
		allocs, aerr := s.m.ListBatchAllocationsByRefTx(ctx, tx, pid, "outbound_order", outbound.ID, []string{batchActionOutbound})
		if aerr != nil {
			return aerr
		}

		// 1. 按规范主键升序锁定并原路加回对应批次余量。
		batchIDSet := make(map[string]struct{}, len(allocs))
		batchIDs := make([]string, 0, len(allocs))
		for _, a := range allocs {
			if a == nil || a.BatchID == "" {
				continue
			}
			if _, ok := batchIDSet[a.BatchID]; !ok {
				batchIDSet[a.BatchID] = struct{}{}
				batchIDs = append(batchIDs, a.BatchID)
			}
		}
		slices.Sort(batchIDs)
		lockedBatches, berr := s.m.LockBatchesByIDsTx(ctx, tx, pid, batchIDs)
		if berr != nil {
			return berr
		}
		batchByID := make(map[string]*inventorymodel.BatchEntity, len(lockedBatches))
		for _, b := range lockedBatches {
			if b != nil {
				batchByID[b.ID] = b
			}
		}

		reverseAllocs := make([]*inventorymodel.BatchAllocationEntity, 0, len(allocs))
		batchedQtyByKey := make(map[string]int, len(items))
		var totalBatchReversedCost float64
		for _, a := range allocs {
			if a == nil || a.Quantity <= 0 {
				continue
			}
			b := batchByID[a.BatchID]
			if b == nil {
				continue
			}
			capQty := b.InitialQuantity - b.RemainingQuantity
			restoreQty := min(a.Quantity, capQty)
			if restoreQty > 0 {
				nextRem := b.RemainingQuantity + restoreQty
				if uerr := s.m.UpdateBatchRemainingTx(ctx, tx, pid, b.ID, nextRem, batchStatusActive, now); uerr != nil {
					return uerr
				}
				b.RemainingQuantity = nextRem
				b.Status = batchStatusActive
				lineTotal := roundCost4(a.BaseUnitCost * float64(restoreQty))
				totalBatchReversedCost += lineTotal
				reverseAllocs = append(reverseAllocs, &inventorymodel.BatchAllocationEntity{
					ID:            uuid.NewString(),
					ProjectID:     pid,
					BatchID:       b.ID,
					WarehouseID:   a.WarehouseID,
					SKUCode:       a.SKUCode,
					ActionType:    batchActionReverseIn,
					RefType:       "outbound_order",
					RefID:         outbound.ID,
					RefItemID:     a.RefItemID,
					Quantity:      restoreQty,
					UnitCost:      a.UnitCost,
					BaseUnitCost:  a.BaseUnitCost,
					TotalBaseCost: lineTotal,
					Remark:        reasonText,
					OperatorID:    strings.TrimSpace(req.OperatorID),
					OperatorName:  strings.TrimSpace(req.OperatorName),
					CreateTime:    now,
				})
			}
			// 若因早期退货导致原批剩余容量不足，溢出部分另建 return 批保持批次总量平衡。
			if overflow := a.Quantity - restoreQty; overflow > 0 {
				created, cerr := s.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
					ProjectID:    pid,
					WarehouseID:  a.WarehouseID,
					SKUCode:      a.SKUCode,
					SourceType:   batchSourceReturn,
					SourceRef:    outbound.Code,
					ReceivedAt:   now,
					Quantity:     overflow,
					Currency:     defaultCostCurrency,
					UnitCost:     a.BaseUnitCost,
					BaseUnitCost: a.BaseUnitCost,
					Remark:       reasonText,
					OperatorID:   strings.TrimSpace(req.OperatorID),
					OperatorName: strings.TrimSpace(req.OperatorName),
				})
				if cerr != nil {
					return cerr
				}
				totalBatchReversedCost += roundCost4(created.BaseUnitCost * float64(overflow))
			}
			batchedQtyByKey[a.WarehouseID+"|"+strings.ToUpper(a.SKUCode)] += a.Quantity
		}
		if err := s.m.CreateBatchAllocationsTx(ctx, tx, reverseAllocs); err != nil {
			return err
		}

		// 2. 按 (warehouse_id, sku_code) 规范序锁库存行，加回仓库在库数并写反向流水。
		type itemRestore struct {
			warehouseID string
			skuCode     string
			qty         int
			unitCost    *float64
		}
		restores := make([]itemRestore, 0, len(items))
		for _, it := range items {
			if it == nil || it.ShippedQuantity <= 0 || it.WarehouseID == nil || strings.TrimSpace(*it.WarehouseID) == "" {
				continue
			}
			restores = append(restores, itemRestore{
				warehouseID: strings.TrimSpace(*it.WarehouseID),
				skuCode:     strings.ToUpper(strings.TrimSpace(it.SKUCode)),
				qty:         it.ShippedQuantity,
				unitCost:    it.UnitCostSnapshot,
			})
		}
		slices.SortFunc(restores, func(a, b itemRestore) int {
			if a.warehouseID != b.warehouseID {
				return strings.Compare(a.warehouseID, b.warehouseID)
			}
			return strings.Compare(a.skuCode, b.skuCode)
		})

		var reasonID *int64
		reasonCode := reasonCodeReturnIn
		if r, rerr := s.resolveReason(ctx, pid, reasonCodeReturnIn, inventoryenums.DirectionIn); rerr == nil && r != nil {
			id := r.ID
			reasonID = &id
			reasonCode = r.Code
		}
		skuCodes := make([]string, 0, len(restores))
		for _, r := range restores {
			skuCodes = append(skuCodes, r.skuCode)
		}
		skuMap, _ := s.m.ListSKUsByCodes(ctx, pid, skuCodes)

		moveBatchID := uuid.NewString()
		movements := make([]*inventorymodel.MovementEntity, 0, len(restores))
		var totalQtyDelta int
		var unbatchedCost float64
		for _, r := range restores {
			st, serr := s.m.LockStockBySKUTx(ctx, tx, pid, r.warehouseID, r.skuCode)
			if serr != nil {
				return mapStockNotFound(serr)
			}
			before := st.Quantity
			after := before + r.qty
			if uerr := s.m.UpdateStockQuantityAndTrackingTx(ctx, tx, st.ID, after, true, now); uerr != nil {
				return uerr
			}
			stockID := st.ID
			skuName, skuImage := "", ""
			if sku := skuMap[r.skuCode]; sku != nil {
				skuName, skuImage = sku.Name, sku.ImageURL
			}
			unitCost := r.unitCost
			if unitCost == nil {
				unitCost = st.CostPrice
			}
			movements = append(movements, &inventorymodel.MovementEntity{
				ID:             utils.NewTimeOrderedID(),
				ProjectID:      pid,
				WarehouseID:    r.warehouseID,
				ProductID:      st.ProductID,
				VariantID:      st.VariantID,
				SKUCode:        r.skuCode,
				Direction:      inventoryenums.DirectionIn,
				Quantity:       r.qty,
				Delta:          r.qty,
				QuantityBefore: before,
				QuantityAfter:  after,
				ReasonID:       reasonID,
				ReasonCode:     reasonCode,
				StockID:        &stockID,
				StockName:      skuName,
				StockImageURL:  skuImage,
				SourceType:     "outbound_reverse",
				SourceRef:      outbound.Code,
				Remark:         reasonText,
				OperatorID:     strings.TrimSpace(req.OperatorID),
				OperatorName:   strings.TrimSpace(req.OperatorName),
				AttachmentIDs:  uint64AttachmentsJSON(req.AttachmentIDs),
				UnitCost:       unitCost,
				BatchID:        moveBatchID,
				CreatedAt:      now,
			})
			totalQtyDelta += r.qty
			// 若存在未建批的老数据出库数量，按快照成本计入冲销成本差额。
			key := r.warehouseID + "|" + r.skuCode
			if unbatched := r.qty - batchedQtyByKey[key]; unbatched > 0 && unitCost != nil {
				unbatchedCost += roundCost4(*unitCost * float64(unbatched))
			}
		}
		if err := s.m.CreateMovementsTx(ctx, tx, movements); err != nil {
			return err
		}

		// 3. 写入不可变发货冲销审计单（严格不 UPDATE inventory_outbound_orders）。
		totalReversedCost := roundCost4(totalBatchReversedCost + unbatchedCost)
		adjEntity = &inventorymodel.CostAdjustmentEntity{
			ID:            uuid.NewString(),
			ProjectID:     pid,
			AdjustmentNo:  newCostAdjustmentNo(now),
			AdjustType:    adjustTypeOutboundReverse,
			RefType:       "outbound_order",
			RefID:         outbound.ID,
			QuantityDelta: totalQtyDelta,
			CostDelta:     -totalReversedCost,
			Currency:      orString(strings.TrimSpace(outbound.ShippingCurrency), defaultCostCurrency),
			Reason:        reasonText,
			AttachmentIDs: uint64AttachmentsJSON(req.AttachmentIDs),
			OperatorID:    strings.TrimSpace(req.OperatorID),
			OperatorName:  strings.TrimSpace(req.OperatorName),
			CreateTime:    now,
		}
		return s.m.CreateCostAdjustmentTx(ctx, tx, adjEntity)
	})
	if err != nil {
		return nil, err
	}
	return costAdjustmentEntityToResp(adjEntity), nil
}

// CreateOrderCostAdjustment 写入不可变的显式成本调整审计单。
func (s *Service) CreateOrderCostAdjustment(ctx context.Context, req *inventorydto.OrderCostAdjustReq) (*inventorydto.CostAdjustmentItemResp, error) {
	if req == nil || strings.TrimSpace(req.RefID) == "" || strings.TrimSpace(req.Reason) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if math.IsNaN(req.CostDelta) || math.IsInf(req.CostDelta, 0) {
		return nil, inventoryenums.Err(inventoryenums.ErrStockCostInvalid)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	refType := strings.TrimSpace(req.RefType)
	if refType == "" {
		refType = "order"
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = defaultCostCurrency
	}
	entity := &inventorymodel.CostAdjustmentEntity{
		ID:            uuid.NewString(),
		ProjectID:     pid,
		AdjustmentNo:  newCostAdjustmentNo(now),
		AdjustType:    adjustTypeOrderCostAdjust,
		RefType:       refType,
		RefID:         strings.TrimSpace(req.RefID),
		SKUCode:       strings.ToUpper(strings.TrimSpace(req.SKUCode)),
		QuantityDelta: 0,
		CostDelta:     roundCost4(req.CostDelta),
		Currency:      currency,
		Reason:        strings.TrimSpace(req.Reason),
		AttachmentIDs: uint64AttachmentsJSON(req.AttachmentIDs),
		OperatorID:    strings.TrimSpace(req.OperatorID),
		OperatorName:  strings.TrimSpace(req.OperatorName),
		CreateTime:    now,
	}
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.CreateCostAdjustmentTx(ctx, tx, entity)
	}); err != nil {
		return nil, err
	}
	return costAdjustmentEntityToResp(entity), nil
}

// ListCostAdjustmentsByRef 查询某关联单据的全部成本调整 / 发货冲销记录。
func (s *Service) ListCostAdjustmentsByRef(ctx context.Context, projectID, refType, refID string) ([]inventorydto.CostAdjustmentItemResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	ref := strings.TrimSpace(refID)
	if ref == "" {
		return []inventorydto.CostAdjustmentItemResp{}, nil
	}
	rows, err := s.m.ListCostAdjustmentsByRef(ctx, pid, strings.TrimSpace(refType), ref)
	if err != nil {
		return nil, err
	}
	out := make([]inventorydto.CostAdjustmentItemResp, 0, len(rows))
	for _, r := range rows {
		if r != nil {
			out = append(out, *costAdjustmentEntityToResp(r))
		}
	}
	return out, nil
}

// ListBatchAllocationsByRef 查询某关联单据的批次追溯流水（供出库详情抽屉展示）。
func (s *Service) ListBatchAllocationsByRef(ctx context.Context, projectID, refType, refID string) ([]inventorydto.BatchAllocationItemResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	ref := strings.TrimSpace(refID)
	if ref == "" {
		return []inventorydto.BatchAllocationItemResp{}, nil
	}
	rows, err := s.m.ListBatchAllocationsByRef(ctx, pid, strings.TrimSpace(refType), ref, nil)
	if err != nil {
		return nil, err
	}
	out := make([]inventorydto.BatchAllocationItemResp, 0, len(rows))
	for _, r := range rows {
		if r != nil {
			out = append(out, batchAllocRowToResp(r))
		}
	}
	return out, nil
}

// OutboundBatchDetail 查询出库单的批次消耗流水、冲销/成本调整审计单，并给出是否已冲销与可冲销事实。
func (s *Service) OutboundBatchDetail(ctx context.Context, projectID, outboundID, status string) (
	allocs []inventorydto.BatchAllocationItemResp,
	adjs []inventorydto.CostAdjustmentItemResp,
	isReversed, canReverse bool,
	err error,
) {
	allocs, err = s.ListBatchAllocationsByRef(ctx, projectID, "outbound_order", outboundID)
	if err != nil {
		return nil, nil, false, false, err
	}
	adjs, err = s.ListCostAdjustmentsByRef(ctx, projectID, "outbound_order", outboundID)
	if err != nil {
		return nil, nil, false, false, err
	}
	for _, a := range adjs {
		if a.AdjustType == adjustTypeOutboundReverse {
			isReversed = true
			break
		}
	}
	canReverse = status == outboundStatusShipped && !isReversed
	return allocs, adjs, isReversed, canReverse, nil
}

// GetStockBatchDetail 查询单条仓库 SKU 的全量批次与最近追溯流水（批次详情抽屉）。
func (s *Service) GetStockBatchDetail(ctx context.Context, projectID, stockID string) (*inventorydto.BatchDrawerResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(stockID)
	if _, err := uuid.Parse(sid); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	st, err := s.m.GetStock(ctx, sid, pid)
	if err != nil {
		return nil, mapStockNotFound(err)
	}
	stockResp := s.toStockResp(ctx, st)

	rows, err := s.m.ListBatchesByStockID(ctx, pid, sid)
	if err != nil {
		return nil, err
	}
	batches := make([]inventorydto.InventoryBatchItemResp, 0, len(rows))
	batchIDs := make([]string, 0, len(rows))
	totalRemaining := 0
	for _, r := range rows {
		if r == nil {
			continue
		}
		batches = append(batches, batchRowToResp(r))
		batchIDs = append(batchIDs, r.ID)
		if r.Status == batchStatusActive {
			totalRemaining += r.RemainingQuantity
		}
	}
	allocRows, err := s.m.ListBatchAllocationsByBatchIDs(ctx, pid, batchIDs, 50)
	if err != nil {
		return nil, err
	}
	allocs := make([]inventorydto.BatchAllocationItemResp, 0, len(allocRows))
	for _, a := range allocRows {
		if a != nil {
			allocs = append(allocs, batchAllocRowToResp(a))
		}
	}
	diff := 0
	hasMismatch := false
	if st.TrackQuantity {
		diff = st.Quantity - totalRemaining
		hasMismatch = diff != 0
	}
	return &inventorydto.BatchDrawerResp{
		SelectedProject:     pid,
		Stock:               stockResp,
		Batches:             batches,
		Allocations:         allocs,
		TotalBatchRemaining: totalRemaining,
		HasMismatch:         hasMismatch,
		Diff:                diff,
	}, nil
}

// lookupStockUnitCostTx 在事务内读某仓某 SKU 当前移动加权均价（无成本时返回 0）。
func (s *Service) lookupStockUnitCostTx(ctx context.Context, tx *gorm.DB, projectID, warehouseID, skuCode string) float64 {
	st, err := s.m.LockStockBySKUTx(ctx, tx, projectID, warehouseID, skuCode)
	if err != nil || st == nil || st.CostPrice == nil {
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return 0
		}
		return 0
	}
	return roundCost4(*st.CostPrice)
}

func newBatchNo(at time.Time) string {
	hex := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))
	return fmt.Sprintf("BAT-%s-%s", at.UTC().Format("20060102"), hex[:6])
}

func newCostAdjustmentNo(at time.Time) string {
	hex := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))
	return fmt.Sprintf("CADJ-%s-%s", at.UTC().Format("20060102"), hex[:6])
}

func roundCost4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func validateNonNegativeCost(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return inventoryenums.Err(inventoryenums.ErrStockCostInvalid)
	}
	return nil
}

func computeBatchBaseUnitCost(unitCost, unitFreight, explicitBase float64, fxRate *float64) float64 {
	if explicitBase > 0 {
		return roundCost4(explicitBase)
	}
	landed := unitCost + unitFreight
	if fxRate != nil && *fxRate > 0 {
		return roundCost4(landed * (*fxRate))
	}
	return roundCost4(landed)
}

func normalizeBatchSourceType(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return batchSourceManual, nil
	}
	switch v {
	case batchSourcePurchase, batchSourceTransfer, batchSourceManual, batchSourceImport, batchSourceReturn, batchSourceReconcile:
		return v, nil
	default:
		return "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
}

func normalizeBatchDeductAction(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return batchActionOutbound, nil
	}
	switch v {
	case batchActionOutbound, batchActionPurchaseReturn, batchActionTransferOut, batchActionAdjustOut:
		return v, nil
	default:
		return "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
}

func normalizeBatchPicks(raw []inventorydto.BatchAllocationPick, totalQty int) ([]inventorydto.BatchAllocationPick, error) {
	if len(raw) == 0 || totalQty <= 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	order := make([]string, 0, len(raw))
	qtyByID := make(map[string]int, len(raw))
	sum := 0
	for _, p := range raw {
		id := strings.TrimSpace(p.BatchID)
		parsed, err := uuid.Parse(id)
		if err != nil {
			return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
		}
		if p.Quantity <= 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
		nid := parsed.String()
		if _, ok := qtyByID[nid]; !ok {
			order = append(order, nid)
		}
		qtyByID[nid] += p.Quantity
		sum += p.Quantity
	}
	if sum != totalQty {
		return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
	}
	out := make([]inventorydto.BatchAllocationPick, 0, len(order))
	for _, id := range order {
		out = append(out, inventorydto.BatchAllocationPick{BatchID: id, Quantity: qtyByID[id]})
	}
	return out, nil
}

type proportionalReturnCandidate struct {
	batchID  string
	weight   int
	capacity int
}

// allocateProportionalReturn 按原出库批次比例分配回补数量（最大余数法 + 容量上限封顶）。
func allocateProportionalReturn(total int, candidates []proportionalReturnCandidate) map[string]int {
	alloc := make(map[string]int, len(candidates))
	if total <= 0 || len(candidates) == 0 {
		return alloc
	}
	rem := total
	// 迭代分配，避免某批次触达容量上限后剩余量丢失。
	for rem > 0 {
		weightSum := 0
		active := make([]int, 0, len(candidates))
		for i, c := range candidates {
			if c.capacity-alloc[c.batchID] > 0 && c.weight > 0 {
				weightSum += c.weight
				active = append(active, i)
			}
		}
		if len(active) == 0 || weightSum == 0 {
			break
		}
		type fracPart struct {
			idx  int
			frac float64
		}
		fracs := make([]fracPart, 0, len(active))
		assignedThisRound := 0
		for _, idx := range active {
			c := candidates[idx]
			avail := c.capacity - alloc[c.batchID]
			exact := float64(rem) * float64(c.weight) / float64(weightSum)
			floor := int(math.Floor(exact))
			if floor > avail {
				floor = avail
			}
			alloc[c.batchID] += floor
			assignedThisRound += floor
			if c.capacity-alloc[c.batchID] > 0 {
				fracs = append(fracs, fracPart{idx: idx, frac: exact - float64(floor)})
			}
		}
		rem -= assignedThisRound
		if rem <= 0 {
			break
		}
		slices.SortStableFunc(fracs, func(a, b fracPart) int {
			if a.frac > b.frac {
				return -1
			}
			if a.frac < b.frac {
				return 1
			}
			return 0
		})
		progressed := assignedThisRound > 0
		for _, f := range fracs {
			if rem <= 0 {
				break
			}
			c := candidates[f.idx]
			if c.capacity-alloc[c.batchID] > 0 {
				alloc[c.batchID]++
				rem--
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return alloc
}

// isExternallyBatchManagedSource 标识由上游/专用单据事务显式维护批次的来源类型，避免 applyStockChangesTx 重复建批或扣批。
func isExternallyBatchManagedSource(sourceType string) bool {
	switch strings.ToLower(strings.TrimSpace(sourceType)) {
	case "purchase", "purchase_order", "purchase_receipt", "production",
		"purchase_return", "transfer", "outbound_order", "return_inbound", "outbound_reverse":
		return true
	default:
		return false
	}
}

func batchEntityToResp(e *inventorymodel.BatchEntity, warehouseName string) *inventorydto.InventoryBatchItemResp {
	if e == nil {
		return nil
	}
	return &inventorydto.InventoryBatchItemResp{
		ID:                e.ID,
		WarehouseID:       e.WarehouseID,
		WarehouseName:     warehouseName,
		StockID:           e.StockID,
		SKUCode:           e.SKUCode,
		BatchNo:           e.BatchNo,
		SourceType:        e.SourceType,
		SourceRef:         e.SourceRef,
		ReceivedAt:        e.ReceivedAt,
		InitialQuantity:   e.InitialQuantity,
		RemainingQuantity: e.RemainingQuantity,
		Currency:          e.Currency,
		UnitCost:          e.UnitCost,
		UnitFreight:       e.UnitFreight,
		BaseUnitCost:      e.BaseUnitCost,
		Status:            e.Status,
		Remark:            e.Remark,
	}
}

func batchRowToResp(r *inventorymodel.BatchWithWarehouseRow) inventorydto.InventoryBatchItemResp {
	return inventorydto.InventoryBatchItemResp{
		ID:                r.ID,
		WarehouseID:       r.WarehouseID,
		WarehouseName:     r.WarehouseName,
		StockID:           r.StockID,
		SKUCode:           r.SKUCode,
		BatchNo:           r.BatchNo,
		SourceType:        r.SourceType,
		SourceRef:         r.SourceRef,
		ReceivedAt:        r.ReceivedAt,
		InitialQuantity:   r.InitialQuantity,
		RemainingQuantity: r.RemainingQuantity,
		Currency:          r.Currency,
		UnitCost:          r.UnitCost,
		UnitFreight:       r.UnitFreight,
		BaseUnitCost:      r.BaseUnitCost,
		Status:            r.Status,
		Remark:            r.Remark,
	}
}

func batchAllocRowToResp(r *inventorymodel.BatchAllocationWithNoRow) inventorydto.BatchAllocationItemResp {
	return inventorydto.BatchAllocationItemResp{
		ID:            r.ID,
		BatchID:       r.BatchID,
		BatchNo:       r.BatchNo,
		WarehouseID:   r.WarehouseID,
		WarehouseName: r.WarehouseName,
		SKUCode:       r.SKUCode,
		ActionType:    r.ActionType,
		RefType:       r.RefType,
		RefID:         r.RefID,
		RefItemID:     r.RefItemID,
		Quantity:      r.Quantity,
		UnitCost:      r.UnitCost,
		BaseUnitCost:  r.BaseUnitCost,
		TotalBaseCost: r.TotalBaseCost,
		Remark:        r.Remark,
		OperatorName:  r.OperatorName,
		CreateTime:    r.CreateTime,
	}
}

func costAdjustmentEntityToResp(e *inventorymodel.CostAdjustmentEntity) *inventorydto.CostAdjustmentItemResp {
	if e == nil {
		return nil
	}
	return &inventorydto.CostAdjustmentItemResp{
		ID:            e.ID,
		AdjustmentNo:  e.AdjustmentNo,
		AdjustType:    e.AdjustType,
		RefType:       e.RefType,
		RefID:         e.RefID,
		WarehouseID:   inventorymodel.PtrString(e.WarehouseID),
		SKUCode:       e.SKUCode,
		BatchID:       inventorymodel.PtrString(e.BatchID),
		QuantityDelta: e.QuantityDelta,
		CostDelta:     e.CostDelta,
		Currency:      e.Currency,
		Reason:        e.Reason,
		OperatorName:  e.OperatorName,
		CreateTime:    e.CreateTime,
	}
}

func uint64AttachmentsJSON(ids []uint64) json.RawMessage {
	if len(ids) == 0 {
		return json.RawMessage("[]")
	}
	clean := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 {
		return json.RawMessage("[]")
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}
