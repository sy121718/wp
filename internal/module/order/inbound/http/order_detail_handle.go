package orderhttp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// OrderDetailPageTemplate 是订单详情页模板：只读事实与状态，写动作走抽屉。
const OrderDetailPageTemplate = "admin/order/order_detail.html"

// OrderDetailPage 渲染订单详情页。
func (h *Handle) OrderDetailPage(c *web.Ctx) {
	query, err := binding.ParseQuery[orderdto.OrderDetailPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.orderDetailData(c, query)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.RenderPage(c, OrderDetailPageTemplate, data)
}

func (h *Handle) orderDetailData(c *web.Ctx, query *orderdto.OrderDetailPageQuery) (*orderdto.OrderDetailPageResp, error) {
	projectID := strings.TrimSpace(query.Project)
	orderID := orderQueryID(query.OrderID)
	if projectID == "" || orderID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	filter := orderDetailFilterOf(query)
	view := h.newDetailPageResp(c, projectID, filter)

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
	view.CorrectionAllowed = profitAllowed && routeAllowed(c, "/admin/corrections/apply", http.MethodPost)
	view.Origin = query.Origin
	return view, nil
}

// orderFilterQuery 把列表筛选编成查询串：详情、动作与列表返回共用同一组键。
func orderFilterQuery(projectID string, filter orderdto.OrderPageFilter) string {
	q := url.Values{}
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			q.Set(key, value)
		}
	}
	set("project", projectID)
	set("keyword", filter.Keyword)
	set("paymentMethod", filter.PaymentMethod)
	set("createdVia", filter.CreatedVia)
	set("status", filter.Status)
	set("productId", filter.ProductID)
	set("from", filter.From)
	set("to", filter.To)
	return q.Encode()
}

func orderListHref(listQuery string) string {
	if listQuery == "" {
		return "/admin/orders"
	}
	return "/admin/orders?" + listQuery
}

func orderDetailHref(projectID string, filter orderdto.OrderPageFilter, orderID uint64) string {
	href := "/admin/orders/detail?" + orderFilterQuery(projectID, filter)
	return href + "&orderId=" + strconv.FormatUint(orderID, 10)
}

// orderDetailFilterOf 把详情查询还原成列表筛选（返回列表时回到同一批行）。
func orderDetailFilterOf(q *orderdto.OrderDetailPageQuery) orderdto.OrderPageFilter {
	return orderdto.OrderPageFilter{
		Status: strings.TrimSpace(q.Status), Keyword: strings.TrimSpace(q.Keyword),
		PaymentMethod: strings.TrimSpace(q.PaymentMethod), CreatedVia: strings.TrimSpace(q.CreatedVia),
		ProductID: strings.TrimSpace(q.ProductID),
		From: strings.TrimSpace(q.From), To: strings.TrimSpace(q.To),
	}
}

// newDetailPageResp 装配详情页的固定事实（取词函数 / 返回列表链接）。
func (h *Handle) newDetailPageResp(c *web.Ctx, projectID string,
	filter orderdto.OrderPageFilter) *orderdto.OrderDetailPageResp {
	listQuery := orderFilterQuery(projectID, filter)
	return &orderdto.OrderDetailPageResp{
		Title: orderenums.OrdersHeading, SelectedProject: projectID,
		OrderStatusLabel: orderStatusLabelFunc(c),
		CreatedViaFacts:  statusLabelFacts(createdViaValues, orderenums.CreatedViaLabel),
		CountryLabel:     countryLabelFunc(c, h.dict),
		ListQuery:        listQuery, ListHref: orderListHref(listQuery),
	}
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
	mw.PageAuthz("/admin/orders")(c)
}

// OrderProfitFragment 返回受独立路径权限保护的订单利润片段。
func (h *Handle) OrderProfitFragment(c *web.Ctx) {
	q, err := binding.ParseQuery[orderdto.OrderDetailPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	data, err := h.orderDetailData(c, q)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	if data.Blocks == nil {
		pageview.FailScene(c, orderErrScene, orderenums.Err(orderenums.ErrOrderNotFound))
		return
	}
	pageview.RenderFragment(c, "admin/order/components/order_profit.html", &orderdto.OrderProfitFragmentView{Profit: data.Blocks.Profit, Currency: data.Blocks.Amount.FXBaseCode})
}
