package orderhttp

import (
	"context"
	"fmt"
	"net/http"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils/export"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func orderExportColumns() []export.Column[orderdto.OrderExportRow] {
	return []export.Column[orderdto.OrderExportRow]{
		{Key: "id", Label: "ID", Extract: func(o orderdto.OrderExportRow) any { return o.ID }},
		{Key: "orderNo", Label: "订单号", Extract: func(o orderdto.OrderExportRow) any { return o.OrderNo }},
		{Key: "status", Label: "状态", Extract: func(o orderdto.OrderExportRow) any { return o.Status }},
		{Key: "createdVia", Label: "来源", Extract: func(o orderdto.OrderExportRow) any { return o.CreatedVia }},
		{Key: "customerName", Label: "客户姓名", Extract: func(o orderdto.OrderExportRow) any { return o.CustomerName }},
		{Key: "customerEmail", Label: "客户邮箱", Extract: func(o orderdto.OrderExportRow) any { return o.CustomerEmail }},
		{Key: "customerPhone", Label: "客户电话", Extract: func(o orderdto.OrderExportRow) any { return o.CustomerPhone }},
		{Key: "currency", Label: "币种", Extract: func(o orderdto.OrderExportRow) any { return o.Currency }},
		{Key: "subtotal", Label: "商品小计", Extract: func(o orderdto.OrderExportRow) any { return o.SubtotalMajor }},
		{Key: "discountTotal", Label: "优惠", Extract: func(o orderdto.OrderExportRow) any { return o.DiscountMajor }},
		{Key: "shippingTotal", Label: "运费", Extract: func(o orderdto.OrderExportRow) any { return o.ShippingMajor }},
		{Key: "total", Label: "订单总额", Extract: func(o orderdto.OrderExportRow) any { return o.TotalMajor }},
		{Key: "paymentMethod", Label: "支付方式", Extract: func(o orderdto.OrderExportRow) any { return o.PaymentName }},
		{Key: "shipCountry", Label: "国家", Extract: func(o orderdto.OrderExportRow) any { return o.ShipCountry }},
		{Key: "shipCity", Label: "城市", Extract: func(o orderdto.OrderExportRow) any { return o.ShipCity }},
		{Key: "itemQty", Label: "商品件数", Extract: func(o orderdto.OrderExportRow) any { return o.ItemQty }},
		{Key: "shippedQty", Label: "已发件数", Extract: func(o orderdto.OrderExportRow) any { return o.ShippedQty }},
		{Key: "createTime", Label: "下单时间", Extract: func(o orderdto.OrderExportRow) any { return o.CreatedAt }},
	}
}

// OrdersExport 按当前筛选条件或勾选 ID 导出订单列表（xlsx / json）。
func (h *Handle) OrdersExport(c *web.Ctx) {
	query, err := binding.ParseQuery[orderdto.OrderExportQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, err)
		return
	}
	format, cols, selected, rows, err := h.prepareOrdersExport(c.Request().Context(), query)
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	writeOrdersExport(c.Writer(), selected, format, cols, rows)
}

func (h *Handle) prepareOrdersExport(
	ctx context.Context, query *orderdto.OrderExportQuery,
) (string, []export.Column[orderdto.OrderExportRow], string, []orderdto.OrderExportRow, error) {
	format, err := export.ParseFormat(query.Format)
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(orderExportColumns(), query.Fields)
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	projects, err := h.projects.List(ctx)
	if err != nil {
		return "", nil, "", nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	rows, err := h.svc.ExportOrders(ctx, selected, query)
	if err != nil {
		return "", nil, "", nil, err
	}
	return format, cols, selected, rows, nil
}

func writeOrdersExport(w http.ResponseWriter, selected, format string, cols []export.Column[orderdto.OrderExportRow], rows []orderdto.OrderExportRow) {
	export.SetDownloadHeaders(w, fmt.Sprintf("orders-%s", selected[:min(8, len(selected))]), format)
	if format == export.FormatJSON {
		_ = export.WriteJSON(w, cols, rows)
		return
	}
	_ = export.WriteXLSX(w, "订单", cols, rows)
}
