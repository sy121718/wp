package orderservice

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// 已验货待退款的售后仍阻止原单完结。
var activeReturnStatuses = []string{ordermodel.ReturnStatusRequested, ordermodel.ReturnStatusApproved, ordermodel.ReturnStatusReceived}

// 同一口径供待处理列表和快捷卡计数复用。
var shippingWorkbenchStatuses = []string{ordermodel.OrderStatusReadyToShip, ordermodel.OrderStatusPartialShipped, ordermodel.OrderStatusReshipping}
var pendingWorkbenchStatuses = append([]string{ordermodel.OrderStatusPending, ordermodel.OrderStatusPaid, ordermodel.OrderStatusShipped}, shippingWorkbenchStatuses...)

func pendingWorkbenchStatusFilter(filter string) []string {
	switch filter {
	case ordermodel.OrderStatusPending, ordermodel.OrderStatusPaid, ordermodel.OrderStatusShipped:
		return []string{filter}
	case "shipping":
		return shippingWorkbenchStatuses
	default:
		return pendingWorkbenchStatuses
	}
}

// LookupWorkbenchOrders 按工程查询客服可见的订单摘要及商品行。
func (s *Service) LookupWorkbenchOrders(ctx context.Context, projectID, keyword string) ([]orderdto.WorkbenchOrder, error) {
	const lookupLimit = 15
	keyword = strings.TrimSpace(keyword)
	if utf8.RuneCountInString(keyword) < 2 {
		return []orderdto.WorkbenchOrder{}, nil
	}
	rows, err := s.orders.LookupWorkbenchOrders(ctx, projectID, keyword, lookupLimit)
	if err != nil {
		return nil, err
	}
	return s.workbenchOrderData(ctx, projectID, rows)
}

// pendingWorkbenchOrders 返回未冻结订单分页和脱敏商品摘要。
func (s *Service) pendingWorkbenchOrders(ctx context.Context, projectID, filter string, resolve pagination.Range) ([]orderdto.WorkbenchOrder, int64, error) {
	rows, total, err := s.orders.PendingWorkbenchOrders(ctx, projectID, pendingWorkbenchStatusFilter(filter), activeReturnStatuses, resolve)
	if err != nil {
		return nil, 0, err
	}
	orders, err := s.workbenchOrderData(ctx, projectID, rows)
	return orders, total, err
}

func (s *Service) workbenchOrderData(ctx context.Context, projectID string, rows []ordermodel.WorkbenchOrderRow) ([]orderdto.WorkbenchOrder, error) {
	ids := make([]uint64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	items, err := s.items.WorkbenchItems(ctx, projectID, ids)
	if err != nil {
		return nil, err
	}
	byOrder := make(map[uint64][]orderdto.WorkbenchItem, len(rows))
	for _, item := range items {
		byOrder[item.OrderID] = append(byOrder[item.OrderID], orderdto.WorkbenchItem{
			ID: item.ID, ProductName: item.ProductName, SKUCode: item.SKU, Quantity: item.Quantity,
		})
	}
	out := make([]orderdto.WorkbenchOrder, 0, len(rows))
	for _, row := range rows {
		lines := byOrder[row.ID]
		if lines == nil {
			lines = []orderdto.WorkbenchItem{}
		}
		key, fallback := orderenums.OrderStatusLabel(row.Status)
		out = append(out, orderdto.WorkbenchOrder{
			StatusFact: orderdto.StatusLabelFact{Key: key, Fallback: fallback},
			ID:         row.ID, OrderNo: row.OrderNo, Status: row.Status, Frozen: row.Frozen,
			CustomerName: row.CustomerName, ReceiverName: row.ReceiverName, Total: row.Total, Currency: row.Currency,
			CreateTime: utils.NewJSONTime(row.CreateTime), ShippedAt: utils.NewJSONTimePtr(row.ShippedAt),
			Actions:         orderActions(row.Status, row.Frozen, row.AftersaleActive),
			AftersaleActive: row.AftersaleActive, Items: lines,
		})
	}
	return out, nil
}

// orderActions 供详情和待处理工作台共用。完结后仅冻结订单支持更正。
func orderActions(status string, frozen, activeReturn bool) orderdto.OrderActions {
	if frozen {
		return orderdto.OrderActions{CanAdjustCompleted: status == ordermodel.OrderStatusCompleted}
	}
	pending, paid := status == ordermodel.OrderStatusPending, status == ordermodel.OrderStatusPaid
	shipped := status == ordermodel.OrderStatusShipped
	shipping := slices.Contains(shippingWorkbenchStatuses, status)
	return orderdto.OrderActions{
		CanPay: pending, CanCancel: pending || paid,
		CanAdjustItems: isAdjustItemsAllowedStatus(status),
		CanDispatch:    paid, CanChangeAddress: paid, CanReplace: paid,
		CanFinish:         shipped && !activeReturn,
		CanStartAftersale: paid || shipping || shipped,
		CanNote:           pending || shipping || shipped,
	}
}

// QuickOrderAction 复用工作台状态规则。备注抽屉仍允许所有未冻结订单，详情入口仅在常用阶段展示。
func QuickOrderAction(head *orderdto.OrderResp, action string) (*orderdto.OrderQuickActionView, error) {
	if head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	actions := orderActions(head.Status, head.FrozenAt != nil, false)
	allowed := false
	switch action {
	case "pay":
		allowed = actions.CanPay
	case "cancel":
		allowed = actions.CanCancel
	case "address":
		allowed = actions.CanChangeAddress
	case "note":
		allowed = head.FrozenAt == nil
	}
	if !allowed {
		return nil, orderenums.Err(orderenums.ErrStatusTransition)
	}
	return &orderdto.OrderQuickActionView{
		Action: action, OrderID: head.ID, OrderNo: head.OrderNo, AdminNote: head.AdminNote, ProjectID: head.ProjectID,
		Shipping: orderdto.OrderAddress{Name: head.ShipName, Phone: head.ShipPhone, Country: head.ShipCountry, Province: head.ShipProvince,
			City: head.ShipCity, District: head.ShipDistrict, Address: head.ShipAddress, Zip: head.ShipZip},
	}, nil
}

// PendingWorkbench 加载待处理分页、超期状态和商品摘要。
func (s *Service) PendingWorkbench(ctx context.Context, projectID, filter string, page int) (*orderdto.PendingWorkbenchView, error) {
	const limit = 20
	page = max(page, 1)
	if projectID == "" {
		return &orderdto.PendingWorkbenchView{Pagination: pagination.NewPage(0, 1, limit), Status: filter, Page: 1, Limit: limit}, nil
	}
	rows, total, err := s.pendingWorkbenchOrders(ctx, projectID, filter, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, limit, total)
	settings, err := s.GetOrderSettings(ctx, projectID)
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -settings.PendingRemindDays)
	for i := range rows {
		r := &rows[i]
		if r.Status != ordermodel.OrderStatusPending {
			if err := s.fillPackageProgress(ctx, projectID, r); err != nil {
				return nil, err
			}
		}
		r.Overdue = r.Status == ordermodel.OrderStatusShipped && r.ShippedAt != nil && !r.ShippedAt.Time().After(cutoff)
	}
	return &orderdto.PendingWorkbenchView{Pagination: pagination.NewPage(total, page, limit), SelectedProject: projectID, Orders: rows, Status: filter, Total: total, Page: page, Limit: limit}, nil
}

// WorkbenchCards 仅计算账号有权查看的工作台数据。
func (s *Service) WorkbenchCards(ctx context.Context, projectID string, cards orderdto.OrderWorkbenchCards) (*orderdto.OrderWorkbenchCards, error) {
	if cards.Pending {
		counts, err := s.orders.CountWorkbenchOrdersByStatus(ctx, projectID, pendingWorkbenchStatuses)
		if err != nil {
			return nil, err
		}
		for _, n := range counts {
			cards.PendingCount += n
		}
		cards.UnshippedCount, cards.AwaitingFinishCount = counts[ordermodel.OrderStatusPaid], counts[ordermodel.OrderStatusShipped]
	}
	if cards.Aftersale {
		counts, err := s.returns.CountByStatus(ctx, projectID)
		if err != nil {
			return nil, err
		}
		for _, status := range activeReturnStatuses {
			cards.AftersaleCount += counts[status]
		}
		cards.AwaitingWarehouseCount, cards.AwaitingRefundCount = counts[ordermodel.ReturnStatusApproved], counts[ordermodel.ReturnStatusReceived]
	}
	if cards.Completed {
		summary, err := s.SettlementSummary(ctx, projectID, "", "", "month")
		if err != nil {
			return nil, err
		}
		cards.CompletedCount, cards.CompletedRevenue, cards.Currency = summary.Total.Orders, summary.Total.Revenue, summary.Currency
	}
	return &cards, nil
}

// BulkFinishOrders 逐笔执行完结，失败项不影响其他订单入账。
func (s *Service) BulkFinishOrders(ctx context.Context, req *orderdto.BulkFinishForm) (*orderdto.BulkFinishResult, error) {
	if req == nil || req.ProjectID == "" || len(req.IDs) == 0 || len(req.IDs) > 100 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	out := &orderdto.BulkFinishResult{ProjectID: req.ProjectID}
	seen := make(map[uint64]struct{}, len(req.IDs))
	for _, id := range req.IDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		err := s.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: req.ProjectID, OrderID: id, OperatorID: req.OperatorID, OperatorName: req.OperatorName})
		if err == nil {
			out.Succeeded++
			continue
		}
		fact, ok := facing.FactOf(err)
		if !ok {
			fact, _ = facing.FactOf(orderenums.Err(orderenums.ErrInvalidParam))
		}
		out.Failed = append(out.Failed, orderdto.BulkFinishFailure{OrderID: id, Reason: fact})
	}
	return out, nil
}

// AftersaleDrawerData 搜索订单或加载客服选中的订单摘要。
func (s *Service) AftersaleDrawerData(ctx context.Context, q *orderdto.AftersaleDrawerQuery) (*orderdto.AftersaleDrawerView, error) {
	out := &orderdto.AftersaleDrawerView{Project: q.Project, Keyword: q.Keyword}
	if q.OrderID == 0 {
		var err error
		out.Matches, err = s.LookupWorkbenchOrders(ctx, q.Project, q.Keyword)
		return out, err
	}
	rows, err := s.orders.FindWorkbenchOrder(ctx, q.Project, q.OrderID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	orders, err := s.workbenchOrderData(ctx, q.Project, rows)
	if err != nil {
		return nil, err
	}
	out.Order = &orders[0]
	return out, nil
}

// AftersaleWorkbench 返回客服可见的售后事实和状态计数。
func (s *Service) AftersaleWorkbench(ctx context.Context, projectID string, query *orderdto.AftersaleWorkbenchQuery) (*orderdto.AftersaleWorkbenchView, error) {
	const limit = 20
	page := max(query.Page, 1)
	serviceTypes := utils.MergeTrimmed(query.ServiceType, query.ServiceTypes)
	var singleType string
	if len(serviceTypes) == 1 {
		singleType = serviceTypes[0]
	}
	qCopy := *query
	qCopy.ServiceType = singleType
	qCopy.ServiceTypes = serviceTypes
	qCopy.Keyword = strings.TrimSpace(qCopy.Keyword)
	qCopy.ProductID = strings.TrimSpace(qCopy.ProductID)
	qCopy.Status = strings.TrimSpace(qCopy.Status)
	qCopy.Stage = strings.TrimSpace(qCopy.Stage)
	hasFilter := qCopy.Status != "" || len(serviceTypes) > 0 || qCopy.Stage != "" || qCopy.Keyword != "" || qCopy.OrderID > 0 || qCopy.ProductID != ""
	if projectID == "" {
		qCopy.Page = 1
		return &orderdto.AftersaleWorkbenchView{HasFilter: hasFilter, Query: qCopy, Page: pagination.NewPage(0, 1, limit), Counts: map[string]int64{
			ordermodel.ReturnStatusRequested: 0, ordermodel.ReturnStatusApproved: 0, ordermodel.ReturnStatusReceived: 0,
		}}, nil
	}
	filter := ordermodel.ReturnFilter{ProjectID: projectID, Status: qCopy.Status, ServiceType: singleType, ServiceTypes: serviceTypes, OrderStage: qCopy.Stage, Keyword: qCopy.Keyword, OrderID: qCopy.OrderID, ProductID: qCopy.ProductID}
	rows, total, err := s.returns.List(ctx, filter, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, page, limit)
	qCopy.Page = pg.Page
	counts, err := s.returns.CountByStatus(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, status := range []string{ordermodel.ReturnStatusRequested, ordermodel.ReturnStatusApproved, ordermodel.ReturnStatusReceived, ordermodel.ReturnStatusCompleted, ordermodel.ReturnStatusCancelled} {
		counts[status] += 0
	}
	out := &orderdto.AftersaleWorkbenchView{HasFilter: hasFilter, SelectedProject: projectID, Query: qCopy, Counts: counts}
	out.Page = pg
	for _, r := range rows {
		canCancel, canRefund, err := s.aftersaleActions(ctx, r)
		if err != nil {
			return nil, err
		}
		out.Rows = append(out.Rows, orderdto.AftersaleRow{
			ID: r.ID, OrderID: r.OrderID, ReturnNo: r.ReturnNo, OrderNo: r.OrderNo, CustomerName: r.CustomerName,
			Status: r.Status, ServiceType: r.ServiceType, Stage: r.OrderStage, RefundAmount: r.RefundAmount,
			CanCancel: canCancel, CanRefund: canRefund,
		})
	}
	return out, nil
}

// SaveShippingAddress 在订单锁内改收货地址并记录操作人。
func (s *Service) SaveShippingAddress(ctx context.Context, req *orderdto.OrderShippingAddressForm) error {
	country := orderdto.NormalizeCountryCode(req.Country)
	if country == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Phone) == "" || strings.TrimSpace(req.Address) == "" {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		row, err := s.orders.LockByIDTx(ctx, tx, req.ProjectID, req.OrderID)
		if err != nil {
			return err
		}
		if row == nil {
			return orderenums.Err(orderenums.ErrOrderNotFound)
		}
		if !orderActions(row.Status, row.FrozenAt != nil, false).CanChangeAddress {
			return orderenums.Err(orderenums.ErrStatusTransition)
		}
		now := time.Now().UTC()
		if err := s.orders.PatchTx(ctx, tx, req.ProjectID, req.OrderID, map[string]any{
			"ship_name": strings.TrimSpace(req.Name), "ship_phone": strings.TrimSpace(req.Phone), "ship_country": country,
			"ship_province": strings.TrimSpace(req.Province), "ship_city": strings.TrimSpace(req.City),
			"ship_district": strings.TrimSpace(req.District), "ship_address": strings.TrimSpace(req.Address), "ship_zip": strings.TrimSpace(req.Zip), "update_time": now,
		}); err != nil {
			return err
		}
		return s.logs.CreateTx(ctx, tx, &ordermodel.OrderStatusLogEntity{OrderID: row.ID, FromStatus: row.Status, ToStatus: row.Status,
			OperatorType: ordermodel.OperatorTypeAdmin, OperatorID: req.OperatorID, OperatorName: req.OperatorName, Remark: "修改收货地址", CreateTime: now})
	})
}

func (s *Service) fillPackageProgress(ctx context.Context, projectID string, row *orderdto.WorkbenchOrder) error {
	return s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		plans, err := s.orders.ListPackagePlansTx(ctx, tx, projectID, row.ID)
		if err != nil {
			return err
		}
		for _, plan := range plans {
			if plan.Status == "cancelled" {
				continue
			}
			row.Packages++
			if plan.Status == "packed" {
				row.ShippedPackages++
			}
		}
		if !row.Frozen && slices.Contains(shippingWorkbenchStatuses, row.Status) {
			allocated, err := s.allItemsAllocatedTx(ctx, tx, &ordermodel.OrderEntity{ID: row.ID, ProjectID: projectID})
			if err != nil {
				return err
			}
			row.CanContinue = !allocated
		}
		return nil
	})
}

// DispatchItems 交出尚未分配到包裹的订单行及剩余件数。
func (s *Service) DispatchItems(ctx context.Context, projectID string, orderID uint64) (out []orderdto.WorkbenchItem, err error) {
	items, err := s.items.WorkbenchItems(ctx, projectID, []uint64{orderID})
	if err != nil {
		return nil, err
	}
	rows, err := s.shipments.Progress(ctx, projectID, []uint64{orderID})
	if err != nil {
		return nil, err
	}
	progress := shipmentProgressOf(rows)
	for _, item := range items {
		if left := item.Quantity - progress.allocated[item.ID]; left > 0 && item.ParentItemID == nil {
			out = append(out, orderdto.WorkbenchItem{ID: item.ID, ProductName: item.ProductName, Quantity: left, SKUCode: item.SKU})
		}
	}
	return out, nil
}
