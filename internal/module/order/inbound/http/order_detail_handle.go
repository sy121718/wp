package orderhttp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// OrderDetailPageTemplate 是订单详情页模板：只读事实与状态，写动作走独立动作页。
const OrderDetailPageTemplate = "admin/order/order_detail.html"

// OrderActionPageTemplate 是订单动作表单页模板（流转 / 取消 / 退款 / 备注各一个表单）。
const OrderActionPageTemplate = "admin/order/order_action.html"

// orderActionTitles 是动作页标题的取词 key：页面 <title> 与页头共用。
var orderActionTitles = map[string]string{
	"status": orderenums.OrderActionTransitionTitle,
	"cancel": orderenums.OrderActionCancelTitle,
	"refund": orderenums.OrderActionRefundTitle,
	"note":   orderenums.OrderActionNoteTitle,
}

// OrderDetailPage 渲染订单详情页。
func (h *orderPageHandle) OrderDetailPage(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.OrderDetailPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	projectID := strings.TrimSpace(query.Project)
	orderID := orderQueryID(query.OrderID)
	if projectID == "" || orderID == 0 {
		c.Redirect(http.StatusFound, "/admin/orders")
		return
	}

	filter := orderdto.OrderPageFilter{
		Status:        strings.TrimSpace(query.Status),
		Keyword:       strings.TrimSpace(query.Keyword),
		PaymentMethod: strings.TrimSpace(query.PaymentMethod),
		CreatedVia:    strings.TrimSpace(query.CreatedVia),
		Fulfillment:   strings.TrimSpace(query.Fulfillment),
		From:          strings.TrimSpace(query.From),
		To:            strings.TrimSpace(query.To),
		Sales:         strings.TrimSpace(query.Sales) == "1",
	}
	listQuery := orderFilterQuery(projectID, filter)

	view := &orderdto.OrderDetailPageResp{
		Title:            orderenums.OrdersHeading,
		SelectedProject:  projectID,
		OrderStatusLabel: orderStatusLabelFunc(c),
		CreatedViaFacts:  statusLabelFacts(createdViaValues, orderenums.CreatedViaLabel),
		FulfillmentFacts: statusLabelFacts(orderenums.FulfillmentStatuses, orderenums.FulfillmentLabel),
		CountryLabel:     countryLabelFunc(c, h.dict),
		ListQuery:        listQuery,
		ListHref:         orderListHref(listQuery),
	}

	det, loadErr := h.orders.GetOrder(c.Request.Context(), &orderdto.GetOrderReq{
		ProjectID: projectID,
		OrderID:   orderID,
	})
	if loadErr != nil {
		view.LoadErr = orderFacingError(c, loadErr)
		pageview.RenderPage(c, OrderDetailPageTemplate, view)
		return
	}
	view.Order = det

	if det != nil && det.Head != nil {
		status := det.Head.Status
		view.CanTransition = status == "pending" || status == "paid" || status == "shipped"
		view.CanCancel = status == "pending" || status == "paid"
		view.CanRefund = status == "paid" || status == "shipped" || status == "completed"
		view.TransitionURL = orderActionHref("status", projectID, filter, orderID)
		view.CancelURL = orderActionHref("cancel", projectID, filter, orderID)
		view.RefundURL = orderActionHref("refund", projectID, filter, orderID)
		view.NoteURL = orderActionHref("note", projectID, filter, orderID)
	}

	pageview.RenderPage(c, OrderDetailPageTemplate, view)
}

// OrderActionPage 渲染订单动作表单页：一个页面只承载一个写动作。
func (h *orderPageHandle) OrderActionPage(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	action := strings.TrimSpace(query.Action)
	titleKey, ok := orderActionTitles[action]
	if !ok {
		pageview.FailParam(c, orderErrScene)
		return
	}
	projectID := strings.TrimSpace(query.Project)
	orderID := orderQueryID(query.OrderID)
	if projectID == "" || orderID == 0 {
		c.Redirect(http.StatusFound, "/admin/orders")
		return
	}

	filter := orderdto.OrderPageFilter{
		Status:        strings.TrimSpace(query.Status),
		Keyword:       strings.TrimSpace(query.Keyword),
		PaymentMethod: strings.TrimSpace(query.PaymentMethod),
		CreatedVia:    strings.TrimSpace(query.CreatedVia),
		Fulfillment:   strings.TrimSpace(query.Fulfillment),
		From:          strings.TrimSpace(query.From),
		To:            strings.TrimSpace(query.To),
		Sales:         strings.TrimSpace(query.Sales) == "1",
	}

	view := &orderdto.OrderActionPageResp{
		Title:            titleKey,
		Action:           action,
		SelectedProject:  projectID,
		OrderStatusLabel: orderStatusLabelFunc(c),
		ListHref:         orderDetailHref(projectID, filter, orderID),
	}

	det, loadErr := h.orders.GetOrder(c.Request.Context(), &orderdto.GetOrderReq{
		ProjectID: projectID,
		OrderID:   orderID,
	})
	if loadErr != nil {
		view.LoadErr = orderFacingError(c, loadErr)
	} else if det != nil {
		view.Order = det.Head
	}

	pageview.RenderPage(c, OrderActionPageTemplate, view)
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
	set("fulfillment", filter.Fulfillment)
	set("status", filter.Status)
	set("from", filter.From)
	set("to", filter.To)
	if filter.Sales {
		set("sales", "1")
	}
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

func orderActionHref(action, projectID string, filter orderdto.OrderPageFilter, orderID uint64) string {
	href := "/admin/orders/action?action=" + url.QueryEscape(action) + "&" + orderFilterQuery(projectID, filter)
	return href + "&orderId=" + strconv.FormatUint(orderID, 10)
}
