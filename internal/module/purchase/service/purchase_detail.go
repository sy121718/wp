package purchaseservice

import (
	"context"

	inventorycontract "go_wp/internal/module/inventory/contract"
	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
)

// 采购详情页：财务/退货/更正视图与详情页面数据聚合。
func (s *Service) PurchaseDetailPage(ctx context.Context, req *purchasedto.GetPurchaseOrderReq,
	projectID string, projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseDetailPageResp, error) {
	q := &purchasedto.GetPurchaseOrderReq{ProjectID: projectID, ID: req.ID}
	order, err := s.GetPurchaseOrder(ctx, q)
	if err != nil {
		return nil, err
	}
	view := purchasedto.BuildOrderView(order)
	d := &purchasedto.PurchaseDetailPageResp{
		Projects: projects, SelectedProject: projectID, Order: view, HasOrder: true, ListQuery: listQuery,
	}
	d.ApplyCapabilities(view.Status)
	if m, merr := s.ThreeWayCompare(ctx, projectID, req.ID); merr == nil {
		d.Match = m
	}
	d.Bills, d.Payments = s.orderFinanceRecords(ctx, projectID, req.ID)
	d.Returns = s.orderReturnViews(ctx, projectID, req.ID)
	if cerr := s.fillCorrectionView(ctx, d, order); cerr != nil {
		return nil, cerr
	}
	return d, nil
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

func (s *Service) orderBaseTotalOf(ctx context.Context, projectID string, o *purchasemodel.PurchaseOrderEntity) float64 {
	if o == nil {
		return 0
	}
	if o.BaseTotal > 0 {
		return o.BaseTotal
	}
	lines, err := s.m.ListPurchaseLines(ctx, o.ID, projectID)
	if err != nil {
		return 0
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

func (s *Service) orderFinanceRecords(ctx context.Context, projectID, orderID string) ([]purchasedto.OrderBillView, []purchasedto.OrderPaymentView) {
	var billsOut []purchasedto.OrderBillView
	if bills, err := s.m.ListBills(ctx, projectID, 500, 0); err == nil {
		for _, b := range bills {
			if b == nil || b.IsReversal || !containsID(b.OrderIDs, orderID) {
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
	}
	var paysOut []purchasedto.OrderPaymentView
	if pays, err := s.m.ListPayments(ctx, projectID, 500, 0); err == nil {
		for _, p := range pays {
			if p == nil || p.IsReversal || !containsID(p.OrderIDs, orderID) {
				continue
			}
			paysOut = append(paysOut, purchasedto.OrderPaymentView{
				PaymentNo: p.PaymentNo, Method: p.Method, Currency: p.Currency,
				Amount: purchasedto.FormatMoney(p.Amount), BaseAmount: purchasedto.FormatMoney(p.BaseAmount),
				PaidAt: p.PaidAt.Format("2006-01-02"), Remark: p.Remark,
			})
		}
	}
	return billsOut, paysOut
}

// orderReturnViews 取本单的退货记录（退货单已冻结，只读展示）。
func (s *Service) orderReturnViews(ctx context.Context, projectID, orderID string) []purchasedto.OrderReturnView {
	rows, err := s.m.ListReturnsByOrder(ctx, projectID, orderID)
	if err != nil {
		return nil
	}
	out := make([]purchasedto.OrderReturnView, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		out = append(out, purchasedto.OrderReturnView{
			ID: r.ID, ReturnNo: r.ReturnNo, WarehouseID: r.WarehouseID,
			Currency: r.Currency, BaseTotal: r.BaseTotal, Reason: r.Reason,
			OperatorName: r.OperatorName, CreateTime: r.CreateTime.Format("2006-01-02 15:04"),
		})
	}
	return out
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
	versions, herr := s.corrections.History(ctx, "purchase_order", order.ID)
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
func (s *Service) PurchaseReceiptPage(ctx context.Context, req *purchasedto.GetPurchaseOrderReq,
	projectID string, projects []projectcontract.ProjectResp, listQuery string) (*purchasedto.PurchaseReceiptPageResp, error) {
	q := &purchasedto.GetPurchaseOrderReq{ProjectID: projectID, ID: req.ID}
	order, err := s.GetPurchaseOrder(ctx, q)
	if err != nil {
		return nil, err
	}
	if !purchaseenums.IsReceivableStatus(order.Status) {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotReceivable)
	}
	warehouses, werr := s.inventory.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if werr != nil {
		return nil, werr
	}
	options := make([]purchasedto.ReceiptWarehouseOption, 0, len(warehouses))
	for _, w := range warehouses {
		if w == nil {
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
