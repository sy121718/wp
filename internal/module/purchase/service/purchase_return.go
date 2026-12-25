package purchaseservice

import (
	"context"
	"math"
	"sort"
	"strconv"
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
	var attIDs []int64
	if len(req.AttachmentIDs) > 0 {
		var aerr error
		attIDs, aerr = s.resolveReceiptAttachments(ctx, req.AttachmentIDs)
		if aerr != nil {
			return "", aerr
		}
	}
	now := time.Now().UTC()
	returnID := uuid.NewString()
	err = s.m.ProjectTransaction(ctx, pid, func(tx *gorm.DB) error {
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
		var balances map[returnStockKey]returnBalance
		if order != nil {
			var err error
			balances, err = s.returnBalancesTx(ctx, tx, pid, order.ID)
			if err != nil {
				return err
			}
		}
		lines := append([]PurchaseReturnLine(nil), req.Lines...)
		for i := range lines {
			l := &lines[i]
			l.SKUCode = strings.ToUpper(strings.TrimSpace(l.SKUCode))
			if l.SKUCode == "" || l.Quantity <= 0 {
				return purchaseenums.Err(purchaseenums.ErrInvalidParam)
			}
			if order != nil {
				key := returnStockKey{warehouse: wh.ID, sku: l.SKUCode}
				b := balances[key]
				if l.Quantity > b.remaining || b.cost == nil {
					return purchaseenums.Err(purchaseenums.ErrInvalidParam)
				}
				b.remaining -= l.Quantity
				balances[key] = b
				l.UnitCost = b.cost
			} else if l.UnitCost != nil {
				if math.IsNaN(*l.UnitCost) || math.IsInf(*l.UnitCost, 0) || *l.UnitCost < 0 {
					return purchaseenums.Err(purchaseenums.ErrInvalidParam)
				}
			}
			if l.UnitCost != nil {
				lineAmt := *l.UnitCost * float64(l.Quantity)
				if math.IsNaN(lineAmt) || math.IsInf(lineAmt, 0) || lineAmt > maxPaymentCents/100.0 || baseTotal > maxPaymentCents/100.0-lineAmt {
					return purchaseenums.Err(purchaseenums.ErrInvalidParam)
				}
				baseTotal += lineAmt
			}
		}
		ret := &purchasemodel.PurchaseReturnEntity{
			ID: returnID, ProjectID: pid, ReturnNo: "RET-" + returnID[:8],
			SourceID: sourceID, WarehouseID: wh.ID,
			Currency: currency, FXRate: fxRate, FXRateID: fxID, BaseTotal: baseTotal,
			Reason: strings.TrimSpace(req.Reason), AttachmentIDs: jsonIDs64(attIDs),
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
		for _, l := range lines {
			unit := 0.0
			if l.UnitCost != nil {
				unit = *l.UnitCost
			}
			lineBase := unit * float64(l.Quantity)
			items = append(items, &purchasemodel.PurchaseReturnItemEntity{
				ID: uuid.NewString(), ReturnID: returnID, ProjectID: pid,
				SKUCode: l.SKUCode, Quantity: l.Quantity,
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

type returnStockKey struct{ warehouse, sku string }
type returnBalance struct {
	received, remaining int
	cost                *float64
}

// 退货抽屉与锁单后的提交按同一实际收货仓、同一 SKU 核算。沿用该仓最近一次有冻结成本的收货价。
func (s *Service) returnBalancesTx(ctx context.Context, tx *gorm.DB, pid, orderID string) (map[returnStockKey]returnBalance, error) {
	items, err := s.m.ReturnReceiptLinesTx(ctx, tx, pid, orderID, purchaseenums.ReceiptStatusPosted)
	if err != nil {
		return nil, err
	}
	returned, err := s.m.SumReturnedQtyByOrderTx(ctx, tx, pid, orderID)
	if err != nil {
		return nil, err
	}
	balances := make(map[returnStockKey]returnBalance, len(items))
	for _, item := range items {
		key := returnStockKey{item.WarehouseID, strings.ToUpper(strings.TrimSpace(item.SKUCode))}
		b := balances[key]
		b.received += item.Quantity
		b.remaining += item.Quantity
		if item.BaseUnitCost != nil {
			b.cost = item.BaseUnitCost
		}
		balances[key] = b
	}
	for _, item := range returned {
		key := returnStockKey{item.WarehouseID, strings.ToUpper(strings.TrimSpace(item.SKUCode))}
		if b, ok := balances[key]; ok {
			b.remaining -= item.Quantity
			balances[key] = b
		}
	}
	return balances, nil
}

func (s *Service) PurchaseReturnPage(ctx context.Context, req *purchasedto.PurchaseReturnQuery,
	projectID string) (*purchasedto.PurchaseReturnPageResp, error) {
	if req == nil || strings.TrimSpace(req.OrderID) == "" {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	order, err := s.m.GetPurchaseOrder(ctx, req.OrderID, pid)
	if err != nil {
		return nil, mapPurchaseOrderNotFound(err)
	}
	var balances map[returnStockKey]returnBalance
	err = s.m.ProjectTransaction(ctx, pid, func(tx *gorm.DB) error {
		var err error
		balances, err = s.returnBalancesTx(ctx, tx, pid, order.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	warehouses, err := s.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: pid})
	if err != nil {
		return nil, err
	}
	received := map[string]bool{}
	for k, b := range balances {
		received[k.warehouse] = received[k.warehouse] || b.remaining > 0
	}
	selected := strings.TrimSpace(req.WarehouseID)
	if selected != "" {
		if _, ok := received[selected]; !ok {
			return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
		}
	}
	result := &purchasedto.PurchaseReturnPageResp{SelectedProject: pid, OrderID: order.ID}
	for _, w := range warehouses {
		if w == nil {
			continue
		}
		open, ok := received[w.ID]
		if !ok {
			continue
		}
		result.Warehouses = append(result.Warehouses, purchasedto.ReceiptWarehouseOption{ID: w.ID, Code: w.Code, Name: w.Name, IsDefault: w.IsDefault})
		if selected == "" || (req.WarehouseID == "" && !received[selected] && open) {
			selected = w.ID
		}
	}
	result.WarehouseID = selected
	for k, b := range balances {
		if k.warehouse != selected {
			continue
		}
		row := purchasedto.PurchaseReturnRow{SKUCode: k.sku, ReceivedQty: b.received, ReturnableQty: max(0, b.remaining)}
		if b.cost != nil {
			row.BaseUnitCost = purchasedto.FormatMoney(*b.cost)
		} else {
			row.ReturnableQty = 0
		}
		result.Rows = append(result.Rows, row)
	}
	sort.Slice(result.Rows, func(i, j int) bool { return result.Rows[i].SKUCode < result.Rows[j].SKUCode })
	return result, nil
}

// SubmitPurchaseReturn 只接收 SKU 和本次数量。原始成本与可退量在锁定采购单后读取。
func (s *Service) SubmitPurchaseReturn(ctx context.Context, form *purchasedto.PurchaseReturnForm,
	operatorID, operatorName string) (string, error) {
	if form == nil || strings.TrimSpace(form.OrderID) == "" || len(form.SKUCode) != len(form.Quantity) {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	lines := make([]PurchaseReturnLine, 0, len(form.SKUCode))
	for i, sku := range form.SKUCode {
		raw := strings.TrimSpace(form.Quantity[i])
		if raw == "" {
			continue
		}
		qty, err := strconv.Atoi(raw)
		if err != nil || qty < 0 {
			return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
		}
		if qty > 0 {
			lines = append(lines, PurchaseReturnLine{SKUCode: sku, Quantity: qty})
		}
	}
	return s.ReturnPurchase(ctx, &PurchaseReturnReq{
		ProjectID: form.ProjectID, OrderID: form.OrderID, WarehouseID: form.WarehouseID,
		Reason: form.Reason, Lines: lines, AttachmentIDs: form.AttachmentIDs,
		OperatorID: operatorID, OperatorName: operatorName,
	})
}
