package purchaseservice

import (
	"context"
	"strings"

	inventorycontract "go_wp/internal/module/inventory/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
)

// PurchaseDetailPage 聚合采购首屏事实；财务与退货明细由独立片段读取。
func (s *Service) PurchaseDetailPage(ctx context.Context, id string,
	projectID string, projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseDetailPageResp, error) {
	order, lines, err := s.purchaseOrderWithLines(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	match, err := s.threeWayMatchOf(ctx, order, lines)
	if err != nil {
		return nil, err
	}
	receipts, err := s.orderReceiptItemsOf(ctx, order.ProjectID, order.ID)
	if err != nil {
		return nil, err
	}
	resp := s.purchaseOrderResp(ctx, order, lines, nil, nil)
	view := purchasedto.BuildOrderView(resp)
	d := &purchasedto.PurchaseDetailPageResp{
		Projects: projects, SelectedProject: order.ProjectID, Order: view, HasOrder: true, ListQuery: listQuery, Match: match, Receipts: receipts,
	}
	setPurchaseCapabilities(d, order)
	// 财务明细（账单/付款）与退货记录已迁入非默认页签按需加载（pd-finance / pd-extra），
	// 主详情页不再同步查询完整账单/付款/退货明细；顶部三单匹配仅走数据库侧轻量 SUM。
	if cerr := s.fillCorrectionView(ctx, d, resp); cerr != nil {
		return nil, cerr
	}
	return d, nil
}

// 单据可用动作与持锁写入共用状态机，冻结状态优先于单据状态。
func setPurchaseCapabilities(d *purchasedto.PurchaseDetailPageResp, order *purchasemodel.PurchaseOrderEntity) {
	d.CanPlace = assertPurchaseStatusAction(order, purchaseenums.PurchaseStatusOrdered) == nil
	d.CanFinish = assertPurchaseStatusAction(order, purchaseenums.PurchaseStatusFinished) == nil
	d.CanCancel = assertPurchaseStatusAction(order, purchaseenums.PurchaseStatusCancelled) == nil
	d.CanException = assertPurchaseStatusAction(order, purchaseenums.PurchaseStatusException) == nil
	d.CanResume = assertPurchaseStatusAction(order, purchaseTargetResume) == nil
	d.CanChangeStatus = d.CanPlace || d.CanFinish || d.CanCancel || d.CanException || d.CanResume
	d.CanReceipt = order.FrozenAt == nil && purchaseenums.IsReceivableStatus(order.Status)
}

type batchLookupKey struct {
	warehouseID string
	skuCode     string
}

func (s *Service) resolveBatchNos(ctx context.Context, projectID string, pairs []batchLookupKey) map[string]string {
	out := map[string]string{}
	bp, ok := s.inventory.(inventorycontract.BatchInventoryPort)
	if !ok || len(pairs) == 0 {
		return out
	}
	seen := make(map[batchLookupKey]struct{}, len(pairs))
	for _, p := range pairs {
		key := batchLookupKey{
			warehouseID: strings.TrimSpace(p.warehouseID),
			skuCode:     strings.ToUpper(strings.TrimSpace(p.skuCode)),
		}
		if key.warehouseID == "" || key.skuCode == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		batches, err := bp.ListActiveBatchesBySKU(ctx, projectID, key.warehouseID, key.skuCode)
		if err != nil {
			continue
		}
		for _, b := range batches {
			if b.ID != "" && b.BatchNo != "" {
				out[b.ID] = b.BatchNo
			}
		}
	}
	return out
}

func (s *Service) orderReceiptItemsOf(ctx context.Context, projectID, orderID string) ([]purchasedto.OrderReceiptItemView, error) {
	rows, err := s.m.ListOrderReceiptItems(ctx, projectID, orderID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	whNames := s.warehouseNames(ctx, projectID)
	pairs := make([]batchLookupKey, 0, len(rows))
	for _, r := range rows {
		if r != nil && r.BatchID != nil && strings.TrimSpace(*r.BatchID) != "" {
			pairs = append(pairs, batchLookupKey{warehouseID: r.WarehouseID, skuCode: r.SKUCode})
		}
	}
	batchNos := s.resolveBatchNos(ctx, projectID, pairs)
	out := make([]purchasedto.OrderReceiptItemView, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		batchID := ""
		if r.BatchID != nil {
			batchID = strings.TrimSpace(*r.BatchID)
		}
		baseCost := ""
		if r.BaseUnitCost != nil {
			baseCost = purchasedto.FormatMoney(*r.BaseUnitCost)
		}
		out = append(out, purchasedto.OrderReceiptItemView{
			ID:            r.ID,
			ReceiptCode:   r.ReceiptCode,
			WarehouseName: whNames[r.WarehouseID],
			SKUCode:       r.SKUCode,
			Quantity:      r.Quantity,
			UnitPrice:     purchasedto.FormatMoney(r.UnitPrice),
			BaseUnitCost:  baseCost,
			BatchID:       batchID,
			BatchNo:       batchNos[batchID],
			ReceivedAt:    r.ReceivedAt.Format("2006-01-02 15:04"),
		})
	}
	return out, nil
}

func (s *Service) computeOrderBase(ctx context.Context, projectID, currency string,
	shippingFee, taxFee, otherFee float64, lines []*purchasemodel.PurchaseLineEntity) (*float64, *int64, float64, error) {
	total := shippingFee + taxFee + otherFee
	for _, l := range lines {
		if l != nil {
			total += float64(l.Quantity) * l.UnitPrice
		}
	}
	if total <= 0 {
		return nil, nil, 0, nil
	}
	fxRate, fxID, base, err := s.freezeFX(ctx, projectID, currency, total)
	if err != nil {
		return nil, nil, 0, err
	}
	return fxRate, fxID, base, nil
}

func orderBaseTotalOf(o *purchasemodel.PurchaseOrderEntity, lines []*purchasemodel.PurchaseLineEntity) float64 {
	if o.BaseTotal > 0 {
		return o.BaseTotal
	}
	total := o.ShippingFee + o.TaxFee + o.OtherFee
	for _, l := range lines {
		if l != nil {
			total += float64(l.Quantity) * l.UnitPrice
		}
	}
	if o.FXRate != nil && *o.FXRate > 0 {
		return total * *o.FXRate
	}
	return total
}

// OrderFinancePanel 单次校验采购单归属并取关联非冲销账单与付款，供按需财务片段直接渲染（避免控制器重复查单）。
func (s *Service) OrderFinancePanel(ctx context.Context, projectID, orderID string) (*purchasedto.OrderFinancePanelResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	order, oerr := s.m.GetPurchaseOrder(ctx, orderID, pid)
	if oerr != nil {
		return nil, mapPurchaseOrderNotFound(oerr)
	}
	bills, pays, rerr := s.orderFinanceRecordsOf(ctx, pid, order.ID)
	if rerr != nil {
		return nil, rerr
	}
	return &purchasedto.OrderFinancePanelResp{
		SelectedProject: pid,
		OrderID:         order.ID,
		SourceID:        order.SourceID,
		Bills:           bills,
		Payments:        pays,
	}, nil
}

func (s *Service) orderFinanceRecordsOf(ctx context.Context, pid, orderID string) (
	[]purchasedto.OrderBillView, []purchasedto.OrderPaymentView, error) {
	bills, berr := s.m.ListBillsByOrder(ctx, pid, orderID)
	if berr != nil {
		return nil, nil, berr
	}
	billsOut := make([]purchasedto.OrderBillView, 0, len(bills))
	for _, b := range bills {
		if b == nil || b.IsReversal {
			continue
		}
		dueAt := ""
		if b.DueAt != nil {
			dueAt = b.DueAt.Format("2006-01-02")
		}
		billsOut = append(billsOut, purchasedto.OrderBillView{
			BillNo: b.BillNo, Currency: b.Currency,
			Amount: purchasedto.FormatMoney(b.Amount), BaseAmount: purchasedto.FormatMoney(b.BaseAmount),
			BookedAt: b.BookedAt.Format("2006-01-02"), DueAt: dueAt, Remark: b.Remark,
		})
	}
	pays, perr := s.m.ListPaymentsByOrder(ctx, pid, orderID)
	if perr != nil {
		return nil, nil, perr
	}
	paysOut := make([]purchasedto.OrderPaymentView, 0, len(pays))
	for _, p := range pays {
		if p == nil || p.IsReversal {
			continue
		}
		paysOut = append(paysOut, purchasedto.OrderPaymentView{
			PaymentNo: p.PaymentNo, Method: p.Method, Currency: p.Currency,
			Amount: purchasedto.FormatMoney(p.Amount), BaseAmount: purchasedto.FormatMoney(p.BaseAmount),
			PaidAt: p.PaidAt.Format("2006-01-02"), Remark: p.Remark,
		})
	}
	return billsOut, paysOut, nil
}

// OrderReturnsPanel 一次校验采购单归属，取退货明细和关联单据上的去重凭证数。
func (s *Service) OrderReturnsPanel(ctx context.Context, projectID, orderID string) (*purchasedto.OrderReturnsPanelResp, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if _, oerr := s.m.GetPurchaseOrder(ctx, orderID, pid); oerr != nil {
		return nil, mapPurchaseOrderNotFound(oerr)
	}
	rows, err := s.m.ListReturnsByOrder(ctx, pid, orderID)
	if err != nil {
		return nil, err
	}
	baseCurrency := s.defaultBaseCurrency(ctx, pid)
	whNames := s.warehouseNames(ctx, pid)
	out := make([]purchasedto.OrderReturnView, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		out = append(out, purchasedto.OrderReturnView{
			ID: r.ID, ReturnNo: r.ReturnNo, WarehouseID: r.WarehouseID, WarehouseName: whNames[r.WarehouseID],
			Currency: r.Currency, BaseCurrency: baseCurrency, BaseTotal: r.BaseTotal, Reason: r.Reason,
			OperatorName: r.OperatorName, CreateTime: r.CreateTime.Format("2006-01-02 15:04"),
		})
	}
	count, err := s.m.CountOrderAttachments(ctx, pid, orderID)
	if err != nil {
		return nil, err
	}
	return &purchasedto.OrderReturnsPanelResp{
		SelectedProject: pid,
		OrderID:         orderID,
		Returns:         out,
		AttachmentCount: count,
	}, nil
}

// fillCorrectionView 在冻结态下补更正字段白名单与版本历史；未冻结不下发（走常规编辑）。
func (s *Service) fillCorrectionView(ctx context.Context, d *purchasedto.PurchaseDetailPageResp,
	order *purchasedto.PurchaseOrderResp) error {
	d.Frozen = order.Frozen
	if !order.Frozen {
		return nil
	}
	if s.corrections == nil {
		return missingDependencyError()
	}
	d.CorrectionFields = []purchasedto.CorrectionFieldView{
		{Key: "remark", Label: "corrRemark", Value: order.Remark},
		{Key: "shipping_fee", Label: "corrShipping", Value: purchasedto.FormatMoney(order.ShippingFee)},
		{Key: "tax_fee", Label: "corrTax", Value: purchasedto.FormatMoney(order.TaxFee)},
		{Key: "other_fee", Label: "corrOther", Value: purchasedto.FormatMoney(order.OtherFee)},
	}
	versions, herr := s.corrections.History(ctx, order.ProjectID, "purchase_order", order.ID)
	if herr != nil {
		return herr
	}
	for _, v := range versions {
		d.Versions = append(d.Versions, purchasedto.CorrectionVersionView{
			Version: v.Version, CreateTime: v.CreateTime, OperatorName: v.OperatorName,
			Reason: v.Reason, Diff: v.Diff,
		})
	}
	return nil
}

// PurchaseReceiptPage 聚合登记入库抽屉所需的业务事实：可收货校验、落仓候选。
func (s *Service) PurchaseReceiptPage(ctx context.Context, id string,
	projectID string, projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseReceiptPageResp, error) {
	q := &purchasedto.GetPurchaseOrderReq{ProjectID: projectID, ID: id}
	order, err := s.GetPurchaseOrder(ctx, q)
	if err != nil {
		return nil, err
	}
	if !order.CanReceipt {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotReceivable)
	}
	warehouses, werr := s.inventory.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if werr != nil {
		return nil, werr
	}
	options := make([]purchasedto.ReceiptWarehouseOption, 0, len(warehouses))
	for _, w := range warehouses {
		if w == nil || w.ProjectID != projectID || (w.Status != "" && w.Status != "active") {
			continue
		}
		options = append(options, purchasedto.ReceiptWarehouseOption{
			ID: w.ID, Code: w.Code, Name: w.Name, IsDefault: w.IsDefault,
		})
	}
	return &purchasedto.PurchaseReceiptPageResp{
		Projects: projects, SelectedProject: projectID,
		Order:      purchasedto.BuildOrderView(order),
		HasOrder:   true,
		RequestID:  purchasedto.NewRequestID(),
		ListQuery:  listQuery,
		Warehouses: options,
	}, nil
}
