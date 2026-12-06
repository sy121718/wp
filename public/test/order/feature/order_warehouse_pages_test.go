package feature

import (
	"context"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderstock "go_wp/internal/module/inventory/outbound/orderstock"
	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/inbound/http"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func newWarehousePagesEngine(t *testing.T, f *orderFixture) *web.Router {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	// 生产装配在基础层挂请求取词作用域：模板的 t 依赖它（T9 后分页/徽标片段用执行期 t）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	returns := orderhttp.NewHandle(f.orders, orderhttp.OrderPagePorts{Projects: f.projects, Warehouses: orderstock.NewWarehouseSource(f.inventory), Dict: nil})
	engine.GET("/admin/returns",
		pageview.Slot(orderhttp.ReturnListPageTemplate, pageview.RenderPage), returns.ReturnsPage)
	return engine
}

func TestReturnPageShowsWarehouseFacts(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "退货仓商品", 60, 20)
	orderID, userID, itemID := f.paidOrder(t, "warehouse-return@example.com", vid, 2)

	if _, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: orderID, ProjectID: f.projectID, RequestID: "return-wh-ship",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemID, Quantity: 2}},
	}); serr != nil {
		t.Fatalf("发货失败: %v", serr)
	}
	retReq := f.returnReq(orderID, []orderdto.ReturnItemReq{{OrderItemID: itemID, Quantity: 2}})

	retReq.UserID = userID
	created, rerr := f.orders.RequestReturn(ctx, retReq)
	if rerr != nil {
		t.Fatalf("申请退货失败: %v", rerr)
	}
	if created.ID == 0 {
		t.Fatalf("退货申请应返回单号")
	}

	engine := newWarehousePagesEngine(t, f)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/returns?project="+f.projectID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("退货页应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	if !strings.Contains(body, "深圳仓") {
		t.Fatalf("退货列表应显示原发货仓名称，实际 HTML：%s", clipHTML(body))
	}
	if !strings.Contains(body, "待入库行数") {
		t.Fatalf("退货列表应有「待入库行数」列")
	}

	if !strings.Contains(body, `<strong>1</strong>`) {
		t.Fatalf("待入库行数应为 1（有一行还没收货）")
	}
	_ = userID
}

func TestFulfillmentAxisFollowsShipment(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "履约商品", 70, 20)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 4))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	fulfillmentOf := func() (status, fulfillment string) {
		t.Helper()
		detail, derr := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.ID})
		if derr != nil || detail.Head == nil {
			t.Fatalf("读订单详情失败: %v", derr)
		}
		return detail.Head.Status, detail.Head.FulfillmentStatus
	}

	if _, fulfillment := fulfillmentOf(); fulfillment != ordermodel.FulfillmentPaid {
		t.Fatalf("已付款未发货时履约应是 paid，实际 %q", fulfillment)
	}

	if _, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "ff-partial",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	}); serr != nil {
		t.Fatalf("部分发货失败: %v", serr)
	}
	status, fulfillment := fulfillmentOf()
	if status != ordermodel.OrderStatusPaid {
		t.Fatalf("部分发货后订单状态应仍是 paid，实际 %s", status)
	}
	if fulfillment != ordermodel.FulfillmentPartial {
		t.Fatalf("部分发货后履约应是 partial，实际 %q", fulfillment)
	}

	list, lerr := f.orders.ListOrders(ctx, &orderdto.ListOrderReq{
		ProjectID: f.projectID, FulfillmentStatus: ordermodel.FulfillmentPartial,
	})
	if lerr != nil {
		t.Fatalf("按履约筛选失败: %v", lerr)
	}
	found := false
	for _, o := range list.List {
		if o.ID == created.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("按 partial 筛选应回这张部分发货的单")
	}
	if list.FulfillmentCounts[ordermodel.FulfillmentPartial] != 1 {
		t.Fatalf("履约计数应记 1 张 partial，实际 %d", list.FulfillmentCounts[ordermodel.FulfillmentPartial])
	}

	if _, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "ff-rest",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	}); serr != nil {
		t.Fatalf("剩余发货失败: %v", serr)
	}
	status, fulfillment = fulfillmentOf()
	if status != ordermodel.OrderStatusShipped {
		t.Fatalf("全部发完后订单状态应是 shipped，实际 %s", status)
	}
	if fulfillment != ordermodel.FulfillmentShipped {
		t.Fatalf("全部发完后履约应是 shipped，实际 %q", fulfillment)
	}
}

func strconvU(id uint64) string {
	if id == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for id > 0 {
		i--
		buf[i] = byte('0' + id%10)
		id /= 10
	}
	return string(buf[i:])
}
