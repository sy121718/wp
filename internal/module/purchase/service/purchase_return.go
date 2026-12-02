package purchaseservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	purchasecontract "go_wp/internal/module/purchase/contract"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
)

// PurchaseReturnReq 是采购退货的输入：按原收货行成本出库给供应商，冲减应付（运费不退）。
type PurchaseReturnReq struct {
	ProjectID     string
	OrderID       string
	WarehouseID   string
	Reason        string
	Lines         []PurchaseReturnLine
	AttachmentIDs []int64
	OperatorID    string
	OperatorName  string
}

// PurchaseReturnLine 是退货行（SKU × 数量）。
type PurchaseReturnLine struct {
	SKUCode  string
	Quantity int
	UnitCost *float64
}

// ReturnPurchase 完成采购退货：按原收货行冻结成本出库（负流水），写退货单并冻结。
func (s *Service) ReturnPurchase(ctx context.Context, req *PurchaseReturnReq) (string, error) {
	if req == nil || len(req.Lines) == 0 || strings.TrimSpace(req.WarehouseID) == "" {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return "", err
	}
	wh, werr := s.stock.ResolveWarehouse(ctx, pid, req.WarehouseID)
	if werr != nil {
		return "", werr
	}
	now := time.Now().UTC()
	returnID := uuid.NewString()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var order *purchasemodel.PurchaseOrderEntity
		var oerr error
		if oid := strings.TrimSpace(req.OrderID); oid != "" {
			order, oerr = s.m.LockPurchaseOrderTx(ctx, tx, oid, pid)
			if oerr != nil {
				return purchaseenums.Err(purchaseenums.ErrPurchaseOrderNotFound)
			}
		}
		currency := "CNY"
		var fxRate *float64
		var fxID *int64
		var baseTotal float64
		if order != nil {
			if order.Currency != "" {
				currency = order.Currency
			}
			if order.FXRate != nil {
				fxRate = order.FXRate
				fxID = order.FXRateID
			}
		}
		for _, l := range req.Lines {
			if l.Quantity <= 0 {
				return purchaseenums.Err(purchaseenums.ErrInvalidParam)
			}
			unit := 0.0
			if l.UnitCost != nil {
				unit = *l.UnitCost
			}
			baseTotal += unit * float64(l.Quantity)
		}
		ret := &purchasemodel.PurchaseReturnEntity{
			ID: returnID, ProjectID: pid, ReturnNo: "RET-" + returnID[:8],
			SourceID: sourceOf(order, req), WarehouseID: wh.ID,
			Currency: currency, FXRate: fxRate, FXRateID: fxID, BaseTotal: baseTotal,
			Reason: strings.TrimSpace(req.Reason), AttachmentIDs: jsonIDs64(req.AttachmentIDs),
			OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
			FrozenAt: &now, CreateTime: now,
		}
		if order != nil {
			ret.OrderID = &order.ID
		}
		if ierr := s.m.InsertPurchaseReturnTx(ctx, tx, ret); ierr != nil {
			return ierr
		}
		items := make([]*purchasemodel.PurchaseReturnItemEntity, 0, len(req.Lines))
		stockLines := make([]purchasecontract.StockLine, 0, len(req.Lines))
		for _, l := range req.Lines {
			items = append(items, &purchasemodel.PurchaseReturnItemEntity{
				ID: uuid.NewString(), ReturnID: returnID, ProjectID: pid,
				SKUCode: strings.ToUpper(strings.TrimSpace(l.SKUCode)), Quantity: l.Quantity,
				UnitCost: l.UnitCost, BaseAmount: baseTotal, CreateTime: now,
			})
			stockLines = append(stockLines, purchasecontract.StockLine{
				SKUCode: l.SKUCode, WarehouseID: wh.ID, Quantity: l.Quantity, CostPrice: l.UnitCost,
			})
		}
		if ierr := s.m.InsertPurchaseReturnItemsTx(ctx, tx, items); ierr != nil {
			return ierr
		}
		// 退货出库：按原收货成本扣减库存并发负流水。
		if _, cerr := s.stock.ChangeStockTx(ctx, tx, &purchasecontract.StockChange{
			ProjectID: pid, Direction: "out",
			ReasonCode: "purchase_return", SourceType: "purchase_return", SourceRef: ret.ReturnNo,
			Remark: ret.Reason, OperatorID: ret.OperatorID, Lines: stockLines,
		}); cerr != nil {
			return cerr
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return returnID, nil
}

func sourceOf(order *purchasemodel.PurchaseOrderEntity, req *PurchaseReturnReq) string {
	if order != nil {
		return order.SourceID
	}
	return strings.TrimSpace(req.ProjectID)
}
