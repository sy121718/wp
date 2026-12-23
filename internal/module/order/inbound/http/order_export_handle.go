package orderhttp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils/export"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const orderExportPageSize = 200

func orderExportColumns() []export.Column[*orderdto.OrderResp] {
	return []export.Column[*orderdto.OrderResp]{
		{Key: "id", Label: "ID", Extract: func(o *orderdto.OrderResp) any { return o.ID }},
		{Key: "orderNo", Label: "订单号", Extract: func(o *orderdto.OrderResp) any { return o.OrderNo }},
		{Key: "status", Label: "状态", Extract: func(o *orderdto.OrderResp) any { return o.Status }},
		{Key: "createdVia", Label: "来源", Extract: func(o *orderdto.OrderResp) any { return o.CreatedVia }},
		{Key: "customerName", Label: "客户姓名", Extract: func(o *orderdto.OrderResp) any { return o.CustomerName }},
		{Key: "customerEmail", Label: "客户邮箱", Extract: func(o *orderdto.OrderResp) any { return o.CustomerEmail }},
		{Key: "customerPhone", Label: "客户电话", Extract: func(o *orderdto.OrderResp) any { return o.CustomerPhone }},
		{Key: "currency", Label: "币种", Extract: func(o *orderdto.OrderResp) any { return o.Currency }},
		{Key: "subtotal", Label: "商品小计", Extract: func(o *orderdto.OrderResp) any { return float64(o.Subtotal) / 100.0 }},
		{Key: "discountTotal", Label: "优惠", Extract: func(o *orderdto.OrderResp) any { return float64(o.DiscountTotal) / 100.0 }},
		{Key: "shippingTotal", Label: "运费", Extract: func(o *orderdto.OrderResp) any { return float64(o.ShippingTotal) / 100.0 }},
		{Key: "total", Label: "订单总额", Extract: func(o *orderdto.OrderResp) any { return float64(o.Total) / 100.0 }},
		{Key: "paymentMethod", Label: "支付方式", Extract: func(o *orderdto.OrderResp) any { return firstNonEmpty(o.PaymentMethodTitle, o.PaymentMethod) }},
		{Key: "shipCountry", Label: "国家", Extract: func(o *orderdto.OrderResp) any { return o.ShipCountry }},
		{Key: "shipCity", Label: "城市", Extract: func(o *orderdto.OrderResp) any { return o.ShipCity }},
		{Key: "itemQty", Label: "商品件数", Extract: func(o *orderdto.OrderResp) any { return o.ItemQty }},
		{Key: "shippedQty", Label: "已发件数", Extract: func(o *orderdto.OrderResp) any { return o.ShippedQty }},
		{Key: "createTime", Label: "下单时间", Extract: func(o *orderdto.OrderResp) any { return o.CreateTime.String() }},
	}
}

// OrdersExport 按当前筛选条件或勾选 ID 导出订单列表（xlsx / json）。
func (h *Handle) OrdersExport(c *web.Ctx) {
	query, err := binding.ParseQuery[orderdto.OrderListPageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene, err)
		return
	}
	format, cols, selected, rows, err := h.prepareOrdersExport(c.Request().Context(), c.Request().URL.Query(), query, func(sel string, filter orderdto.OrderPageFilter, page int, ids []uint64) []*orderdto.OrderResp {
		return h.ordersPageData(c, sel, filter, page, orderExportPageSize, "", ids).Orders
	})
	if err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	writeOrdersExport(c.Writer(), selected, format, cols, rows)
}

func (h *Handle) prepareOrdersExport(
	ctx context.Context, qs url.Values, query *orderdto.OrderListPageQuery,
	loadPage func(sel string, filter orderdto.OrderPageFilter, page int, ids []uint64) []*orderdto.OrderResp,
) (string, []export.Column[*orderdto.OrderResp], string, []*orderdto.OrderResp, error) {
	format, err := export.ParseFormat(qs.Get("format"))
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(orderExportColumns(), qs["fields"])
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	projects, err := h.projects.List(ctx)
	if err != nil {
		return "", nil, "", nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	filter := orderFilterOf(query)
	ids := parseUintIDs(qs["ids"])
	rows := make([]*orderdto.OrderResp, 0)
	for page := 1; ; page++ {
		items := loadPage(selected, filter, page, ids)
		if len(items) == 0 {
			break
		}
		rows = append(rows, items...)
		if len(rows) > export.MaxRows {
			return "", nil, "", nil, facing.WithStatus(export.ErrTooManyRows, http.StatusBadRequest)
		}
		if len(items) < orderExportPageSize {
			break
		}
	}
	return format, cols, selected, rows, nil
}

func parseUintIDs(rawIDs []string) []uint64 {
	var ids []uint64
	for _, raw := range rawIDs {
		for _, part := range strings.Split(raw, ",") {
			if n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64); err == nil && n > 0 {
				ids = append(ids, n)
			}
		}
	}
	return ids
}

func writeOrdersExport(w http.ResponseWriter, selected, format string, cols []export.Column[*orderdto.OrderResp], rows []*orderdto.OrderResp) {
	export.SetDownloadHeaders(w, fmt.Sprintf("orders-%s", selected[:min(8, len(selected))]), format)
	if format == export.FormatJSON {
		_ = export.WriteJSON(w, cols, rows)
		return
	}
	_ = export.WriteXLSX(w, "订单", cols, rows)
}
