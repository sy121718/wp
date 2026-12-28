package orderhttp

import (
	"net/http"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

// OrderDetailPage 渲染订单详情页。
func (h *Handle) OrderDetailPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.OrderDetailPageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.orderDetailData(c, query)
}

func (h *Handle) orderDetailData(c *web.Ctx, query *orderdto.OrderDetailPageQuery) (*orderdto.OrderDetailPageResp, error) {
	projectID := strings.TrimSpace(query.Project)
	orderID := orderQueryID(query.OrderID)
	if projectID == "" || orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	view := &orderdto.OrderDetailPageResp{
		Title: orderenums.OrdersHeading, SelectedProject: projectID, Origin: query.Origin, DateFrom: query.DateFrom,
		OrderStatusLabels: orderservice.OrderStatusFacts(nil),
		CreatedViaFacts:   orderservice.CreatedViaFacts(),
		CountryLabel:      countryLabelFunc(c, h.dict),
		ListQuery:         query.ListQuery,
	}

	det, loadErr := h.svc.GetOrder(c.Context(), &orderdto.GetOrderReq{
		ProjectID: projectID,
		OrderID:   orderID,
	})
	if loadErr != nil {
		return nil, loadErr
	}
	if det == nil || det.Head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if !orderDetailAccess(c).Allows(det.Head) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	view.Order = det
	if hist, herr := h.svc.CustomerOrderHistory(c.Context(), projectID, det.Head); herr == nil {
		view.CustomerHistory = hist
	}
	profitAllowed := routeAllowed(c, "/admin/orders/profit", http.MethodGet)
	if !profitAllowed {
		clearDetailFinance(det)
	}
	if dd, derr := h.svc.OrderDiscountDetails(c.Context(), projectID, orderID); derr == nil {
		view.DiscountDetails = dd
	}
	view.Blocks, loadErr = h.svc.OrderDetailBlocks(c.Context(), projectID, orderID, profitAllowed)
	if loadErr != nil {
		return nil, loadErr
	}
	view.AddressAllowed = routeAllowed(c, "/admin/orders/shipping-address", http.MethodPost)
	view.AftersaleAllowed = routeAllowed(c, "/admin/returns/new", http.MethodGet) && routeAllowed(c, "/admin/returns/create", http.MethodPost)
	view.CorrectionAllowed = profitAllowed && routeAllowed(c, "/api/order/update", http.MethodPost) && routeAllowed(c, "/admin/corrections/apply", http.MethodPost)
	return view, nil
}

func orderDetailAccess(c *web.Ctx) orderservice.OrderDetailAccess {
	if routeAllowed(c, "/admin/orders", http.MethodGet) {
		return orderservice.OrderDetailAccess{All: true}
	}
	return orderservice.OrderDetailAccess{
		Pending:   routeAllowed(c, "/admin/orders/pending", http.MethodGet),
		Completed: routeAllowed(c, "/admin/orders/completed", http.MethodGet),
	}
}

func clearDetailFinance(data *orderdto.OrderDetailResp) {
	data.Head.CostTotal, data.Head.ShipCostTotal, data.Head.FeeTotal, data.Head.ProfitAmount = 0, 0, 0, 0
	data.Head.ProfitIsEstimated = false
	for _, item := range data.Items {
		item.CostPrice = nil
	}
}

func allowOrderDetailPage(c *web.Ctx) {
	access := orderDetailAccess(c)
	if access.All || access.Pending || access.Completed {
		c.Next()
		return
	}
	mw.PageAuthz("/admin/orders").Run(c)
}

// OrderProfitFragment 返回受独立路径权限保护的订单利润片段。
func (h *Handle) OrderProfitFragment(c *web.Ctx) (any, error) {
	q, err := binding.Query[orderdto.OrderDetailPageQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(q.Project)
	orderID := orderQueryID(q.OrderID)
	if projectID == "" || orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	view, head, err := h.svc.OrderProfitView(c.Context(), projectID, orderID)
	if err != nil {
		return nil, err
	}
	if !orderDetailAccess(c).Allows(head) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	return view, nil
}
