package inventoryservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// ReconcileBatchStocks 使用事务级共享锁比对本工程每个跟踪数量 SKU 的在库量与活跃批次余量合计，返回所有差异项。
func (s *Service) ReconcileBatchStocks(ctx context.Context, projectID string) ([]inventorydto.BatchReconcileMismatchResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var rows []*inventorymodel.BatchReconcileRow
	if err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var rerr error
		rows, rerr = s.m.ReconcileBatchStocksTx(ctx, tx, pid)
		return rerr
	}); err != nil {
		return nil, err
	}
	out := make([]inventorydto.BatchReconcileMismatchResp, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		var unitCost float64
		if r.StockUnitCost != nil {
			unitCost = roundCost4(*r.StockUnitCost)
		}
		out = append(out, inventorydto.BatchReconcileMismatchResp{
			StockID:        r.StockID,
			WarehouseID:    r.WarehouseID,
			WarehouseName:  r.WarehouseName,
			SKUCode:        r.SKUCode,
			StockQuantity:  r.StockQuantity,
			BatchRemaining: r.BatchRemaining,
			Diff:           r.StockQuantity - r.BatchRemaining,
			StockUnitCost:  unitCost,
		})
	}
	return out, nil
}

// RepairBatchMismatch 一键平账修复某条仓库 SKU 的在库量与批次余量差异：
//   - 在库 > 批次余量：补建 source_type='reconcile' 的平账批次并写入 batch_reconcile 审计单；
//   - 批次余量 > 在库：按 FIFO 核销多余批次余量并写入 batch_reconcile 审计单；
//   - 已平账（diff == 0）：幂等返回 nil。
func (s *Service) RepairBatchMismatch(ctx context.Context, projectID, stockID, reason, opID, opName string) (*inventorydto.CostAdjustmentItemResp, error) {
	sid := strings.TrimSpace(stockID)
	if _, err := uuid.Parse(sid); err != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	reasonText := strings.TrimSpace(reason)
	if reasonText == "" {
		reasonText = "batch_reconcile"
	}
	now := time.Now().UTC()
	var adjEntity *inventorymodel.CostAdjustmentEntity

	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, pid); serr != nil {
			return serr
		}
		st, lerr := s.m.LockStockScopedTx(ctx, tx, sid, pid)
		if lerr != nil {
			return mapStockNotFound(lerr)
		}
		batches, berr := s.m.LockActiveBatchesFIFOTx(ctx, tx, pid, st.WarehouseID, st.SKUCode)
		if berr != nil {
			return berr
		}
		batchRemaining := 0
		for _, b := range batches {
			if b != nil && b.RemainingQuantity > 0 {
				batchRemaining += b.RemainingQuantity
			}
		}
		diff := st.Quantity - batchRemaining
		if diff == 0 {
			return nil
		}

		adjNo := newCostAdjustmentNo(now)
		whID := st.WarehouseID
		var refBatchID *string
		var costDelta float64

		if diff > 0 {
			var unitCost float64
			if st.CostPrice != nil {
				unitCost = roundCost4(*st.CostPrice)
			}
			created, cerr := s.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
				ProjectID:    pid,
				WarehouseID:  st.WarehouseID,
				StockID:      st.ID,
				SKUCode:      st.SKUCode,
				SourceType:   batchSourceReconcile,
				SourceRef:    adjNo,
				ReceivedAt:   now,
				Quantity:     diff,
				Currency:     defaultCostCurrency,
				UnitCost:     unitCost,
				BaseUnitCost: unitCost,
				Remark:       reasonText,
				OperatorID:   strings.TrimSpace(opID),
				OperatorName: strings.TrimSpace(opName),
			})
			if cerr != nil {
				return cerr
			}
			bid := created.ID
			refBatchID = &bid
			costDelta = roundCost4(created.BaseUnitCost * float64(diff))
		} else {
			excess := -diff
			deducted, derr := s.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
				ProjectID:    pid,
				WarehouseID:  st.WarehouseID,
				SKUCode:      st.SKUCode,
				ActionType:   batchActionAdjustOut,
				RefType:      adjustTypeBatchReconcile,
				RefID:        st.ID,
				Quantity:     excess,
				Remark:       reasonText,
				OperatorID:   strings.TrimSpace(opID),
				OperatorName: strings.TrimSpace(opName),
			})
			if derr != nil {
				return derr
			}
			if len(deducted.Allocations) > 0 {
				bid := deducted.Allocations[0].BatchID
				refBatchID = &bid
			}
			costDelta = -roundCost4(deducted.TotalBaseCost)
		}

		adjEntity = &inventorymodel.CostAdjustmentEntity{
			ID:            uuid.NewString(),
			ProjectID:     pid,
			AdjustmentNo:  adjNo,
			AdjustType:    adjustTypeBatchReconcile,
			RefType:       "inventory_stock",
			RefID:         st.ID,
			WarehouseID:   &whID,
			SKUCode:       st.SKUCode,
			BatchID:       refBatchID,
			QuantityDelta: diff,
			CostDelta:     costDelta,
			Currency:      defaultCostCurrency,
			Reason:        reasonText,
			AttachmentIDs: json.RawMessage("[]"),
			OperatorID:    strings.TrimSpace(opID),
			OperatorName:  strings.TrimSpace(opName),
			CreateTime:    now,
		}
		return s.m.CreateCostAdjustmentTx(ctx, tx, adjEntity)
	})
	if err != nil {
		return nil, err
	}
	if adjEntity == nil {
		return nil, nil
	}
	return costAdjustmentEntityToResp(adjEntity), nil
}
