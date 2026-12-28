package orderservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

// 阶段 E：订单详情页的业务区块与设置页。

// OrderProfitView 按工程与订单 ID 读取独立利润片段视图与权限校验所需订单头（未冻结时按统一口径估算）。
func (s *Service) OrderProfitView(ctx context.Context, projectID string, orderID uint64) (*orderdto.OrderProfitFragmentView, *orderdto.OrderResp, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	head, gerr := s.orders.GetByID(ctx, orderID, pid)
	if gerr != nil || head == nil {
		return nil, nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	profit := &orderdto.OrderProfitView{
		Estimate: head.FrozenAt == nil, CostTotal: head.CostTotal, ShipCostTotal: head.ShipCostTotal,
		FeeTotal: head.FeeTotal, RefundTotal: head.RefundTotal, ProfitAmount: head.ProfitAmount,
	}
	if head.FrozenAt == nil {
		items, ierr := s.items.ListByOrderID(ctx, orderID)
		if ierr != nil {
			return nil, nil, ierr
		}
		est, eerr := s.estimateProfitOf(ctx, head, items)
		if eerr != nil {
			return nil, nil, eerr
		}
		profit.ProfitAmount = est
	}
	return &orderdto.OrderProfitFragmentView{Profit: profit, Currency: head.FXBaseCode}, toOrderResp(head), nil
}

// OrderDetailBlocks 组装订单详情页的阶段 E 区块：金额拆解、利润、包裹、费用、售后、
// 完结后调整单与更正白名单（冻结态才下发）。
func (s *Service) OrderDetailBlocks(ctx context.Context, projectID string, orderID uint64, finance bool) (*orderdto.OrderEBlockViews, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	head, gerr := s.orders.GetByID(ctx, orderID, pid)
	if gerr != nil || head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	items, ierr := s.items.ListByOrderID(ctx, orderID)
	if ierr != nil {
		return nil, ierr
	}
	out := &orderdto.OrderEBlockViews{
		Amount: amountBreakdownOf(head),

		Frozen: head.FrozenAt != nil,
	}
	if head.FrozenAt != nil {
		out.FrozenAtText = head.FrozenAt.Format("2006-01-02 15:04")
		head.ProfitIsEstimated = false
	}
	if finance {
		out.Profit = &orderdto.OrderProfitView{
			Estimate: head.FrozenAt == nil, CostTotal: head.CostTotal, ShipCostTotal: head.ShipCostTotal,
			FeeTotal: head.FeeTotal, RefundTotal: head.RefundTotal, ProfitAmount: head.ProfitAmount,
		}
		if head.FrozenAt == nil {
			est, eerr := s.estimateProfitOf(ctx, head, items)
			if eerr != nil {
				return nil, eerr
			}
			out.Profit.ProfitAmount = est
		}
	} else {
		out.Amount.FeeTotal = 0
	}

	packages, perr := s.packageViews(ctx, pid, orderID, items)
	if perr != nil {
		return nil, perr
	}
	out.Packages = packages
	if s.enabledFeatures(pid, ptrString(head.SourceSiteID)).Has(projectcontract.FeatureTracking) {
		history, err := s.orders.TrackingHistory(ctx, pid, orderID)
		if err != nil {
			return nil, err
		}
		for _, e := range history {
			out.Tracking = append(out.Tracking, orderdto.TrackingEvent{TrackingNo: e.TrackingNo, CarrierName: e.CarrierName, OccurredAt: e.OccurredAt.UTC(), Status: e.Status, Location: e.Location, Detail: e.Detail})
		}
	}
	if !out.Frozen && slices.Contains(shippingWorkbenchStatuses, head.Status) {
		remaining, err := s.DispatchItems(ctx, pid, orderID)
		if err != nil {
			return nil, err
		}
		out.CanContinue = len(remaining) > 0
	}
	if finance {
		out.Fees = s.feeViews(ctx, pid, orderID)
	}
	out.Returns = s.returnBriefs(ctx, pid, orderID)
	for _, rt := range out.Returns {
		if slices.Contains(activeReturnStatuses, rt.Status) {
			out.AftersaleActive = true
			break
		}
	}
	out.Actions = orderActions(head.Status, out.Frozen, out.AftersaleActive)
	if out.Frozen && finance {
		out.PostAdjustments = s.postAdjustmentViews(ctx, pid, orderID)
		if err := s.fillOrderCorrection(ctx, out, head); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// amountBreakdownOf 把订单行头转成金额拆解。
func amountBreakdownOf(e *ordermodel.OrderEntity) *orderdto.OrderAmountBreakdown {
	fx := ""
	if e.FXRate != nil {
		fx = *e.FXRate
	}
	return &orderdto.OrderAmountBreakdown{
		Subtotal: e.Subtotal, DiscountAmount: e.DiscountAmount, CustomerShippingFee: e.CustomerShippingFee,
		TaxTotal: e.TaxTotal, Total: e.Total, RefundTotal: e.RefundTotal, FeeTotal: e.FeeTotal,
		BaseTotal: e.BaseTotal, BaseCustomerShipping: e.BaseCustomerShippingFee,
		Currency: e.Currency, FXRateText: fx, FXBaseCode: e.FXBaseCode,
	}
}

// packageViews 列分包与明细（同事务读方案 + 明细，再按订单行补展示名）。
func (s *Service) packageViews(ctx context.Context, projectID string, orderID uint64,
	items []*ordermodel.OrderItemEntity) ([]*orderdto.OrderPackageView, error) {
	byItem := make(map[uint64]*ordermodel.OrderItemEntity, len(items))
	for _, it := range items {
		byItem[it.ID] = it
	}
	out := []*orderdto.OrderPackageView{}
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		plans, perr := s.orders.ListPackagePlansTx(ctx, tx, projectID, orderID)
		if perr != nil {
			return perr
		}
		if len(plans) == 0 {
			return nil
		}
		planIDs := make([]string, 0, len(plans))
		for _, p := range plans {
			planIDs = append(planIDs, p.ID)
		}
		allLines, lerr := s.orders.ListPackagePlanItemsByPlanIDsTx(ctx, tx, projectID, planIDs)
		if lerr != nil {
			return lerr
		}
		linesByPlan := make(map[string][]*ordermodel.PackagePlanItemEntity, len(plans))
		for _, l := range allLines {
			linesByPlan[l.PackagePlanID] = append(linesByPlan[l.PackagePlanID], l)
		}
		for _, p := range plans {
			v := &orderdto.OrderPackageView{
				PackageNo: p.PackageNo, Status: p.Status, SourceRef: p.OutboundSourceRef,
				CarrierName: p.CarrierName, TrackingNo: p.TrackingNo,
				CanReverse: p.Status == "packed" && strings.TrimSpace(p.OutboundSourceRef) != "",
			}
			for _, l := range linesByPlan[p.ID] {
				row := &orderdto.OrderPackageLineView{Quantity: l.Quantity}
				if it := byItem[l.OrderItemID]; it != nil {
					row.ProductName, row.VariantLabel, row.SKU = it.ProductName, it.VariantLabel, it.SKU
				}
				v.Lines = append(v.Lines, row)
			}
			v.LineCount = len(v.Lines)
			out = append(out, v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// feeViews 列订单费用（支付手续费 / 退货运费 / 退款 / 其他）。
func (s *Service) feeViews(ctx context.Context, projectID string, orderID uint64) []*orderdto.OrderFeeView {
	rows, err := s.orders.ListFees(ctx, projectID, orderID)
	if err != nil {
		return nil
	}
	out := make([]*orderdto.OrderFeeView, 0, len(rows))
	for _, r := range rows {
		out = append(out, &orderdto.OrderFeeView{
			Kind: r.Kind, Currency: r.Currency, Amount: r.Amount, BaseAmount: r.BaseAmount,
			Reason: r.Reason, OperatorName: r.OperatorName, CreateTime: r.CreateTime.Format("2006-01-02 15:04"),
		})
	}
	return out
}

// returnBriefs 列订单售后（退货单）概要。
func (s *Service) returnBriefs(ctx context.Context, projectID string, orderID uint64) []*orderdto.OrderReturnBriefView {
	res, err := s.ListReturns(ctx, &orderdto.ReturnListReq{ProjectID: projectID, OrderID: orderID, Limit: 50})
	if err != nil || res == nil {
		return nil
	}
	out := make([]*orderdto.OrderReturnBriefView, 0, len(res.List))
	for _, r := range res.List {
		key, fallback := orderenums.ReturnStatusLabel(r.Status)
		out = append(out, &orderdto.OrderReturnBriefView{
			ID: r.ID, ReturnNo: r.ReturnNo, Status: r.Status, StatusKey: key, StatusFallback: fallback,
			Reason: r.Reason, RefundAmount: r.RefundAmount, CreateTime: r.CreateTime.Time().Format("2006-01-02 15:04"),
		})
	}
	return out
}

// postAdjustmentViews 列完结后调整单。
func (s *Service) postAdjustmentViews(ctx context.Context, projectID string, orderID uint64) []*orderdto.OrderPostAdjustmentView {
	rows, err := s.orders.ListPostAdjustments(ctx, projectID, orderID)
	if err != nil {
		return nil
	}
	out := make([]*orderdto.OrderPostAdjustmentView, 0, len(rows))
	for _, r := range rows {
		out = append(out, &orderdto.OrderPostAdjustmentView{
			Kind: r.Kind, Currency: r.Currency, Amount: r.Amount, BaseAmount: r.BaseAmount,
			AdjustDay: r.AdjustDay, Reason: r.Reason, OperatorName: r.OperatorName,
			CreateTime: r.CreateTime.Format("2006-01-02 15:04"),
		})
	}
	return out
}

// fillOrderCorrection 冻结态下补订单可更正字段白名单与版本历史。
func (s *Service) fillOrderCorrection(ctx context.Context, out *orderdto.OrderEBlockViews, e *ordermodel.OrderEntity) error {
	// 金额列是 bigint（分）：更正框必须提交整数分，不能格式化带小数点的元。
	out.CorrectionFields = []*orderdto.OrderCorrectionFieldView{
		{Key: "ship_name", Label: "oeCorrShipName", Value: e.ShipName},
		{Key: "ship_phone", Label: "oeCorrShipPhone", Value: e.ShipPhone},
		{Key: "ship_address", Label: "oeCorrShipAddr", Value: e.ShipAddress},
		{Key: "remark", Label: "oeCorrRemark", Value: e.Remark},
		{Key: "customer_shipping_fee", Label: "oeCorrShipFee", Value: strconv.FormatInt(e.CustomerShippingFee, 10)},
		{Key: "discount_amount", Label: "oeCorrDiscount", Value: strconv.FormatInt(e.DiscountAmount, 10)},
	}
	if s.corrections == nil {
		return nil
	}
	versions, err := s.corrections.History(ctx, e.ProjectID, "order", strconv.FormatUint(e.ID, 10))
	if err != nil {
		return err
	}
	for _, v := range versions {
		out.CorrectionVers = append(out.CorrectionVers, &orderdto.OrderCorrectionVersionView{
			Version: v.Version, CreateTime: v.CreateTime, OperatorName: v.OperatorName,
			Reason: v.Reason, Diff: v.Diff,
		})
	}
	return nil
}

// OrderSettingsPageData 读订单设置与入口收口链接（承运商 / 优惠码）。
func (s *Service) OrderSettingsPageData(ctx context.Context, projectID string) (*orderdto.OrderSettingsPageResp, error) {
	pid, err := s.settingsProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	settings, serr := s.GetOrderSettings(ctx, pid)
	if serr != nil {
		return nil, serr
	}
	return &orderdto.OrderSettingsPageResp{
		SelectedProject: pid, Settings: settings,
	}, nil
}

// SaveOrderSettingsPage 保存订单设置（页面写入口；操作人由控制器给出）。
func (s *Service) SaveOrderSettingsPage(ctx context.Context, form *orderdto.OrderSettingsFormReq,
	operatorID, operatorName string) error {
	if form == nil {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	in := &orderdto.OrderSettingsReq{
		UnpaidCancelMinutes: form.UnpaidCancelMinutes, PendingRemindDays: form.PendingRemindDays,
		ReturnWindowDays: form.ReturnWindowDays, OrderNoPrefix: form.OrderNoPrefix,
		AutoFinishEnabled: form.AutoFinishEnabled, AutoFinishDays: form.AutoFinishDays,
		AllowUnreservedOrder: form.AllowUnreservedOrder, AutoDispatchOnReserved: form.AutoDispatchOnReserved,
	}
	if err := s.SaveOrderSettings(ctx, form.ProjectID, in, operatorID, operatorName); err != nil {
		return err
	}
	return nil
}
