package orderhttp

import (
	"net/http"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

// OrderDetailPage 渲染订单详情页。
func (h *Handle) OrderDetailPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.OrderDetailPageQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.orderDetailData(c, query)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (h *Handle) orderDetailData(c *web.Ctx, query *orderdto.OrderDetailPageQuery) (*orderdto.OrderDetailPageResp, error) {
	projectID := strings.TrimSpace(query.Project)
	orderID := orderQueryID(query.OrderID)
	if projectID == "" || orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	view := &orderdto.OrderDetailPageResp{
		Title: orderenums.OrdersHeading, SelectedProject: projectID, Origin: query.Origin, DateFrom: query.DateFrom,
		OrderStatusLabels: orderAllStatusLabelFacts(nil),
		CreatedViaFacts:   statusLabelFacts(createdViaValues, orderenums.CreatedViaLabel),
		CountryLabel:      countryLabelFunc(c, h.dict),
		ListQuery:         binding.ListQuery(c, "project", "keyword", "paymentMethod", "createdVia", "sourceSiteId", "status", "productId", "to", "page", "limit"),
	}

	det, loadErr := h.svc.GetOrder(c.Request().Context(), &orderdto.GetOrderReq{
		ProjectID: projectID,
		OrderID:   orderID,
	})
	if loadErr != nil {
		if fact, ok := facing.FactOf(loadErr); ok && fact.Key == orderenums.ErrOrderNotFound && routeAllowed(c, "/admin/orders", http.MethodGet) {
			view.LoadErr = orderFacingError(c, loadErr)
			return view, nil
		}
		return nil, loadErr
	}
	if !orderDetailAllowed(c, det.Head) {
		return nil, facing.WithStatus(facing.New("owActionDenied"), http.StatusForbidden)
	}
	view.Order = det
	if hist, herr := h.svc.CustomerOrderHistory(c.Request().Context(), projectID, det.Head); herr == nil {
		view.CustomerHistory = hist
	}
	profitAllowed := routeAllowed(c, "/admin/orders/profit", http.MethodGet)
	if !profitAllowed {
		clearDetailFinance(det)
	}
	if dd, derr := h.svc.OrderDiscountDetails(c.Request().Context(), projectID, orderID); derr == nil {
		view.DiscountDetails = dd
	}
	view.Blocks, loadErr = h.svc.OrderDetailBlocks(c.Request().Context(), projectID, orderID, profitAllowed)
	if loadErr != nil {
		return nil, loadErr
	}
	view.AddressAllowed = routeAllowed(c, "/admin/orders/shipping-address", http.MethodPost)
	view.AftersaleAllowed = routeAllowed(c, "/admin/returns/new", http.MethodGet) && routeAllowed(c, "/admin/returns/create", http.MethodPost)
	view.CorrectionAllowed = profitAllowed && routeAllowed(c, "/api/order/update", http.MethodPost) && routeAllowed(c, "/admin/corrections/apply", http.MethodPost)
	return view, nil
}

func orderDetailAllowed(c *web.Ctx, head *orderdto.OrderResp) bool {
	if routeAllowed(c, "/admin/orders", http.MethodGet) {
		return true
	}
	if head.FrozenAt != nil {
		return head.Status == "completed" && routeAllowed(c, "/admin/orders/completed", http.MethodGet)
	}
	switch head.Status {
	case "pending", "paid", "ready_to_ship", "partial_shipped", "shipped", "reshipping":
		return routeAllowed(c, "/admin/orders/pending", http.MethodGet)
	default:
		return false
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
	if routeAllowed(c, "/admin/orders", http.MethodGet) || routeAllowed(c, "/admin/orders/pending", http.MethodGet) || routeAllowed(c, "/admin/orders/completed", http.MethodGet) {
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
	view, head, err := h.svc.OrderProfitView(c.Request().Context(), projectID, orderID)
	if err != nil {
		return nil, err
	}
	if !orderDetailAllowed(c, head) {
		return nil, facing.WithStatus(facing.New("owActionDenied"), http.StatusForbidden)
	}
	return view, nil
}
