package purchaseservice

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
)

// PurchaseReturnReq 是采购退货的输入：按原收货行成本出库给供应商，冲减应付（运费不退）。
type PurchaseReturnReq struct {
	ProjectID     string
	OrderID       string
	SourceID      string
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
	wh, werr := s.inventory.ResolveWarehouse(ctx, pid, req.WarehouseID)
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
		sourceID := sourceOf(order, req)
		if sourceID == "" {
			return purchaseenums.Err(purchaseenums.ErrInvalidParam)
		}
		reqBySKU := make(map[string]int, len(req.Lines))
		for _, l := range req.Lines {
			code := strings.ToUpper(strings.TrimSpace(l.SKUCode))
			if code == "" || l.Quantity <= 0 {
				return purchaseenums.Err(purchaseenums.ErrInvalidParam)
			}
			reqBySKU[code] += l.Quantity
			unit := 0.0
			if l.UnitCost != nil {
				unit = *l.UnitCost
			}
			baseTotal += unit * float64(l.Quantity)
		}
		if order != nil {
			receivedBySKU, rerr := s.m.SumReceivedQtyByOrderTx(ctx, tx, pid, order.ID)
			if rerr != nil {
				return rerr
			}
			returnedBySKU, rerr := s.m.SumReturnedQtyByOrderTx(ctx, tx, pid, order.ID)
			if rerr != nil {
				return rerr
			}
			for code, qty := range reqBySKU {
				remaining := receivedBySKU[code] - returnedBySKU[code]
				if qty > remaining {
					return purchaseenums.Err(purchaseenums.ErrInvalidParam)
				}
			}
		}
		ret := &purchasemodel.PurchaseReturnEntity{
			ID: returnID, ProjectID: pid, ReturnNo: "RET-" + returnID[:8],
			SourceID: sourceID, WarehouseID: wh.ID,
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
		stockLines := make([]inventorydto.StockChangeLineReq, 0, len(req.Lines))
		for _, l := range req.Lines {
			unit := 0.0
			if l.UnitCost != nil {
				unit = *l.UnitCost
			}
			lineBase := unit * float64(l.Quantity)
			items = append(items, &purchasemodel.PurchaseReturnItemEntity{
				ID: uuid.NewString(), ReturnID: returnID, ProjectID: pid,
				SKUCode: strings.ToUpper(strings.TrimSpace(l.SKUCode)), Quantity: l.Quantity,
				UnitCost: l.UnitCost, BaseAmount: lineBase, CreateTime: now,
			})
			stockLines = append(stockLines, inventorydto.StockChangeLineReq{
				SKUCode: l.SKUCode, WarehouseID: wh.ID, Quantity: l.Quantity, CostPrice: l.UnitCost,
			})
		}
		if ierr := s.m.InsertPurchaseReturnItemsTx(ctx, tx, items); ierr != nil {
			return ierr
		}
		// 退货出库：按原收货成本扣减库存并发负流水。
		if _, cerr := s.inventory.ChangeStockTxWithBatch(ctx, tx, &inventorydto.ChangeStockReq{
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
	return strings.TrimSpace(req.SourceID)
}

func atoiSafe(raw string) int {
	n := 0
	for _, r := range strings.TrimSpace(raw) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// PurchaseReturnPage 聚合采购退货抽屉数据：按本单各 SKU 已收数量与原收货成本给可退行。
func (s *Service) PurchaseReturnPage(ctx context.Context, req *purchasedto.PurchaseReturnQuery,
	projectID string) (*purchasedto.PurchaseReturnPageResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	order, oerr := s.m.GetPurchaseOrder(ctx, req.OrderID, pid)
	if oerr != nil {
		return nil, mapPurchaseOrderNotFound(oerr)
	}
	items, ierr := s.m.ReceiptItemsByOrder(ctx, order.ID, pid)
	if ierr != nil {
		return nil, ierr
	}
	bySKU := map[string]int{}
	costBySKU := map[string]float64{}
	for _, it := range items {
		key := it.SKUCode
		bySKU[key] += it.Quantity
		if it.BaseUnitCost != nil {
			costBySKU[key] = *it.BaseUnitCost
		}
	}
	rows := make([]purchasedto.PurchaseReturnRow, 0, len(bySKU))
	for sku, qty := range bySKU {
		rows = append(rows, purchasedto.PurchaseReturnRow{
			SKUCode: sku, ReceivedQty: qty, BaseUnitCost: purchasedto.FormatMoney(costBySKU[sku]),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].SKUCode < rows[j].SKUCode })
	return &purchasedto.PurchaseReturnPageResp{
		SelectedProject: pid, OrderID: order.ID, WarehouseID: order.WarehouseID, Rows: rows,
	}, nil
}

// SubmitPurchaseReturn 从表单构造退货请求：成本取原收货行冻结成本，缺则报错（不按 0 静默）。
func (s *Service) SubmitPurchaseReturn(ctx context.Context, form *purchasedto.PurchaseReturnForm,
	operatorID, operatorName string) (string, error) {
	if form == nil || len(form.SKUCode) == 0 {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, form.ProjectID)
	if err != nil {
		return "", err
	}
	items, ierr := s.m.ReceiptItemsByOrder(ctx, form.OrderID, pid)
	if ierr != nil {
		return "", ierr
	}
	costBySKU := map[string]float64{}
	for _, it := range items {
		if it.BaseUnitCost != nil {
			costBySKU[it.SKUCode] = *it.BaseUnitCost
		}
	}
	lines := make([]PurchaseReturnLine, 0, len(form.SKUCode))
	for i, sku := range form.SKUCode {
		code := strings.ToUpper(strings.TrimSpace(sku))
		if code == "" || i >= len(form.Quantity) {
			continue
		}
		qty := atoiSafe(form.Quantity[i])
		if qty <= 0 {
			continue
		}
		cost, ok := costBySKU[code]
		if !ok {
			return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
		}
		lines = append(lines, PurchaseReturnLine{SKUCode: code, Quantity: qty, UnitCost: &cost})
	}
	if len(lines) == 0 {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	return s.ReturnPurchase(ctx, &PurchaseReturnReq{
		ProjectID: pid, OrderID: form.OrderID, WarehouseID: form.WarehouseID,
		Reason: form.Reason, Lines: lines, AttachmentIDs: form.AttachmentIDs,
		OperatorID: operatorID, OperatorName: operatorName,
	})
}
