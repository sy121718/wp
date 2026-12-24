package orderhttp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// ReturnDetailPageTemplate 是退货详情页模板：只读事实与状态，动作走独立动作页。
const ReturnDetailPageTemplate = "admin/order/return_detail.html"

// ReturnActionPageTemplate 是退货动作页模板（审核 / 拒绝 / 收货 / 补退款各一个表单）。
const ReturnActionPageTemplate = "admin/order/return_action.html"

var returnActionTitles = map[string]string{
	"approve":      orderenums.ReturnActionApproveTitle,
	"reject":       orderenums.ReturnActionRejectTitle,
	"receive":      orderenums.ReturnActionReceiveTitle,
	"retry-refund": orderenums.ReturnActionRetryRefundTitle,
}

// ReturnDetailPage 渲染退货详情页。
func (h *Handle) ReturnDetailPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[orderdto.ReturnDetailPageQuery](c)
	if err != nil {
		return nil, err
	}
	view, err := h.returnDetailData(c, query)
	if err != nil {
		return nil, err
	}
	return c.View(ReturnDetailPageTemplate, view), nil
}

func (h *Handle) returnDetailData(c *web.Ctx, query *orderdto.ReturnDetailPageQuery) (*orderdto.ReturnDetailPageResp, error) {
	projectID := strings.TrimSpace(query.Project)
	returnID := orderQueryID(query.ReturnID)
	if projectID == "" || returnID == 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}

	filter := orderdto.ReturnPageFilter{
		Status:    strings.TrimSpace(query.Status),
		Keyword:   strings.TrimSpace(query.Keyword),
		OrderID:   orderQueryID(query.OrderID),
		ProductID: strings.TrimSpace(query.ProductID),
	}
	listQuery := returnFilterQuery(projectID, filter)

	det, loadErr := h.svc.GetReturn(c.Request().Context(), returnID)
	if loadErr == nil && det != nil && det.Return != nil && det.Return.ProjectID != projectID {
		return nil, orderenums.Err(orderenums.ErrReturnNotFound)
	}

	view := &orderdto.ReturnDetailPageResp{
		Title:              orderenums.ReturnsHeading,
		SelectedProject:    projectID,
		Detail:             det,
		ReturnStatusLabels: returnStatusPageFacts(returnStatusValues, filter.Status, nil, det),
		OrderStatusLabels:  orderStatusPageFacts(orderStatusValues, det),
		CountryLabel:       countryLabelFunc(c, h.dict),
		ListQuery:          listQuery,
		ListHref:           returnListHref(listQuery),
	}
	if loadErr != nil {
		view.LoadErr = returnFacingError(c, loadErr)
		return view, nil
	}
	if det == nil || det.Return == nil {
		return view, nil
	}
	if det.Return.Unified {
		view.CanRefund = det.Return.CanRefund && routeAllowed(c, "/admin/returns/refund", http.MethodPost)
		view.CanCancel = det.Return.CanCancel && routeAllowed(c, "/admin/returns/cancel", http.MethodPost)
		return view, nil
	}
	status := det.Return.Status
	view.CanApprove = status == "requested"
	view.CanReject = status == "requested"
	view.CanReceive = status == "approved"
	view.CanRetryRefund = status == "received"
	view.ApproveURL = returnActionHref("approve", projectID, filter, returnID)
	view.RejectURL = returnActionHref("reject", projectID, filter, returnID)
	view.ReceiveURL = returnActionHref("receive", projectID, filter, returnID)
	view.RetryRefundURL = returnActionHref("retry-refund", projectID, filter, returnID)
	return view, nil
}

// ReturnActionPage 渲染退货动作表单页：一个页面只承载一个处置动作。
func (h *Handle) ReturnActionPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[orderdto.ReturnActionPageQuery](c)
	if err != nil {
		return nil, err
	}
	view, err := h.returnActionData(c, query)
	if err != nil {
		return nil, err
	}
	return c.View(ReturnActionPageTemplate, view), nil
}

func (h *Handle) returnActionData(c *web.Ctx, query *orderdto.ReturnActionPageQuery) (*orderdto.ReturnActionPageResp, error) {
	action := strings.TrimSpace(query.Action)
	titleKey, ok := returnActionTitles[action]
	if !ok {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	projectID := strings.TrimSpace(query.Project)
	returnID := orderQueryID(query.ReturnID)
	if projectID == "" || returnID == 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}

	filter := orderdto.ReturnPageFilter{
		Status:    strings.TrimSpace(query.Status),
		Keyword:   strings.TrimSpace(query.Keyword),
		OrderID:   orderQueryID(query.OrderID),
		ProductID: strings.TrimSpace(query.ProductID),
	}

	det, loadErr := h.svc.GetReturn(c.Request().Context(), returnID)
	if loadErr == nil && det != nil && det.Return != nil && det.Return.ProjectID != projectID {
		return nil, orderenums.Err(orderenums.ErrReturnNotFound)
	}

	if det != nil && det.Return != nil && det.Return.Unified {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}

	view := &orderdto.ReturnActionPageResp{
		Title:              titleKey,
		Action:             action,
		SelectedProject:    projectID,
		Detail:             det,
		ReturnStatusLabels: returnStatusPageFacts(returnStatusValues, filter.Status, nil, det),
		Warehouses:         toReturnWarehouses(h.enabledWarehouses(c.Request().Context(), projectID)),
		ListHref:           returnDetailHref(projectID, filter, returnID),
	}
	if loadErr != nil {
		view.LoadErr = returnFacingError(c, loadErr)
	}

	return view, nil
}

// returnFilterQuery 把退货列表筛选编成查询串：详情、动作与列表返回共用同一组键。
func returnFilterQuery(projectID string, filter orderdto.ReturnPageFilter) string {
	q := url.Values{}
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			q.Set(key, value)
		}
	}
	set("project", projectID)
	set("status", filter.Status)
	set("keyword", filter.Keyword)
	if filter.OrderID > 0 {
		set("orderId", strconv.FormatUint(filter.OrderID, 10))
	}
	set("productId", filter.ProductID)
	return q.Encode()
}

func returnListHref(listQuery string) string {
	if listQuery == "" {
		return "/admin/returns"
	}
	return "/admin/returns?" + listQuery
}

func returnDetailHref(projectID string, filter orderdto.ReturnPageFilter, returnID uint64) string {
	href := "/admin/returns/detail?" + returnFilterQuery(projectID, filter)
	return href + "&returnId=" + strconv.FormatUint(returnID, 10)
}

func returnActionHref(action, projectID string, filter orderdto.ReturnPageFilter, returnID uint64) string {
	href := "/admin/returns/action?action=" + url.QueryEscape(action) + "&" + returnFilterQuery(projectID, filter)
	return href + "&returnId=" + strconv.FormatUint(returnID, 10)
}
