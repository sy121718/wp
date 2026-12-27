package inventoryservice

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/rls"
)

type batchChangePlan struct {
	stock  *inventorymodel.StockEntity
	wh     *inventorymodel.WarehouseEntity
	before int
	after  int
	delta  int
	track  bool
}

// BatchChangeStock 仓库 SKU 批量库存变动：整批单事务、按规范顺序锁行防死锁，
// 共用方向/原因/来源引用/备注/凭证；out 方向严格只扣未预占可用库存，任一行失败整批回滚并返回明细。
func (s *Service) BatchChangeStock(ctx context.Context, req *inventorydto.BatchChangeStockReq) (*inventorydto.StockChangeResp, error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	direction, err := normalizeDirection(req.Direction)
	if err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockLinesRequired)
	}
	if len(req.Items) > maxBatchLines {
		return nil, inventoryenums.Err(inventoryenums.ErrStockLinesTooMany)
	}
	remark := strings.TrimSpace(req.Remark)
	if len([]rune(remark)) > maxStockRemarkLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrStockRemarkTooLong,
			i18n.ErrorDetail(inventoryenums.DetailStockRemarkLimit, "max", strconv.Itoa(maxStockRemarkLen)))
	}
	items, sortedIDs, err := normalizeBatchChangeItems(direction, req.Items)
	if err != nil {
		return nil, err
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	reason, err := s.resolveReason(ctx, projectID, req.ReasonCode, direction)
	if err != nil {
		return nil, err
	}
	attachmentIDs, err := s.resolveAttachmentIDs(ctx, req.AttachmentIDs)
	if err != nil {
		return nil, err
	}

	warehouses, err := s.m.ListWarehouses(ctx, projectID)
	if err != nil {
		return nil, err
	}
	whByID := make(map[string]*inventorymodel.WarehouseEntity, len(warehouses))
	for _, w := range warehouses {
		if w != nil {
			whByID[w.ID] = w
		}
	}

	now := time.Now().UTC()
	sourceRef := strings.TrimSpace(req.SourceRef)
	out := &changeOutcome{
		batchID:     uuid.NewString(),
		variants:    map[string]string{},
		warehouses:  whByID,
		reasonNames: map[string]string{reason.Code: reason.Name},
	}

	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		// ListStocksByIDsTx 按 (warehouse_id, sku_code, id) 规范顺序 FOR UPDATE 锁行，防止并发互锁。
		locked, lerr := s.m.ListStocksByIDsTx(ctx, tx, projectID, sortedIDs)
		if lerr != nil {
			return lerr
		}
		plans, perr := planBatchStockChanges(projectID, direction, items, locked, whByID)
		if perr != nil {
			return perr
		}

		skuCodes := make([]string, 0, len(plans))
		for _, p := range plans {
			skuCodes = append(skuCodes, p.stock.SKUCode)
		}
		skuMap, kerr := s.m.ListSKUsByCodes(ctx, projectID, skuCodes)
		if kerr != nil {
			return kerr
		}

		movements := make([]*inventorymodel.MovementEntity, 0, len(plans))
		for _, p := range plans {
			if p.delta == 0 && p.stock.TrackQuantity == p.track {
				continue
			}
			if uerr := s.m.UpdateStockQuantityAndTrackingTx(ctx, tx, p.stock.ID, p.after, p.track, now); uerr != nil {
				return uerr
			}
			if p.delta == 0 {
				continue
			}
			skuName, skuImage := "", ""
			if sku := skuMap[p.stock.SKUCode]; sku != nil {
				skuName, skuImage = sku.Name, sku.ImageURL
			}
			ci := changeItem{
				key:           stockKey{warehouseID: p.stock.WarehouseID, skuCode: p.stock.SKUCode},
				variantID:     inventorymodel.PtrString(p.stock.VariantID),
				direction:     direction,
				quantity:      abs(p.delta),
				projectID:     projectID,
				productID:     inventorymodel.PtrString(p.stock.ProductID),
				skuCode:       p.stock.SKUCode,
				reason:        reason,
				skuName:       skuName,
				skuImage:      skuImage,
				warehouse:     p.wh,
				sourceType:    inventoryenums.MovementSourceInventoryPage,
				sourceRef:     sourceRef,
				remark:        remark,
				operatorID:    req.OperatorID,
				operatorName:  strings.TrimSpace(req.OperatorName),
				attachmentIDs: attachmentIDs,
			}
			movements = append(movements, movementOf(ci, p.stock, p.before, p.after, p.delta, out.batchID, now))
			if p.delta > 0 {
				var unitCost float64
				if p.stock.CostPrice != nil {
					unitCost = *p.stock.CostPrice
				}
				if _, berr := s.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
					ProjectID:    projectID,
					WarehouseID:  p.stock.WarehouseID,
					StockID:      p.stock.ID,
					SKUCode:      p.stock.SKUCode,
					SourceType:   batchSourceManual,
					SourceRef:    orString(sourceRef, out.batchID),
					ReceivedAt:   now,
					Quantity:     p.delta,
					Currency:     defaultCostCurrency,
					UnitCost:     unitCost,
					BaseUnitCost: unitCost,
					Remark:       remark,
					OperatorID:   req.OperatorID,
					OperatorName: strings.TrimSpace(req.OperatorName),
				}); berr != nil {
					return berr
				}
			} else if p.delta < 0 {
				if _, berr := s.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
					ProjectID:    projectID,
					WarehouseID:  p.stock.WarehouseID,
					SKUCode:      p.stock.SKUCode,
					ActionType:   batchActionAdjustOut,
					RefType:      "stock_change",
					RefID:        orString(sourceRef, out.batchID),
					Quantity:     -p.delta,
					Remark:       remark,
					OperatorID:   req.OperatorID,
					OperatorName: strings.TrimSpace(req.OperatorName),
				}); berr != nil {
					return berr
				}
			}
		}
		out.movements = movements
		return s.m.CreateMovementsTx(ctx, tx, movements)
	})
	if err != nil {
		return nil, err
	}
	return s.finishChange(ctx, projectID, direction, out), nil
}

// normalizeBatchChangeItems 校验每条库存行 ID 格式、重复项与数量范围，并返回排序后的 ID 集合。
func normalizeBatchChangeItems(direction string, raw []inventorydto.BatchChangeStockItemReq) ([]inventorydto.BatchChangeStockItemReq, []string, error) {
	seen := make(map[string]bool, len(raw))
	out := make([]inventorydto.BatchChangeStockItemReq, 0, len(raw))
	ids := make([]string, 0, len(raw))
	var blocked []facing.BlockedItem

	for _, item := range raw {
		rawID := strings.TrimSpace(item.StockID)
		parsed, err := uuid.Parse(rawID)
		if err != nil {
			blocked = append(blocked, facing.BlockedItem{ID: rawID, ReasonKey: inventoryenums.ErrInvalidParam})
			continue
		}
		id := parsed.String()
		if seen[id] {
			blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: inventoryenums.ErrInvalidParam})
			continue
		}
		seen[id] = true

		switch direction {
		case inventoryenums.DirectionIn, inventoryenums.DirectionOut:
			if item.Quantity <= 0 {
				blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: inventoryenums.ErrStockQuantityInvalid})
				continue
			}
		case inventoryenums.DirectionAdjust:
			if item.Quantity < 0 {
				blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: inventoryenums.ErrStockQuantityInvalid})
				continue
			}
		}

		out = append(out, inventorydto.BatchChangeStockItemReq{StockID: id, Quantity: item.Quantity})
		ids = append(ids, id)
	}
	if len(blocked) > 0 {
		return nil, nil, facing.WithBlockedItems(inventoryenums.Err(blocked[0].ReasonKey), blocked)
	}
	slices.Sort(ids)
	return out, ids, nil
}

// planBatchStockChanges 在锁行后校验归属、仓状态与可用库存边界，任一行不合法即返回可定位明细。
func planBatchStockChanges(
	projectID, direction string,
	items []inventorydto.BatchChangeStockItemReq,
	locked []*inventorymodel.StockEntity,
	whByID map[string]*inventorymodel.WarehouseEntity,
) ([]batchChangePlan, error) {
	byID := make(map[string]*inventorymodel.StockEntity, len(locked))
	for _, st := range locked {
		if st != nil && st.ProjectID == projectID {
			byID[st.ID] = st
		}
	}

	plans := make([]batchChangePlan, 0, len(items))
	var blocked []facing.BlockedItem

	for _, item := range items {
		st, ok := byID[item.StockID]
		if !ok {
			blocked = append(blocked, facing.BlockedItem{ID: item.StockID, ReasonKey: inventoryenums.ErrStockNotFound})
			continue
		}
		wh := whByID[st.WarehouseID]
		if wh == nil {
			blocked = append(blocked, facing.BlockedItem{ID: st.ID, Name: st.SKUCode, ReasonKey: inventoryenums.ErrWarehouseNotFound})
			continue
		}
		if wh.Status != inventoryenums.StatusActive {
			blocked = append(blocked, facing.BlockedItem{ID: st.ID, Name: st.SKUCode, ReasonKey: inventoryenums.ErrWarehouseDisabled})
			continue
		}

		before := st.Quantity
		var delta, after int
		switch direction {
		case inventoryenums.DirectionIn:
			delta = item.Quantity
			after = before + delta
		case inventoryenums.DirectionOut:
			// 出库严格只扣未预占可用库存（quantity - reserved_quantity >= delta）。
			if !st.TrackQuantity || st.Quantity-st.ReservedQuantity < item.Quantity {
				blocked = append(blocked, facing.BlockedItem{ID: st.ID, Name: st.SKUCode, ReasonKey: inventoryenums.ErrStockInsufficient})
				continue
			}
			delta = -item.Quantity
			after = before + delta
		case inventoryenums.DirectionAdjust:
			if item.Quantity < st.ReservedQuantity {
				blocked = append(blocked, facing.BlockedItem{ID: st.ID, Name: st.SKUCode, ReasonKey: inventoryenums.ErrStockInsufficient})
				continue
			}
			delta = item.Quantity - before
			after = item.Quantity
		}
		plans = append(plans, batchChangePlan{
			stock:  st,
			wh:     wh,
			before: before,
			after:  after,
			delta:  delta,
			track:  true,
		})
	}

	if len(blocked) > 0 {
		return nil, facing.WithBlockedItems(inventoryenums.Err(blocked[0].ReasonKey), blocked)
	}
	slices.SortStableFunc(plans, func(a, b batchChangePlan) int {
		return cmp.Or(
			cmp.Compare(a.stock.WarehouseID, b.stock.WarehouseID),
			cmp.Compare(a.stock.SKUCode, b.stock.SKUCode),
			cmp.Compare(a.stock.ID, b.stock.ID),
		)
	})
	return plans, nil
}
