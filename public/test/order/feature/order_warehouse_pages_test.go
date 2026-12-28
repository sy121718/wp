package feature

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/inbound/http"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"golang.org/x/net/html"
)

func newWarehousePagesEngine(t *testing.T, f *orderFixture) *web.Router {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	// 生产装配在基础层挂请求取词作用域：模板的 t 依赖它（T9 后分页/徽标片段用执行期 t）。
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	resolve, strict := text.RoutePort()
	t.Cleanup(func() { text.SetRoutePort(resolve, strict) })
	text.SetRoutePort(engine.URL, false)
	workbench := orderhttp.NewWorkbenchHandle(f.orders, f.projects)
	returns := orderhttp.NewHandle(f.orders, orderhttp.OrderPagePorts{Projects: f.projects, Inventory: f.inventory, Dict: nil})
	engine.GET("/admin/returns", workbench.AftersaleWorkbench).Name("admin.order.returns")
	engine.GET("/admin/returns/detail", returns.ReturnDetailPage).Name("admin.order.returnDetail")
	engine.GET("/admin/orders/detail", returns.OrderDetailPage).Name("admin.order.detail")
	for _, prefix := range []string{"/admin/returns", "/admin/orders/detail"} {
		if err := engine.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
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
	// 先验证生产售后工作台列表包含退货单与详情入口。
	listRec := httptest.NewRecorder()
	engine.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet,
		"/admin/returns?project="+f.projectID, nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("售后工作台应 200，实际 %d：%s", listRec.Code, listRec.Body.String())
	}
	doc, err := html.Parse(listRec.Body)
	if err != nil {
		t.Fatal(err)
	}
	var detailHref string
	for a := range doc.Descendants() {
		if a.Type != html.ElementNode || a.Data != "a" || a.FirstChild == nil || strings.TrimSpace(a.FirstChild.Data) != created.ReturnNo {
			continue
		}
		for _, attr := range a.Attr {
			if attr.Key == "href" {
				detailHref = attr.Val
			}
		}
	}
	detailURL, err := url.ParseRequestURI(detailHref)
	if err != nil || detailURL.Path != "/admin/returns/detail" || detailURL.Host != "" || detailURL.Scheme != "" {
		t.Fatalf("退货单 %s 应链接到本地详情页，实际 %q，错误 %v", created.ReturnNo, detailHref, err)
	}
	params, err := url.ParseQuery(detailURL.RawQuery)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"project": f.projectID, "returnId": fmt.Sprint(created.ID), "page": "1"} {
		if len(params[key]) != 1 || params.Get(key) != want {
			t.Fatalf("退货详情地址 %q 的 %s 应为 %q", detailHref, key, want)
		}
	}

	// 再验证生产退货详情页展示原发货仓与待入库行数事实。
	detailRec := httptest.NewRecorder()
	engine.ServeHTTP(detailRec, httptest.NewRequest(http.MethodGet,
		detailHref, nil))
	if detailRec.Code != http.StatusOK {
		t.Fatalf("退货详情页应 200，实际 %d：%s", detailRec.Code, detailRec.Body.String())
	}
	body := detailRec.Body.String()
	if !strings.Contains(body, "深圳仓") {
		t.Fatalf("退货详情页应显示原发货仓名称，实际 HTML：%s", clipHTML(body))
	}
	if !strings.Contains(body, "待入库行数") {
		t.Fatalf("退货详情页应包含「待入库行数」标签")
	}
	if !strings.Contains(body, `<dd>1</dd>`) {
		t.Fatalf("待入库行数应为 1（有一行还没收货），实际 HTML：%s", clipHTML(body))
	}
	_ = userID
}

func TestUnifiedStatusFollowsShipment(t *testing.T) {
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

	headOf := func() *orderdto.OrderResp {
		t.Helper()
		detail, derr := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.ID})
		if derr != nil || detail.Head == nil {
			t.Fatalf("读订单详情失败: %v", derr)
		}
		return detail.Head
	}

	if head := headOf(); head.Status != ordermodel.OrderStatusPaid {
		t.Fatalf("已付款未发货时状态应是 paid，实际 %q", head.Status)
	}

	if _, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "ff-partial",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	}); serr != nil {
		t.Fatalf("部分发货失败: %v", serr)
	}
	head := headOf()
	if head.Status != ordermodel.OrderStatusPartialShipped {
		t.Fatalf("部分发货后订单状态应是 partial_shipped，实际 %s", head.Status)
	}
	if head.ItemQty != 4 || head.ShippedQty != 2 {
		t.Fatalf("部分发货后件数事实应为 ItemQty=4, ShippedQty=2，实际 %d/%d", head.ItemQty, head.ShippedQty)
	}

	list, lerr := f.orders.ListOrders(ctx, &orderdto.ListOrderReq{
		ProjectID: f.projectID, Status: ordermodel.OrderStatusShipped,
	})
	if lerr != nil {
		t.Fatalf("按已发货筛选失败: %v", lerr)
	}
	found := false
	for _, o := range list.List {
		if o.ID == created.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("按 shipped 筛选应包含 partial_shipped 的单")
	}
	if list.Counts[ordermodel.OrderStatusShipped] != 1 {
		t.Fatalf("已发货桶计数应记 1 张，实际 %d", list.Counts[ordermodel.OrderStatusShipped])
	}

	if _, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "ff-rest",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	}); serr != nil {
		t.Fatalf("剩余发货失败: %v", serr)
	}
	head = headOf()
	if head.Status != ordermodel.OrderStatusShipped {
		t.Fatalf("全部发完后订单状态应是 shipped，实际 %s", head.Status)
	}
	if head.ItemQty != 4 || head.ShippedQty != 4 {
		t.Fatalf("全部发完后件数事实应为 ItemQty=4, ShippedQty=4，实际 %d/%d", head.ItemQty, head.ShippedQty)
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
