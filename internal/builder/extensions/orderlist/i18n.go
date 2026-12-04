package orderlist

import (
	"sort"
	"strings"
)

var orderLabels = map[string]struct{ Key, Fallback string }{
	"Loading":           {"olLoading", "正在读取订单…"},
	"Unavailable":       {"olUnavailable", "订单暂不可用，请稍后重试。"},
	"Empty":             {"olEmpty", "还没有订单"},
	"LoginHint":         {"olLoginHint", "登录后可以查看你的订单。"},
	"LoginText":         {"olLoginText", "去登录"},
	"Retry":             {"olRetry", "重试"},
	"All":               {"olAllOrders", "全部订单"},
	"Detail":            {"olDetail", "查看详情"},
	"Back":              {"olBack", "返回订单列表"},
	"Prev":              {"olPrev", "上一页"},
	"Next":              {"olNext", "下一页"},
	"OrderNo":           {"olOrderNo", "订单号"},
	"Created":           {"olCreated", "下单时间"},
	"Total":             {"olTotalPaid", "实付金额"},
	"Subtotal":          {"olSubtotal", "商品小计"},
	"Discount":          {"olDiscount", "优惠"},
	"Shipping":          {"olShipping", "运费"},
	"Tax":               {"olTax", "税费"},
	"Address":           {"olShipAddress", "收货信息"},
	"Payment":           {"olPayment", "付款方式"},
	"Remark":            {"olRemark", "订单备注"},
	"History":           {"olHistory", "订单进度"},
	"Apply":             {"olApplyReturn", "申请退货"},
	"ReturnTitle":       {"olReturnTitle", "退货申请"},
	"ReturnReason":      {"olReturnReason", "退货原因"},
	"ReturnPlaceholder": {"olReturnWhyPh", "请说明退货原因"},
	"ReturnSelect":      {"olReturnSelect", "选择商品"},
	"Quantity":          {"olQuantity", "退货数量"},
	"Returnable":        {"olReturnable", "可退数量"},
	"Submit":            {"olSubmitReturn", "提交申请"},
	"Cancel":            {"olBackToDetail", "返回详情"},
	"NoReturnable":      {"olNoReturnable", "这笔订单当前没有可申请退货的商品。"},
	"Returns":           {"olReturns", "售后进度"},
	"ReturnSuccess":     {"olReturnSuccess", "退货申请已提交"},
	"ScriptHint":        {"olScriptHint", "请启用 JavaScript 查看订单和提交售后申请。"},
	"NotFound":          {"olNotFound", "订单不存在或已无法查看。"},
	"Forbidden":         {"olForbidden", "当前账号无权查看此订单。"},
	"Pending":           {"olPending", "待付款"},
	"Paid":              {"olPaid", "已付款"},
	"Shipped":           {"olShipped", "已发货"},
	"Completed":         {"olCompleted", "已完成"},
	"Cancelled":         {"olCancelled", "已取消"},
	"Refunded":          {"olRefunded", "已退款"},
	"Requested":         {"olReturnReview", "待审核"},
	"Approved":          {"olReturnApprove", "已批准"},
	"Rejected":          {"olReturnReject", "已拒绝"},
	"Received":          {"olReturnReceive", "已收货"},
	"ReturnCompleted":   {"olReturnRefund", "已退款"},
	"ReturnCancelled":   {"olReturnCancel", "已撤销"},
}

func (v *View) ApplyI18n(t func(string, string) string) {
	if v == nil {
		return
	}
	v.Labels = make(map[string]string, len(orderLabels))
	for name, label := range orderLabels {
		if t != nil {
			v.Labels[name] = t(label.Key, label.Fallback)
		} else {
			v.Labels[name] = label.Fallback
		}
	}
	v.LabelAttrs = nil
	keys := make([]string, 0, len(v.Labels))
	for key := range v.Labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		v.LabelAttrs = append(v.LabelAttrs, LabelAttribute{Key: strings.ToLower(key), Value: v.Labels[key]})
	}
	if v.Notice != "" {
		v.Notice = v.Labels["Unavailable"]
	}
}
