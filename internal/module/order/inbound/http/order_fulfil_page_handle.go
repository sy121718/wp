package orderhttp

import (
	"net/http"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// 阶段 E：履约/售后/完结三个宽抽屉片段。

// OrderDispatchForm 分包推单抽屉：列出订单行与已分包裹。
func (h *Handle) OrderDispatchForm(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[orderdto.OrderActionPageQuery](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(q.OrderID) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	data, err := h.fulfilDrawerData(c, q)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.DispatchItems(c.Request().Context(), data.SelectedProject, data.Order.Head.ID)
	if err != nil {
		return nil, err
	}
	data.DispatchItems = items
	return c.Fragment(orderDispatchFormTemplate, data), nil
}

// OrderFinishForm 人工完结抽屉（展示利润预估、前置校验）。
func (h *Handle) OrderFinishForm(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[orderdto.OrderActionPageQuery](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(q.OrderID) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	data, err := h.fulfilDrawerData(c, q)
	if err != nil {
		return nil, err
	}
	return c.Fragment(orderFinishFormTemplate, data), nil
}

// OrderPostAdjustmentForm 完结后调整单抽屉（晚到退款 / 费用）。
func (h *Handle) OrderPostAdjustmentForm(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[orderdto.OrderActionPageQuery](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(q.OrderID) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	data, err := h.fulfilDrawerData(c, q)
	if err != nil {
		return nil, err
	}
	return c.Fragment(orderPostAdjustmentFormTemplate, data), nil
}

// OrderReplaceItemForm 凭证换品抽屉：列出订单行供选择、填写新 SKU / 数量 / 凭证。
func (h *Handle) OrderReplaceItemForm(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[orderdto.OrderActionPageQuery](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(q.OrderID) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	data, err := h.fulfilDrawerData(c, q)
	if err != nil {
		return nil, err
	}
	return c.Fragment(orderReplaceItemFormTemplate, data), nil
}

// 抽屉模板常量。
const (
	orderDispatchFormTemplate       = "admin/order/drawers/order_dispatch_form.html"
	orderFinishFormTemplate         = "admin/order/drawers/order_finish_form.html"
	orderPostAdjustmentFormTemplate = "admin/order/drawers/order_adjust_form.html"
	orderReplaceItemFormTemplate    = "admin/order/drawers/order_replace_form.html"
)

// fulfilDrawerData 取订单详情作为抽屉数据（含预估利润）。
func (h *Handle) fulfilDrawerData(c *web.Ctx, q *orderdto.OrderActionPageQuery) (*orderdto.OrderFulfilDrawerResp, error) {
	projectID := strings.TrimSpace(q.Project)
	if projectID == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	orderID := orderQueryID(q.OrderID)
	detail, err := h.svc.GetOrder(c.Request().Context(), &orderdto.GetOrderReq{ProjectID: projectID, OrderID: orderID})
	if err != nil {
		return nil, err
	}
	estimateText := ""
	if routeAllowed(c, "/admin/orders/profit", "GET") {
		estimate, _ := h.svc.EstimateProfit(c.Request().Context(), projectID, orderID)
		estimateText = formatCents(estimate)
	} else {
		clearDetailFinance(detail)
	}
	return &orderdto.OrderFulfilDrawerResp{
		SelectedProject: projectID, Order: detail, EstimateProfitText: estimateText,
		OrderStatusLabels: orderAllStatusLabelFacts(nil),
	}, nil
}

// formatCents 分转元两位文本（模板展示）。
func formatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return sign + itoa(cents/100) + "." + twoDigits(cents%100)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	buf := make([]byte, 0, 20)
	for v > 0 {
		buf = append([]byte{byte('0' + v%10)}, buf...)
		v /= 10
	}
	return string(buf)
}

func twoDigits(v int64) string {
	if v < 10 {
		return "0" + itoa(v)
	}
	return itoa(v)
}
