package purchaseservice

import (
	"context"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
)

const maxReturnReasonRunes = 500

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

// PurchaseReturnLine 复用 DTO 退货行定义（支持可选原收货行与原批次追溯）。
type PurchaseReturnLine = purchasedto.PurchaseReturnItemReq

// ReturnPurchase 完成采购退货：按原收货行冻结成本出库（负流水），同步追溯扣减批次，写退货单并冻结。
func (s *Service) ReturnPurchase(ctx context.Context, req *PurchaseReturnReq) (string, error) {
	if req == nil || len(req.Lines) == 0 || strings.TrimSpace(req.WarehouseID) == "" {
		return "", purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || len([]rune(reason)) > maxReturnReasonRunes {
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
		receiptItemIDs := make([]string, 0, len(lines))
		for i := range lines {
			lines[i].SKUCode = strings.ToUpper(strings.TrimSpace(lines[i].SKUCode))
			lines[i].ReceiptItemID = strings.TrimSpace(lines[i].ReceiptItemID)
			lines[i].SourceBatchID = strings.TrimSpace(lines[i].SourceBatchID)
			if lines[i].ReceiptItemID != "" {
				receiptItemIDs = append(receiptItemIDs, lines[i].ReceiptItemID)
			}
		}
		receiptItemsByID := map[string]*purchasemodel.ReceiptItemEntity{}
		if len(receiptItemIDs) > 0 {
			fetched, ferr := s.m.ListReceiptItemsByIDsTx(ctx, tx, pid, receiptItemIDs)
			if ferr != nil {
				return ferr
			}
			for _, ri := range fetched {
				if ri != nil {
					receiptItemsByID[ri.ID] = ri
				}
			}
		}
		for i := range lines {
			l := &lines[i]
			if l.SKUCode == "" || l.Quantity <= 0 {
				return purchaseenums.Err(purchaseenums.ErrInvalidParam)
			}
			if l.ReceiptItemID != "" {
				ri, ok := receiptItemsByID[l.ReceiptItemID]
				if !ok || strings.ToUpper(strings.TrimSpace(ri.SKUCode)) != l.SKUCode {
					return purchaseenums.Err(purchaseenums.ErrInvalidParam)
				}
				// 未显式指定原批次时，自动从原收货行补齐 batch_id。
				if l.SourceBatchID == "" && ri.BatchID != nil && strings.TrimSpace(*ri.BatchID) != "" {
					l.SourceBatchID = strings.TrimSpace(*ri.BatchID)
				}
				if order == nil && l.UnitCost == nil && ri.BaseUnitCost != nil {
					l.UnitCost = ri.BaseUnitCost
				}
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
				if l.ReceiptItemID == "" && b.receiptItemID != "" {
					l.ReceiptItemID = b.receiptItemID
				}
				if l.SourceBatchID == "" && b.batchID != "" {
					l.SourceBatchID = b.batchID
				}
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
			Reason: reason, AttachmentIDs: jsonIDs64(attIDs),
			OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
			FrozenAt: &now, CreateTime: now,
		}
		if order != nil {
			ret.OrderID = &order.ID
		}
		if ierr := s.m.InsertPurchaseReturnTx(ctx, tx, ret); ierr != nil {
			return ierr
		}
		items := make([]*purchasemodel.PurchaseReturnItemEntity, 0, len(lines))
		stockLines := make([]inventorydto.StockChangeLineReq, 0, len(lines))
		for _, l := range lines {
			unit := 0.0
			if l.UnitCost != nil {
				unit = *l.UnitCost
			}
			lineBase := unit * float64(l.Quantity)
			item := &purchasemodel.PurchaseReturnItemEntity{
				ID: uuid.NewString(), ReturnID: returnID, ProjectID: pid,
				SKUCode: l.SKUCode, Quantity: l.Quantity,
				UnitCost: l.UnitCost, BaseAmount: lineBase, CreateTime: now,
			}
			if l.ReceiptItemID != "" {
				rid := l.ReceiptItemID
				item.ReceiptItemID = &rid
			}
			if l.SourceBatchID != "" {
				bid := l.SourceBatchID
				item.SourceBatchID = &bid
			}
			items = append(items, item)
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
		// 批次追溯扣减：优先按原收货批次精准扣减，无原批时自动 FIFO 扣减。
		if bp, ok := s.inventory.(inventorycontract.BatchInventoryPort); ok {
			for _, item := range items {
				deductReq := &inventorycontract.DeductBatchReq{
					ProjectID:    pid,
					WarehouseID:  wh.ID,
					SKUCode:      item.SKUCode,
					ActionType:   "purchase_return",
					RefType:      "purchase_return",
					RefID:        ret.ID,
					RefItemID:    item.ID,
					Quantity:     item.Quantity,
					Remark:       ret.Reason,
					OperatorID:   ret.OperatorID,
					OperatorName: ret.OperatorName,
				}
				if item.SourceBatchID != nil && strings.TrimSpace(*item.SourceBatchID) != "" {
					deductReq.Picks = []inventorycontract.BatchAllocationPick{{
						BatchID:  strings.TrimSpace(*item.SourceBatchID),
						Quantity: item.Quantity,
					}}
				}
				if _, derr := bp.DeductBatchTx(ctx, tx, deductReq); derr != nil {
					return derr
				}
			}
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
	receiptItemID       string
	batchID             string
}

// 退货抽屉与锁单后的提交按同一实际收货仓、同一 SKU 核算。沿用该仓最近一次有冻结成本的收货价与原收货批次。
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
		if strings.TrimSpace(item.ID) != "" {
			b.receiptItemID = strings.TrimSpace(item.ID)
		}
		if item.BatchID != nil && strings.TrimSpace(*item.BatchID) != "" {
			b.batchID = strings.TrimSpace(*item.BatchID)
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
	batchPairs := make([]batchLookupKey, 0, len(balances))
	for k, b := range balances {
		if k.warehouse == selected && b.batchID != "" {
			batchPairs = append(batchPairs, batchLookupKey{warehouseID: selected, skuCode: k.sku})
		}
	}
	batchNos := s.resolveBatchNos(ctx, pid, batchPairs)
	for k, b := range balances {
		if k.warehouse != selected {
			continue
		}
		row := purchasedto.PurchaseReturnRow{
			SKUCode:       k.sku,
			ReceivedQty:   b.received,
			ReturnableQty: max(0, b.remaining),
			ReceiptItemID: b.receiptItemID,
			SourceBatchID: b.batchID,
			SourceBatchNo: batchNos[b.batchID],
		}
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

// PurchaseReturnDetail 聚合采购退货只读详情抽屉所需的单头、汇率快照、凭证附件与退货行明细。
func (s *Service) PurchaseReturnDetail(ctx context.Context, projectID, returnID string) (*purchasedto.PurchaseReturnDetailResp, error) {
	id := strings.TrimSpace(returnID)
	if id == "" {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	ret, err := s.m.GetPurchaseReturn(ctx, pid, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, purchaseenums.Err(purchaseenums.ErrReturnNotFound)
		}
		return nil, err
	}
	items, err := s.m.ListPurchaseReturnItems(ctx, pid, ret.ID)
	if err != nil {
		return nil, err
	}
	whNames := s.warehouseNames(ctx, pid)
	baseCurrency := s.defaultBaseCurrency(ctx, pid)
	out := &purchasedto.PurchaseReturnDetailResp{
		ID:            ret.ID,
		ReturnNo:      ret.ReturnNo,
		WarehouseID:   ret.WarehouseID,
		WarehouseName: whNames[ret.WarehouseID],
		Currency:      ret.Currency,
		BaseCurrency:  baseCurrency,
		BaseTotal:     purchasedto.FormatMoney(ret.BaseTotal),
		Reason:        ret.Reason,
		OperatorName:  ret.OperatorName,
		CreateTime:    ret.CreateTime.Format("2006-01-02 15:04"),
	}
	if ret.OrderID != nil && strings.TrimSpace(*ret.OrderID) != "" {
		out.OrderID = strings.TrimSpace(*ret.OrderID)
		if ord, oerr := s.m.GetPurchaseOrder(ctx, out.OrderID, pid); oerr == nil && ord != nil {
			out.OrderCode = ord.Code
		}
	}
	if src, serr := s.m.GetSource(ctx, ret.SourceID, pid); serr == nil && src != nil {
		out.SourceName = src.Name
	}
	if ret.FXRate != nil && *ret.FXRate > 0 {
		out.FXRate = formatFXRate(*ret.FXRate)
		out.OrigTotal = purchasedto.FormatMoney(ret.BaseTotal / *ret.FXRate)
		out.HasOrigTotal = true
	} else if strings.EqualFold(ret.Currency, baseCurrency) || baseCurrency == "" {
		out.FXRate = "1"
		out.OrigTotal = out.BaseTotal
		out.HasOrigTotal = true
	}

	attIDs := decodeReceiptAttachmentIDs([]byte(ret.AttachmentIDs))
	if len(attIDs) > 0 {
		out.Attachments = s.returnAttachmentsOf(ctx, attIDs)
	}

	batchPairs := make([]batchLookupKey, 0, len(items))
	for _, it := range items {
		if it != nil && it.SourceBatchID != nil && strings.TrimSpace(*it.SourceBatchID) != "" {
			batchPairs = append(batchPairs, batchLookupKey{warehouseID: ret.WarehouseID, skuCode: it.SKUCode})
		}
	}
	batchNos := s.resolveBatchNos(ctx, pid, batchPairs)
	out.Items = make([]purchasedto.PurchaseReturnDetailItemView, 0, len(items))
	for _, it := range items {
		if it == nil {
			continue
		}
		rcptItemID := ""
		if it.ReceiptItemID != nil {
			rcptItemID = strings.TrimSpace(*it.ReceiptItemID)
		}
		srcBatchID := ""
		if it.SourceBatchID != nil {
			srcBatchID = strings.TrimSpace(*it.SourceBatchID)
		}
		unitCost := ""
		if it.UnitCost != nil {
			unitCost = purchasedto.FormatMoney(*it.UnitCost)
		}
		out.Items = append(out.Items, purchasedto.PurchaseReturnDetailItemView{
			ID:            it.ID,
			SKUCode:       it.SKUCode,
			Quantity:      it.Quantity,
			ReceiptItemID: rcptItemID,
			SourceBatchID: srcBatchID,
			SourceBatchNo: batchNos[srcBatchID],
			UnitCost:      unitCost,
			BaseAmount:    purchasedto.FormatMoney(it.BaseAmount),
		})
	}
	return out, nil
}

func (s *Service) returnAttachmentsOf(ctx context.Context, ids []int64) []purchasedto.ReturnAttachmentView {
	out := make([]purchasedto.ReturnAttachmentView, 0, len(ids))
	byID := make(map[int64]purchasedto.ReturnAttachmentView, len(ids))
	if s.media != nil {
		uids := make([]uint64, 0, len(ids))
		for _, id := range ids {
			if id > 0 {
				uids = append(uids, uint64(id))
			}
		}
		if resolved, err := s.media.ListByIDs(ctx, uids); err == nil {
			for _, m := range resolved {
				if m == nil || m.ID == 0 {
					continue
				}
				isImg := strings.EqualFold(m.FileType, "image") || strings.HasPrefix(strings.ToLower(m.MimeType), "image/")
				byID[int64(m.ID)] = purchasedto.ReturnAttachmentView{
					ID:       int64(m.ID),
					FileName: m.FileName,
					URL:      m.URL,
					IsImage:  isImg,
				}
			}
		}
	}
	for _, id := range ids {
		if v, ok := byID[id]; ok {
			out = append(out, v)
		} else {
			out = append(out, purchasedto.ReturnAttachmentView{ID: id})
		}
	}
	return out
}

func formatFXRate(v float64) string {
	s := strconv.FormatFloat(v, 'f', 6, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" {
		return "0"
	}
	return s
}

func mergeReturnReason(code, note string) string {
	c, n := strings.TrimSpace(code), strings.TrimSpace(note)
	switch {
	case c != "" && n != "":
		if c == n {
			return c
		}
		return c + "：" + n
	case c != "":
		return c
	default:
		return n
	}
}

// SubmitPurchaseReturn 只接收 SKU、数量与可选原收货行/原批次线索。原始成本与可退量在锁定采购单后读取。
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
			line := PurchaseReturnLine{SKUCode: sku, Quantity: qty}
			if i < len(form.ReceiptItemID) {
				line.ReceiptItemID = strings.TrimSpace(form.ReceiptItemID[i])
			}
			if i < len(form.SourceBatchID) {
				line.SourceBatchID = strings.TrimSpace(form.SourceBatchID[i])
			}
			lines = append(lines, line)
		}
	}
	return s.ReturnPurchase(ctx, &PurchaseReturnReq{
		ProjectID: form.ProjectID, OrderID: form.OrderID, WarehouseID: form.WarehouseID,
		Reason: mergeReturnReason(form.ReasonCode, form.Reason), Lines: lines, AttachmentIDs: form.AttachmentIDs,
		OperatorID: operatorID, OperatorName: operatorName,
	})
}
