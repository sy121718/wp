package orderservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"strconv"
	"strings"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/export"
)

func (s *Service) GetOrder(ctx context.Context, req *orderdto.GetOrderReq) (res *orderdto.OrderDetailResp, err error) {
	if req == nil || req.OrderID == 0 || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	head, err := s.orders.GetByID(ctx, req.OrderID, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	return s.detailOf(ctx, head)
}

func (s *Service) detailOf(ctx context.Context, head *ordermodel.OrderEntity) (res *orderdto.OrderDetailResp, err error) {
	orderID := head.ID
	items, err := s.items.ListByOrderID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	logs, err := s.logs.ListByOrderID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	res = &orderdto.OrderDetailResp{
		Head:  toOrderResp(head),
		Items: make([]*orderdto.OrderItemResp, 0, len(items)),
		Logs:  make([]*orderdto.StatusLogResp, 0, len(logs)),
	}
	if head.TaxTotal > 0 {
		res.Head.TaxRefundedTotal, err = s.orders.TaxRefunded(ctx, head.ProjectID, head.ID)
		if err != nil {
			return nil, err
		}
	}
	for _, it := range items {
		res.Items = append(res.Items, &orderdto.OrderItemResp{
			TaxSnapshot: json.Or(it.TaxSnapshot, "{}"), MembershipDiscount: it.MembershipDiscount, RuleDiscount: it.RuleDiscount, DiscountSnapshot: json.Or(it.DiscountSnapshot, "{}"),
			CouponDiscount: it.CouponDiscount, CouponSnapshot: json.Or(it.CouponSnapshot, "{}"),
			ID: it.ID, ProductID: it.ProductID, VariantID: it.VariantID, PurchaseSnapshot: json.Or(it.PurchaseSnapshot, "{}"),
			ProductName: it.ProductName, VariantLabel: it.VariantLabel, SKU: it.SKU,
			UnitPrice: it.UnitPrice, Quantity: it.Quantity,
			LineSubtotal: it.LineSubtotal, LineDiscount: it.LineDiscount,
			LineTax: it.LineTax, LineTotal: it.LineTotal,
			SKULines: json.Or(it.SKULines, "[]"), CategorySnapshot: json.Or(it.CategorySnapshot, "[]"),
			BrandSnapshot: it.BrandSnapshot, ImageURL: it.ImageURL, IsBundle: it.IsBundle,
		})
	}
	for _, lg := range logs {
		res.Logs = append(res.Logs, &orderdto.StatusLogResp{
			FromStatus: lg.FromStatus, ToStatus: lg.ToStatus,
			OperatorType: lg.OperatorType, OperatorName: lg.OperatorName,
			Remark: lg.Remark, CreateTime: utils.NewJSONTime(lg.CreateTime),
		})
	}
	if err := s.hydrateOrderStatusFacts(ctx, head.ProjectID, []*orderdto.OrderResp{res.Head}); err != nil {
		return nil, err
	}
	return res, nil
}

// 页码用于交互查询；偏移量用于导出，越界时应返回空列表。
func orderListRange(page, offset, limit int) (int, pagination.Range) {
	_, limit = pagination.NormalizePageOrDefault(page, limit, 20, 200)
	if page > 0 {
		return limit, pagination.ByPage(page, limit)
	}
	return limit, pagination.ByOffset(offset, limit)
}

// ExportOrders 只按偏移量读取，整页恰好到达总数时不再请求下一页。
func (s *Service) ExportOrders(ctx context.Context, project string, query *orderdto.OrderExportQuery) ([]orderdto.OrderExportRow, error) {
	if query == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := orderdto.ListOrderReq{
		ProjectID: project, Status: query.Status, Keyword: strings.TrimSpace(query.Keyword),
		PaymentMethod: strings.TrimSpace(query.PaymentMethod), CreatedVia: strings.TrimSpace(query.CreatedVia),
		SourceSiteID: query.SourceSiteID, ProductID: query.ProductID, From: query.From, To: query.To, Limit: 200,
	}
	for _, raw := range query.IDs {
		for _, part := range strings.Split(raw, ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 63)
			if err != nil || id == 0 {
				return nil, orderenums.Err(orderenums.ErrInvalidParam)
			}
			req.IDs = append(req.IDs, id)
		}
	}
	var rows []orderdto.OrderExportRow
	for {
		req.Offset = len(rows)
		page, err := s.ListOrders(ctx, &req)
		if err != nil {
			return nil, err
		}
		if page.Total > export.MaxRows || len(rows)+len(page.List) > export.MaxRows {
			return nil, export.ErrTooManyRows
		}
		for _, o := range page.List {
			rows = append(rows, orderdto.OrderExportRow{
				OrderResp: o, SubtotalMajor: float64(o.Subtotal) / 100, DiscountMajor: float64(o.DiscountTotal) / 100,
				ShippingMajor: float64(o.ShippingTotal) / 100, TotalMajor: float64(o.Total) / 100,
				PaymentName: utils.FirstNonEmpty(o.PaymentMethodTitle, o.PaymentMethod), CreatedAt: o.CreateTime.String(),
			})
		}
		if len(page.List) < req.Limit || int64(len(rows)) >= page.Total {
			return rows, nil
		}
	}
}

func (s *Service) ListOrders(ctx context.Context, req *orderdto.ListOrderReq) (res *orderdto.OrderListResp, err error) {
	if req == nil || req.ProjectID == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeOptionalRange(req.From, req.To)
	if err != nil {
		return nil, err
	}
	// 状态多选：显式状态用逗号/空格分隔时按多值筛选。
	var statuses []string
	statusRaw := strings.TrimSpace(req.Status)
	singleStatus := statusRaw
	if strings.ContainsAny(statusRaw, ",， ") {
		singleStatus = ""
		fields := strings.FieldsFunc(statusRaw, func(r rune) bool { return r == ',' || r == '，' || r == ' ' })
		seen := make(map[string]bool, len(fields))
		for _, f := range fields {
			if !isOrderStatus(f) || seen[f] {
				continue
			}
			seen[f] = true
			statuses = append(statuses, f)
		}
		if len(statuses) == 0 {
			singleStatus = statusRaw
		}
	}
	limit, resolve := orderListRange(req.Page, req.Offset, req.Limit)
	filter := ordermodel.OrderFilter{
		ProjectID:     req.ProjectID,
		Status:        singleStatus,
		Statuses:      statuses,
		UserID:        req.UserID,
		Keyword:       req.Keyword,
		PaymentMethod: req.PaymentMethod,
		CreatedVia:    req.CreatedVia,
		SourceSiteID:  normalizeSourceSiteFilter(req.SourceSiteID),
		ProductID:     strings.TrimSpace(req.ProductID),
		CreatedFrom:   from,
		CreatedTo:     to,
		IDs:           req.IDs,
	}
	list, total, err := s.orders.List(ctx, filter, resolve)
	if err != nil {
		return nil, err
	}
	countsAll, counts, err := s.orders.CountStatusBuckets(ctx, req.ProjectID, req.IDs, filter.SourceSiteID)
	if err != nil {
		return nil, err
	}
	res = &orderdto.OrderListResp{TrackingEnabled: s.enabledFeatures(req.ProjectID, "").Has(projectcontract.FeatureTracking), Pagination: pagination.NewPage(total, req.Page, limit),
		List:      make([]*orderdto.OrderResp, 0, len(list)),
		Total:     total,
		Counts:    counts,
		CountsAll: countsAll,
	}
	if req.Page > 0 {
		res.Page, res.Limit = res.Pagination.Page, limit
	}
	if from != nil {
		res.From = from.Format(utils.LayoutDay)
	}
	if to != nil {
		res.To = to.AddDate(0, 0, -1).Format(utils.LayoutDay)
	}
	for _, e := range list {
		res.List = append(res.List, toOrderResp(e))
	}
	if err := s.hydrateOrderStatusFacts(ctx, req.ProjectID, res.List); err != nil {
		return nil, err
	}
	return res, nil
}

// normalizeOptionalRange 把可空的下单日起止收敛成半开区间：
// 空串表示该端不限；to 的次日零点是上界。两端都有时才校验先后。
func normalizeOptionalRange(rawFrom, rawTo string) (from, to *time.Time, err error) {
	rawFrom, rawTo = strings.TrimSpace(rawFrom), strings.TrimSpace(rawTo)
	var dayFrom, dayTo time.Time
	var okFrom, okTo bool
	if rawFrom != "" {
		if dayFrom, okFrom = parseDay(rawFrom); !okFrom {
			return nil, nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	if rawTo != "" {
		if dayTo, okTo = parseDay(rawTo); !okTo {
			return nil, nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	if okFrom && okTo && !dayFrom.Before(dayTo.AddDate(0, 0, 1)) {
		return nil, nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if okFrom {
		from = &dayFrom
	}
	if okTo {
		end := dayTo.AddDate(0, 0, 1)
		to = &end
	}
	return from, to, nil
}

func (s *Service) GetOrderByNo(ctx context.Context, req *orderdto.GetOrderByNoReq) (res *orderdto.OrderResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.OrderNo) == "" {
		return nil, orderenums.Err(orderenums.ErrOrderNoInvalid)
	}
	head, err := s.orders.GetByNo(ctx, req.ProjectID, strings.TrimSpace(req.OrderNo))
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	return toOrderResp(head), nil
}

func (s *Service) ListVisitorOrders(ctx context.Context, req *orderdto.VisitorOrderListReq) (res *orderdto.VisitorOrderListResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if req.UserID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	uid := req.UserID
	page, limit := pagination.NormalizePageOrDefault(req.Page, req.Limit, 20, 50)
	list, total, err := s.orders.List(ctx, ordermodel.OrderFilter{
		ProjectID: req.ProjectID,
		Status:    req.Status,
		UserID:    &uid,
	}, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	res = &orderdto.VisitorOrderListResp{
		Pagination: pagination.NewPage(total, page, limit),
		List:       make([]*orderdto.VisitorOrderResp, 0, len(list)),
		Total:      total,
	}
	for _, e := range list {
		res.List = append(res.List, toVisitorOrderResp(e))
	}
	return res, nil
}

func (s *Service) GetVisitorOrder(ctx context.Context, req *orderdto.VisitorOrderDetailReq) (res *orderdto.VisitorOrderDetailResp, err error) {
	if req == nil || req.OrderID == 0 || req.UserID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	head, err := s.orders.GetByIDForUser(ctx, req.ProjectID, req.OrderID, req.UserID)
	if err != nil {
		return nil, err
	}
	if head == nil {

		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if pid := strings.TrimSpace(req.ProjectID); pid != "" && head.ProjectID != pid {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	items, err := s.items.ListByOrderID(ctx, head.ID)
	if err != nil {
		return nil, err
	}
	logs, err := s.logs.ListByOrderID(ctx, head.ID)
	if err != nil {
		return nil, err
	}
	res = &orderdto.VisitorOrderDetailResp{Head: toVisitorOrderResp(head), Items: make([]*orderdto.VisitorOrderItemResp, 0, len(items)), Logs: make([]*orderdto.VisitorOrderLogResp, 0, len(logs))}
	for _, it := range items {
		res.Items = append(res.Items, &orderdto.VisitorOrderItemResp{ID: it.ID, ProductName: it.ProductName, VariantLabel: it.VariantLabel, SKU: it.SKU, UnitPrice: it.UnitPrice, Quantity: it.Quantity, LineTotal: it.LineTotal})
	}
	for _, log := range logs {
		res.Logs = append(res.Logs, &orderdto.VisitorOrderLogResp{FromStatus: log.FromStatus, ToStatus: log.ToStatus, CreateTime: utils.NewJSONTime(log.CreateTime)})
	}
	return res, nil
}

func toOrderResp(e *ordermodel.OrderEntity) *orderdto.OrderResp {
	r := &orderdto.OrderResp{
		ID: e.ID, ProjectID: e.ProjectID, OrderNo: e.OrderNo, Status: e.Status,
		ReserveStatus: normalizeReserveStatus(e.ReserveStatus),
		FulfillError:  e.FulfillError,
		MissingSKUs:   ParseMissingSKUsFromFulfillError(e.FulfillError),
		UserID:        e.UserID, CustomerEmail: e.CustomerEmail, CustomerName: e.CustomerName,
		CustomerPhone: e.CustomerPhone, Currency: e.Currency,
		TaxSnapshot: json.Or(e.TaxSnapshot, "{}"), TaxAddedTotal: e.TaxAddedTotal, PricesIncludeTax: e.PricesIncludeTax, NetSubtotal: e.NetSubtotal, Subtotal: e.Subtotal, DiscountTotal: e.DiscountTotal, MembershipDiscountTotal: e.MembershipDiscountTotal,
		ShippingTotal: e.ShippingTotal, TaxTotal: e.TaxTotal, Total: e.Total,
		ShipName: e.ShipName, ShipPhone: e.ShipPhone, ShipProvince: e.ShipProvince,
		ShipCity: e.ShipCity, ShipDistrict: e.ShipDistrict, ShipAddress: e.ShipAddress, ShipZip: e.ShipZip,
		ShipCountry: e.ShipCountry,
		BillName:    e.BillName, BillPhone: e.BillPhone, BillProvince: e.BillProvince,
		BillCity: e.BillCity, BillDistrict: e.BillDistrict, BillAddress: e.BillAddress, BillZip: e.BillZip,
		BillCountry:   e.BillCountry,
		PaymentMethod: e.PaymentMethod, PaymentMethodTitle: e.PaymentMethodTitle,
		TransactionID: e.TransactionID, PaidAt: utils.NewJSONTimePtr(e.PaidAt), CompletedAt: utils.NewJSONTimePtr(e.CompletedAt),
		CreatedVia: e.CreatedVia, IPAddress: e.IPAddress, UserAgent: e.UserAgent,
		AdminNote: e.AdminNote, Remark: e.Remark, CancelReason: e.CancelReason,
		CreateTime: utils.NewJSONTime(e.CreateTime), UpdateTime: utils.NewJSONTime(e.UpdateTime),
		FXRate: derefString(e.FXRate), FXBaseCode: e.FXBaseCode,
		BaseTotal: e.BaseTotal, CustomerShippingFee: e.CustomerShippingFee,
		BaseCustomerShippingFee: e.BaseCustomerShippingFee, DiscountAmount: e.DiscountAmount,
		CostTotal: e.CostTotal, ShipCostTotal: e.ShipCostTotal, FeeTotal: e.FeeTotal,
		RefundTotal: e.RefundTotal, ProfitAmount: e.ProfitAmount, ProfitIsEstimated: e.ProfitIsEstimated,
		FrozenAt: utils.NewJSONTimePtr(e.FrozenAt), ReturnWindowDaysSnapshot: e.ReturnWindowDaysSnapshot,
	}
	if len(e.Attribution) > 0 {
		var a orderdto.Attribution
		if uerr := json.Unmarshal(e.Attribution, &a); uerr == nil {
			r.Attribution = &a
		}
	}
	if tn := strings.TrimSpace(e.TrackingNo); tn != "" {
		r.TrackingNos = []string{tn}
	}
	return r
}

func (s *Service) GetOrderDetailByNo(ctx context.Context, req *orderdto.GetOrderByNoReq) (res *orderdto.OrderDetailResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.OrderNo) == "" {
		return nil, orderenums.Err(orderenums.ErrOrderNoInvalid)
	}
	head, err := s.orders.GetByNo(ctx, strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.OrderNo))
	if err != nil {
		return nil, err
	}
	if head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	return s.detailOf(ctx, head)
}

func (s *Service) hydrateOrderStatusFacts(ctx context.Context, projectID string, orders []*orderdto.OrderResp) error {
	if len(orders) == 0 || strings.TrimSpace(projectID) == "" {
		return nil
	}
	ids := make([]uint64, 0, len(orders))
	for _, o := range orders {
		if o != nil && o.ID > 0 {
			ids = append(ids, o.ID)
		}
	}
	facts, err := s.orders.StatusFactsByOrderIDs(ctx, projectID, ids)
	if err != nil {
		return err
	}
	trackingMap, err := s.orders.TrackingNosByOrderIDs(ctx, projectID, ids)
	if err != nil {
		return err
	}
	for _, o := range orders {
		if o == nil {
			continue
		}
		f := facts[o.ID]
		o.ItemQty = f.ItemQty
		o.ShippedQty = f.ShippedQty
		o.PackageCount = f.PackageCount
		o.ShippedPackageCount = f.ShippedPackageCount
		o.ReturnedQty = f.ReturnedQty
		o.TrackingNos = MergeTrackingNos(trackingMap[o.ID], o.TrackingNos)
		refunded := o.RefundTotal
		if f.ReturnRefundAmount > refunded {
			refunded = f.ReturnRefundAmount
		}
		if o.Status == ordermodel.OrderStatusRefunded && refunded == 0 {
			refunded = o.Total
		}
		o.RefundedAmount = refunded
		o.PartialRefund = refunded > 0 && refunded < o.Total
		o.PartialReturn = o.ReturnedQty > 0 && o.ReturnedQty < o.ItemQty
	}
	return nil
}

func toVisitorOrderResp(e *ordermodel.OrderEntity) *orderdto.VisitorOrderResp {
	return &orderdto.VisitorOrderResp{ID: e.ID, OrderNo: e.OrderNo, Status: e.Status, Currency: e.Currency,
		Subtotal: e.Subtotal, DiscountTotal: e.DiscountTotal, ShippingTotal: e.ShippingTotal, TaxTotal: e.TaxTotal, Total: e.Total,
		ShipName: e.ShipName, ShipPhone: e.ShipPhone, ShipProvince: e.ShipProvince, ShipCity: e.ShipCity, ShipDistrict: e.ShipDistrict, ShipAddress: e.ShipAddress, ShipZip: e.ShipZip, ShipCountry: e.ShipCountry,
		PaymentMethod: e.PaymentMethod, PaymentMethodTitle: e.PaymentMethodTitle, PaidAt: utils.NewJSONTimePtr(e.PaidAt), CompletedAt: utils.NewJSONTimePtr(e.CompletedAt), Remark: e.Remark, CancelReason: e.CancelReason, CreateTime: utils.NewJSONTime(e.CreateTime)}
}

// derefString 解引用可空字符串（展示用）。
func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func normalizeSourceSiteFilter(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.EqualFold(s, ordermodel.OrderSourceSiteNone) {
		return ordermodel.OrderSourceSiteNone
	}
	return s
}

// isOrderStatus 判定是否为订单状态值（多状态筛选的输入白名单）。
func isOrderStatus(v string) bool {
	switch v {
	case ordermodel.OrderStatusPending, ordermodel.OrderStatusPaid,
		ordermodel.OrderStatusReadyToShip, ordermodel.OrderStatusPartialShipped,
		ordermodel.OrderStatusShipped, ordermodel.OrderStatusReshipping,
		ordermodel.OrderStatusCompleted, ordermodel.OrderStatusCancelled,
		ordermodel.OrderStatusRefunded, ordermodel.OrderStatusFailed:
		return true
	default:
		return false
	}
}

// ListPageParams 兼容查询中的偏移量。显式页码优先，默认每页 20 条。
func ListPageParams(rawPage, rawLimit, rawOffset string) (int, int) {
	page, limit := pagination.ParsePageParams(rawPage, rawLimit)
	if strings.TrimSpace(rawPage) == "" {
		if offset, err := strconv.Atoi(strings.TrimSpace(rawOffset)); err == nil && offset > 0 {
			page = offset/limit + 1
		}
	}
	return page, limit
}

// OrderListFilter 统一订单列表筛选值，保留后台手工单的无来源标识。
func OrderListFilter(query *orderdto.OrderListPageQuery) orderdto.OrderPageFilter {
	sourceSiteID := strings.TrimSpace(query.SourceSiteID)
	if strings.EqualFold(sourceSiteID, orderdto.OrderSourceSiteNone) {
		sourceSiteID = orderdto.OrderSourceSiteNone
	}
	return orderdto.OrderPageFilter{
		Status:        strings.TrimSpace(query.Status),
		Keyword:       strings.TrimSpace(query.Keyword),
		PaymentMethod: strings.TrimSpace(query.PaymentMethod),
		CreatedVia:    strings.TrimSpace(query.CreatedVia),
		SourceSiteID:  sourceSiteID,
		ProductID:     strings.TrimSpace(query.ProductID),
		From:          strings.TrimSpace(query.From),
		To:            strings.TrimSpace(query.To),
	}
}

// MergeTrackingNos 将多组运单号按出现顺序去重并过滤空白。
func MergeTrackingNos(groups ...[]string) []string {
	var out []string
	var seen map[string]struct{}
	for _, g := range groups {
		for _, raw := range g {
			tn := strings.TrimSpace(raw)
			if tn == "" {
				continue
			}
			if seen == nil {
				seen = make(map[string]struct{}, len(g))
			}
			if _, ok := seen[tn]; ok {
				continue
			}
			seen[tn] = struct{}{}
			out = append(out, tn)
		}
	}
	return out
}

// DefaultOrderListDateRange 返回订单列表默认的近 30 天（UTC，含首尾）日期区间。
func DefaultOrderListDateRange(now time.Time) (from, to string) {
	end := now.UTC()
	start := end.AddDate(0, 0, -29)
	return start.Format(utils.LayoutDay), end.Format(utils.LayoutDay)
}

// ResolveOrderListFilter 解析订单列表筛选条件：未指定 from/to/preset/allDates=1 时默认回填近 30 天（UTC）。
func ResolveOrderListFilter(query *orderdto.OrderListPageQuery, now time.Time) (filter orderdto.OrderPageFilter, defaultWindow bool, allDates bool) {
	if query == nil {
		from, to := DefaultOrderListDateRange(now)
		return orderdto.OrderPageFilter{From: from, To: to}, true, false
	}
	filter = OrderListFilter(query)
	if filter.From != "" || filter.To != "" {
		return filter, false, false
	}
	rawAll := strings.TrimSpace(query.AllDates)
	allDates = rawAll == "1" || strings.EqualFold(rawAll, "true")
	if allDates || strings.TrimSpace(query.Preset) != "" {
		return filter, false, allDates
	}
	filter.From, filter.To = DefaultOrderListDateRange(now)
	return filter, true, false
}

// HasOrderFilter 只统计会改变订单范围的条件，忽略工程及分页。
func HasOrderFilter(f orderdto.OrderPageFilter) bool {
	return f != (orderdto.OrderPageFilter{})
}

// HasUserOrderFilter 判定用户是否启用了显式筛选（默认近 30 天窗口本身不计为额外筛选，显式查看全部历史计为已改变默认范围）。
func HasUserOrderFilter(f orderdto.OrderPageFilter, defaultWindow, allDates bool) bool {
	if allDates {
		return true
	}
	if defaultWindow {
		f.From = ""
		f.To = ""
	}
	return HasOrderFilter(f)
}
