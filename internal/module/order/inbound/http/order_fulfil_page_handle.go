package orderhttp

import (
	"strings"

	"github.com/gin-gonic/gin"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// 阶段 E：履约/售后/完结三个宽抽屉片段。

// OrderDispatchForm 分包推单抽屉：列出订单行与已分包裹。
func (h *orderPageHandle) OrderDispatchForm(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil || strings.TrimSpace(q.OrderID) == "" {
		pageview.FailParam(c, orderErrScene)
		return
	}
	pageview.RenderFragment(c, orderDispatchFormTemplate, h.fulfilDrawerData(c, q))
}

// OrderRefundNoReturnForm 退款不退货抽屉。
func (h *orderPageHandle) OrderRefundNoReturnForm(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil || strings.TrimSpace(q.OrderID) == "" {
		pageview.FailParam(c, orderErrScene)
		return
	}
	pageview.RenderFragment(c, orderRefundNoReturnFormTemplate, h.fulfilDrawerData(c, q))
}

// OrderFinishForm 人工完结抽屉（展示利润预估、前置校验）。
func (h *orderPageHandle) OrderFinishForm(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil || strings.TrimSpace(q.OrderID) == "" {
		pageview.FailParam(c, orderErrScene)
		return
	}
	pageview.RenderFragment(c, orderFinishFormTemplate, h.fulfilDrawerData(c, q))
}

// OrderPostAdjustmentForm 完结后调整单抽屉（晚到退款 / 费用）。
func (h *orderPageHandle) OrderPostAdjustmentForm(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil || strings.TrimSpace(q.OrderID) == "" {
		pageview.FailParam(c, orderErrScene)
		return
	}
	pageview.RenderFragment(c, orderPostAdjustmentFormTemplate, h.fulfilDrawerData(c, q))
}

// OrderReplaceItemForm 凭证换品抽屉：列出订单行供选择、填写新 SKU / 数量 / 凭证。
func (h *orderPageHandle) OrderReplaceItemForm(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil || strings.TrimSpace(q.OrderID) == "" {
		pageview.FailParam(c, orderErrScene)
		return
	}
	pageview.RenderFragment(c, orderReplaceItemFormTemplate, h.fulfilDrawerData(c, q))
}

// OrderReshipForm 补发抽屉：列出订单行与本包件数。
func (h *orderPageHandle) OrderReshipForm(c *gin.Context) {
	q, err := binding.ParseQuery[orderdto.OrderActionPageQuery](c)
	if err != nil || strings.TrimSpace(q.OrderID) == "" {
		pageview.FailParam(c, orderErrScene)
		return
	}
	pageview.RenderFragment(c, orderReshipFormTemplate, h.fulfilDrawerData(c, q))
}

// 抽屉模板常量。
const (
	orderDispatchFormTemplate     = "admin/order/order_dispatch_form.html"
	orderRefundNoReturnFormTemplate = "admin/order/order_refund_form.html"
	orderFinishFormTemplate       = "admin/order/order_finish_form.html"
	orderPostAdjustmentFormTemplate = "admin/order/order_adjust_form.html"
	orderReplaceItemFormTemplate    = "admin/order/order_replace_form.html"
	orderReshipFormTemplate         = "admin/order/order_reship_form.html"
)

// fulfilDrawerData 取订单详情作为抽屉数据（含预估利润）。
func (h *orderPageHandle) fulfilDrawerData(c *gin.Context, q *orderdto.OrderActionPageQuery) *orderdto.OrderFulfilDrawerResp {
	projectID := strings.TrimSpace(q.Project)
	if projectID == "" {
		pageview.FailParam(c, orderErrScene)
		return nil
	}
	orderID := orderQueryID(q.OrderID)
	detail, derr := h.orders.GetOrder(c.Request.Context(), &orderdto.GetOrderReq{ProjectID: projectID, OrderID: orderID})
	if derr != nil {
		pageview.FailScene(c, orderErrScene, derr)
		return nil
	}
	estimate, _ := h.orders.EstimateProfit(c.Request.Context(), projectID, orderID)
	return &orderdto.OrderFulfilDrawerResp{
		SelectedProject: projectID, Order: detail, EstimateProfitText: formatCents(estimate),
	}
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
