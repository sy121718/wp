package inventoryservice

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
)

// CostRevaluationReq 是成本重估单的输入。
type CostRevaluationReq struct {
	ProjectID     string
	WarehouseID   string
	SKUCode       string
	AfterCost     float64
	Reason        string
	AttachmentIDs []int64
	OperatorID    string
	OperatorName  string
}

// RevalueCost 建成本重估单并更新库存行成本。
// 只影响后续出库：历史流水与已冻结单据的单位成本快照不变。
func (s *Service) RevalueCost(ctx context.Context, req *CostRevaluationReq) (string, error) {
	if req == nil || strings.TrimSpace(req.Reason) == "" {
		return "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if req.AfterCost < 0 {
		return "", inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return "", err
	}
	wh, err := s.resolveWarehouse(ctx, pid, req.WarehouseID)
	if err != nil {
		return "", err
	}
	code := strings.ToUpper(strings.TrimSpace(req.SKUCode))
	now := time.Now().UTC()
	revalID := uuid.NewString()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		row, lerr := s.m.LockStockBySKUTx(ctx, tx, pid, wh.ID, code)
		if lerr != nil {
			return inventoryenums.Err(inventoryenums.ErrStockNotFound)
		}
		no := fmt.Sprintf("CRV%s%s", now.Format("20060102"), revalID[:6])
		if ierr := s.m.InsertCostRevaluationTx(ctx, tx, &inventorymodel.CostRevaluationEntity{
			ID: revalID, ProjectID: pid, RevalNo: no, WarehouseSKUID: row.ID,
			SKUCode: code, WarehouseID: wh.ID, BeforeCost: row.CostPrice, AfterCost: req.AfterCost,
			Reason: strings.TrimSpace(req.Reason), AttachmentIDs: attachmentJSON(req.AttachmentIDs),
			OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
			FrozenAt: &now, CreateTime: now,
		}); ierr != nil {
			return ierr
		}
		return s.m.UpdateStockCostTx(ctx, tx, row.ID, req.AfterCost, now)
	})
	if err != nil {
		return "", err
	}
	return revalID, nil
}

func attachmentJSON(ids []int64) string {
	if len(ids) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%d", id))
	}
	return "[" + strings.Join(parts, ",") + "]"
}
