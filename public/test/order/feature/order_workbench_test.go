package feature

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	aiservice "go_wp/internal/module/ai/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/http"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/pagination"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func workbenchEngine(t *testing.T, f *orderFixture, user *int64, middleware ...web.Middleware) *web.Router {
	t.Helper()
	if err := casbin.InitCasbin(f.db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = casbin.Close() })
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(e)
	e.Use(func(c *web.Ctx) {
		c.Set("user_id", *user)
		c.Set("username", "order-browser-fixture")
		viewjet.AttachScope(c)
		c.Next()
		if errs := c.Errors(); len(errs) > 0 {
			t.Error(errors.Join(errs...))
		}
	})
	e.Use(middleware...)
	claim := mw.AdminIdempotencyMiddleware(aiservice.NewOpenAPIIdempotencyStore(f.db))
	p := &platform.Platform{DB: f.db, Router: e, API: e.Group("/api", mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).WithBeforeHandler(claim), AdminPages: e.Group("/admin").Page().WithBeforeHandler(claim)}
	m := &orderhttp.OrderModule{Service: f.orders, Deps: orderhttp.OrderDeps{Platform: p, Projects: f.projects}}
	m.Setup()
	for _, prefix := range []string{"/admin/order-taxes", "/admin/orders", "/admin/returns", "/admin/discounts", "/admin/order-carriers", "/admin/coupons", "/admin/my", "/admin/products"} {
		if err := e.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func workbenchGet(t *testing.T, e *web.Router, path string, status int) string {
	t.Helper()
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	if w.Code != status {
		t.Fatalf("GET %s = %d, 期望 %d: %.500s", path, w.Code, status, w.Body.String())
	}
	return w.Body.String()
}

func workbenchPost(t *testing.T, e *web.Router, path string, form url.Values) string {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	e.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("POST %s = %d：%.500s", path, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func (f *orderFixture) workbenchOrder(t *testing.T, variant string, ship bool) *orderdto.CreateOrderResp {
	t.Helper()
	ctx := context.Background()
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(variant, 1))
	if err != nil {
		t.Fatal(err)
	}
	f.payOrder(t, created.ID)
	if ship {
		_, err := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{ProjectID: f.projectID, OrderID: created.ID,
			Packages: []orderdto.PackagePlanReq{{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: f.orderItemIDs(t, created.ID)[0], Quantity: 1}}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		shipPackage(t, f, created)
	}
	return created
}

func (f *orderFixture) finishWorkbenchOrder(t *testing.T, id uint64) {
	t.Helper()
	if err := f.orders.FinishOrder(context.Background(), &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: id}); err != nil {
		t.Fatal(err)
	}
}

func TestWorkbenchPathPermissionsAndLookup(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "分权商品", 50, 20)
	pending := f.workbenchOrder(t, variant, false)
	completed := f.workbenchOrder(t, variant, true)
	f.finishWorkbenchOrder(t, completed.ID)
	user := int64(911)
	installAftersaleViewPort(t, f)
	e := workbenchEngine(t, f, &user)
	az := casbin.GetEnforcer()
	for _, rule := range [][]string{{"911", "/admin/orders/pending", "GET", "order:pending_list"}, {"912", "/admin/returns", "GET", "order:aftersale_list"}, {"912", "/admin/returns/order-lookup", "GET", "order:aftersale_list"}} {
		if _, err := az.AddPolicy(rule); err != nil {
			t.Fatal(err)
		}
	}
	pid := "project=" + f.projectID
	page := workbenchGet(t, e, "/admin/orders/pending?"+pid+"&status=completed", 200)
	if !strings.Contains(page, pending.OrderNo) || strings.Contains(page, completed.OrderNo) {
		t.Fatal("待处理硬锁不符")
	}
	workbenchGet(t, e, "/admin/orders?"+pid, 403)
	workbenchGet(t, e, "/admin/orders/completed?"+pid, 403)
	detail := workbenchGet(t, e, fmt.Sprintf("/admin/orders/detail?%s&from=pending&orderId=%d", pid, pending.ID), 200)
	if strings.Contains(detail, "净出库成本") || strings.Contains(detail, "oeProfitAmount") {
		t.Fatal("详情下发了财务数据")
	}
	user = 912
	checkDrawer := func(want bool) {
		t.Helper()
		body := workbenchGet(t, e, "/admin/returns?"+pid, 200)
		if strings.Contains(body, `data-drawer-src="/admin/returns/new?`) != want {
			t.Fatalf("新建售后入口显示不符合实际授权，期望显示 %v", want)
		}
	}
	checkDrawer(false)
	if _, err := az.AddPolicy([]string{"912", "/admin/returns/create", "POST", "order:aftersale_list"}); err != nil {
		t.Fatal(err)
	}
	checkDrawer(false)
	workbenchGet(t, e, "/admin/returns/new?"+pid, http.StatusForbidden)
	if _, err := az.AddPolicy([]string{"912", "/admin/returns/new", "GET", "order:return_new"}); err != nil {
		t.Fatal(err)
	}
	checkDrawer(true)
	for _, status := range []string{"requested", "rejected", "approved", "received", "completed", "cancelled"} {
		filtered := workbenchGet(t, e, "/admin/returns?"+pid+"&status="+status+"&serviceType=gift&serviceType=exchange", 200)
		if !strings.Contains(filtered, `name="status" value="`+status+`" checked`) || strings.Contains(filtered, `type="hidden" name="status"`) || strings.Contains(filtered, `form="as-filters"`) {
			t.Errorf("售后筛选没有唯一保留 %s", status)
		}
	}
	body := workbenchGet(t, e, "/admin/returns/order-lookup?"+pid+"&q=buyer", 200)
	if !strings.Contains(body, pending.OrderNo) || !strings.Contains(body, completed.OrderNo) {
		t.Fatalf("查单结果不全：%s", body)
	}
	for _, key := range []string{"profit", "cost", "customer_email", "customer_phone"} {
		if strings.Contains(strings.ToLower(body), key) {
			t.Fatalf("查单泄露字段 %s", key)
		}
	}
	if body := workbenchGet(t, e, "/admin/returns/order-lookup?"+pid+"&q=b", 200); !strings.Contains(body, `"data":[]`) {
		t.Fatalf("不足两字符应返回空结果：%s", body)
	}
	workbenchGet(t, e, "/api/order/list?"+pid, 403)
}

func TestWorkbenchWithoutSelectedProjectDoesNotLoadOrders(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "工程隔离商品", 50, 10)
	f.workbenchOrder(t, variant, false)
	ctx := t.Context()
	pending, err := f.orders.PendingWorkbench(ctx, "", "", 1)
	if err != nil || len(pending.Orders) != 0 {
		t.Fatalf("没有选择工程时待处理工作台应为空：%+v %v", pending, err)
	}
	aftersales, err := f.orders.AftersaleWorkbench(ctx, "", &orderdto.AftersaleWorkbenchQuery{})
	if err != nil || len(aftersales.Rows) != 0 {
		t.Fatalf("没有选择工程时售后工作台应为空：%+v %v", aftersales, err)
	}
	completed, err := f.orders.CompletedWorkbench(ctx, "", &orderdto.OverviewQuery{})
	if err != nil || len(completed.Orders) != 0 || completed.Settlement.Total.Orders != 0 {
		t.Fatalf("没有选择工程时结算工作台应为空：%+v %v", completed, err)
	}
}

// 概览和批量完结需要路由反查与视图授权，沿用本用例的 Casbin 策略。
func installWorkbenchViewPorts(t *testing.T, e *web.Router) {
	t.Helper()
	previous, strict := viewjet.RoutePort()
	viewjet.SetRoutePort(e.URL, false)
	t.Cleanup(func() { viewjet.SetRoutePort(previous, strict) })
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == "POST" && path == "/api/order/status" {
				return &pageview.Resource{Title: "变更订单状态"}
			}
			return nil
		},
		CanAccess: func(c *web.Ctx, path, method string) bool {
			ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
			return err == nil && ok
		}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
}

func TestWorkbenchCards(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "卡片商品", 50, 20)
	order := f.workbenchOrder(t, variant, true)
	user := int64(1)
	e := workbenchEngine(t, f, &user)
	installWorkbenchViewPorts(t, e)
	pid := "project=" + f.projectID
	all := workbenchGet(t, e, "/admin/orders/overview?"+pid, 200)
	for _, path := range []string{"/admin/orders/pending?", "/admin/returns?", "/admin/orders/completed?"} {
		if !strings.Contains(all, `href="`+path) {
			t.Fatalf("未显示快捷卡 %s", path)
		}
	}
	if got := f.orderStatusOf(t, order.ID); got != "shipped" {
		t.Fatalf("仓库必须直接推进已发货，实际 %q", got)
	}
	ctx := context.Background()
	cards, err := f.orders.WorkbenchCards(ctx, f.projectID, orderdto.OrderWorkbenchCards{Pending: true, Aftersale: true, Completed: true})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.orders.PendingWorkbench(ctx, f.projectID, "", 1)
	if err != nil || rows.Total != cards.PendingCount || cards.AwaitingFinishCount != 1 {
		t.Fatalf("快捷卡与待处理口径不一致：%+v %v", cards, err)
	}
	if _, err := casbin.GetEnforcer().RemovePolicy("1", "/admin/orders/completed", "GET", "order:completed_list"); err != nil {
		t.Fatal(err)
	}
	all = workbenchGet(t, e, "/admin/orders/overview?"+pid, 200)
	if strings.Contains(all, `href="/admin/orders/completed?`) {
		t.Fatal("无权限时仍显示已完结卡")
	}
}

func TestOrderBulkFinishRequiresOwnPermission(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "完结权限", 50, 20)
	f.workbenchOrder(t, variant, true)
	user := int64(1)
	e := workbenchEngine(t, f, &user)
	installWorkbenchViewPorts(t, e)
	path := "/admin/orders?project=" + f.projectID
	for _, granted := range []bool{true, false} {
		if !granted {
			if removed, err := casbin.GetEnforcer().RemovePolicy("1", "/admin/orders/bulk-finish", "POST", "order:bulk_finish"); err != nil || !removed {
				t.Fatalf("撤销完结权限失败 %v", err)
			}
		}
		body := workbenchGet(t, e, path, 200)
		if strings.Contains(body, `data-write action="/admin/orders/bulk-finish"`) != granted || !strings.Contains(body, `method="post" action="/api/order/status"`) {
			t.Fatalf("批量完结必须独立于通用流转权限 granted=%v", granted)
		}
		_, selectBody, found := strings.Cut(body, `name="toStatus"`)
		options, _, closed := strings.Cut(selectBody, "</select>")
		if !found || !closed || strings.Contains(options, `value="completed"`) || strings.Contains(options, `value="failed"`) {
			t.Fatal("通用流转下拉必须存在且排除完结、失败")
		}
	}
}

func TestWorkbenchMovesFinishedOrder(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "履约商品", 50, 20)
	order := f.workbenchOrder(t, variant, true)
	user := int64(1)
	e := workbenchEngine(t, f, &user)
	pid := "project=" + f.projectID
	before := workbenchGet(t, e, "/admin/orders/pending?"+pid+"&status=shipped", 200)
	if !strings.Contains(before, order.OrderNo) {
		t.Fatal("发包后的订单应在待处理页")
	}
	workbenchPost(t, e, "/admin/orders/finish", url.Values{"projectId": {f.projectID}, "orderId": {strconv.FormatUint(order.ID, 10)}})
	pending := workbenchGet(t, e, "/admin/orders/pending?"+pid, 200)
	completed := workbenchGet(t, e, "/admin/orders/completed?"+pid, 200)
	if strings.Contains(pending, order.OrderNo) || !strings.Contains(completed, order.OrderNo) {
		t.Fatal("完结订单未从待处理移入已完结")
	}
}

func TestWorkbenchBulkAndAutomaticFinish(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "批量商品", 60, 20)
	first, second := f.workbenchOrder(t, variant, true), f.workbenchOrder(t, variant, true)
	blocked := f.workbenchOrder(t, variant, true)
	unshipped := f.workbenchOrder(t, variant, false)
	f.seedReturn(t, blocked, f.orderItemIDs(t, blocked.ID)[0], 1)
	ctx := context.Background()
	user := int64(1)
	e := workbenchEngine(t, f, &user)
	blockedID := strconv.FormatUint(blocked.ID, 10)
	unshippedID := strconv.FormatUint(unshipped.ID, 10)
	receipt := workbenchPost(t, e, "/admin/orders/bulk-finish", url.Values{
		"projectId": {f.projectID}, "ids": {strconv.FormatUint(first.ID, 10), blockedID, unshippedID, strconv.FormatUint(second.ID, 10)},
	})
	if !strings.Contains(receipt, "<p>成功 2 · 失败 2</p>") || strings.Count(receipt, "<li>") != 2 ||
		!regexp.MustCompile(`<li>\s*`+blockedID+`\s+·\s+存在进行中的售后单\s*</li>`).MatchString(receipt) ||
		!regexp.MustCompile(`<li>\s*`+unshippedID+`\s+·\s+未全包发货\s*</li>`).MatchString(receipt) {
		t.Fatalf("批量回执不符：%s", receipt)
	}
	for _, order := range []*orderdto.CreateOrderResp{first, second} {
		row, err := f.orderModel.GetByID(ctx, order.ID, f.projectID)
		if err != nil || row.FrozenAt == nil || row.ProfitAmount != order.Total-row.CostTotal-row.ShipCostTotal-row.FeeTotal {
			t.Fatalf("批量完结未正确冻结：%+v %v", row, err)
		}
	}
	due, recent := f.workbenchOrder(t, variant, true), f.workbenchOrder(t, variant, true)
	now := time.Now().UTC()
	if err := f.orders.SaveOrderSettings(ctx, f.projectID, &orderdto.OrderSettingsReq{UnpaidCancelMinutes: 30, AutoFinishEnabled: true, AutoFinishDays: 7}, "1", "测试"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{due.ID, blocked.ID} {
		if err := f.patchOrder(ctx, id, map[string]any{"shipped_at": now.AddDate(0, 0, -8)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.patchOrder(ctx, recent.ID, map[string]any{"shipped_at": now.AddDate(0, 0, -3)}); err != nil {
		t.Fatal(err)
	}
	other := uuid.NewString()
	support.SeedProjectRow(t, f.db, other, "自动完结未开启")
	otherOrder := orderdto.CreateOrderResp{}
	if err := f.db.Raw("INSERT INTO orders(project_id, order_no, status, shipped_at) VALUES (?, 'OFF-AUTO', 'shipped', ?) RETURNING id", other, now.AddDate(0, 0, -8)).Scan(&otherOrder.ID).Error; err != nil {
		t.Fatal(err)
	}
	if n, err := f.orders.AutoFinishOrders(ctx, now); err != nil || n != 1 {
		t.Fatalf("应自动完结 1 单，实际 %d %v", n, err)
	}
	var operator string
	if err := f.db.Raw("SELECT operator_type FROM order_status_logs WHERE order_id = ? AND to_status = 'completed'", due.ID).Scan(&operator).Error; err != nil || operator != "system" {
		t.Fatalf("系统日志不符：%q %v", operator, err)
	}
	for _, id := range []uint64{blocked.ID, recent.ID} {
		if got := f.orderStatusOf(t, id); got != "shipped" {
			t.Fatalf("订单 %d 不应进入自动完结，实际 %q", id, got)
		}
	}
	otherRow, err := f.orderModel.GetByID(ctx, otherOrder.ID, other)
	if err != nil || otherRow == nil || otherRow.FrozenAt != nil {
		t.Fatalf("关闭开关的工程不应冻结订单：%+v %v", otherRow, err)
	}

}

func TestWorkbenchPreCompletionReturnRefund(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "回库商品", 70, 10)
	order := f.workbenchOrder(t, variant, true)
	ctx := context.Background()
	draft := &orderdto.AftersaleCreateForm{ProjectID: f.projectID, OrderID: order.ID, ServiceType: "return_refund", Reason: "退货", RefundAmount: 300,
		AttachmentIDs: []int64{stableAttachmentID(t, f)}, ReturnItemIDs: f.orderItemIDs(t, order.ID), ReturnQuantities: []int{1}}
	id, err := f.orders.CreateAftersale(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil || rt.Status != "approved" || rt.OrderStage != "pre_complete" {
		t.Fatalf("后台建单未直通：%+v %v", rt, err)
	}
	var inboundID, itemID string
	if err := f.db.Raw("SELECT i.return_inbound_id, i.id FROM inventory_return_inbound_items i JOIN inventory_return_inbounds r ON r.id = i.return_inbound_id WHERE r.source_ref = ?", rt.ReturnInboundRef).Row().Scan(&inboundID, &itemID); err != nil {
		t.Fatal(err)
	}
	_, err = f.inventory.ReceiveReturnInbound(ctx, &inventorydto.ReceiveReturnInboundReq{ProjectID: f.projectID, ID: inboundID,
		AttachmentIDs: draft.AttachmentIDs, LineItemID: []string{itemID}, LineQuantity: []string{"1"}, LineDisposition: []string{"good"}, LineWarehouse: []string{f.warehouse}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: order.ID}); err == nil {
		t.Fatal("未退款的售后应阻止完结")
	}
	if err := f.orders.ConfirmAftersaleRefund(ctx, &orderdto.AftersaleActionForm{ProjectID: f.projectID, ReturnID: id}); err != nil {
		t.Fatal(err)
	}
	f.finishWorkbenchOrder(t, order.ID)
	frozen, err := f.orderModel.GetByID(ctx, order.ID, f.projectID)
	if err != nil || frozen.CostTotal != 0 || frozen.RefundTotal != 300 || frozen.ProfitAmount != order.Total-300-frozen.ShipCostTotal-frozen.FeeTotal || f.stockOf(t, variant) != 10 {
		t.Fatalf("回库后冻结成本或退款错误：%+v %v", frozen, err)
	}
}

func TestWorkbenchPostCompletionRefundAndGift(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "赠品", 50, 10)
	order := f.workbenchOrder(t, variant, true)
	f.finishWorkbenchOrder(t, order.ID)
	ctx := context.Background()
	before, err := f.orderModel.GetByID(ctx, order.ID, f.projectID)
	if err != nil {
		t.Fatal(err)
	}
	req := &orderdto.AftersaleCreateForm{ProjectID: f.projectID, OrderID: order.ID, ServiceType: "refund_only", Reason: "价保", RefundAmount: 200, AttachmentIDs: []int64{stableAttachmentID(t, f)}}
	id, err := f.orders.CreateAftersale(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil || rt.Status != "completed" || rt.OrderStage != "post_complete" || rt.PostAdjustmentID == nil {
		t.Fatalf("仅退款未完成记账：%+v %v", rt, err)
	}
	req.ServiceType, req.Reason, req.RefundAmount = "gift", "补赠", 0
	req.ReshipItemIDs, req.ReshipQuantities = f.orderItemIDs(t, order.ID), []int{1}
	id, err = f.orders.CreateAftersale(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	rt, err = f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil || rt.Status != "approved" {
		t.Fatalf("赠送未推仓：%+v %v", rt, err)
	}
	shipPackage(t, f, &orderdto.CreateOrderResp{OrderNo: rt.OutboundSourceRef})
	rt, err = f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil || rt.Status != "completed" || rt.PostAdjustmentID == nil || f.stockOf(t, variant) != 8 {
		t.Fatalf("赠送未扣库存或记账：%+v %v", rt, err)
	}
	after, err := f.orderModel.GetByID(ctx, order.ID, f.projectID)
	if err != nil || !after.FrozenAt.Equal(*before.FrozenAt) || after.ProfitAmount != before.ProfitAmount {
		t.Fatal("完结后售后改动了原单快照")
	}
	entries, err := f.orderModel.SumPostAdjustmentsByKind(ctx, f.projectID, order.ID)
	if err != nil || entries["refund"] != 200 || entries["after_sale_cost"] < 1200 {
		t.Fatalf("售后流水不符：%+v %v", entries, err)
	}
	report, err := f.orders.SettlementSummary(ctx, f.projectID, "", "", "day")
	if err != nil || report.Total.NetProfit != before.ProfitAmount-entries["refund"]-entries["after_sale_cost"] {
		t.Fatalf("真实净利不符：%+v %v", report, err)
	}
}

func TestWorkbenchExchangeWaitsForBothWarehouseDirections(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "换货商品", 70, 10)
	order := f.workbenchOrder(t, variant, true)
	f.finishWorkbenchOrder(t, order.ID)
	ctx := t.Context()
	items := f.orderItemIDs(t, order.ID)
	attachments := []int64{stableAttachmentID(t, f)}
	id, err := f.orders.CreateAftersale(ctx, &orderdto.AftersaleCreateForm{
		ProjectID: f.projectID, OrderID: order.ID, ServiceType: "exchange", Reason: "换货", RefundAmount: 200,
		AttachmentIDs: attachments, ReturnItemIDs: items, ReturnQuantities: []int{1}, ReshipItemIDs: items, ReshipQuantities: []int{1},
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil || row == nil || row.ReturnInboundRef == "" || row.OutboundSourceRef == "" {
		t.Fatalf("换货未同时下发两张仓库单据：%+v %v", row, err)
	}
	shipPackage(t, f, &orderdto.CreateOrderResp{OrderNo: row.OutboundSourceRef})
	row, err = f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil || row.Status != "approved" || row.PostAdjustmentID != nil {
		t.Fatalf("换货只发包时应继续等验货：%+v %v", row, err)
	}
	if err := f.orders.CancelAftersale(ctx, &orderdto.AftersaleActionForm{ProjectID: f.projectID, ReturnID: id}); err == nil {
		t.Fatal("换货发包后不应允许作废")
	}
	var inboundID, itemID string
	if err := f.db.Raw("SELECT i.return_inbound_id, i.id FROM inventory_return_inbound_items i JOIN inventory_return_inbounds r ON r.id = i.return_inbound_id WHERE r.source_ref = ?", row.ReturnInboundRef).Row().Scan(&inboundID, &itemID); err != nil {
		t.Fatal(err)
	}
	_, err = f.inventory.ReceiveReturnInbound(ctx, &inventorydto.ReceiveReturnInboundReq{ProjectID: f.projectID, ID: inboundID,
		AttachmentIDs: attachments, LineItemID: []string{itemID}, LineQuantity: []string{"1"}, LineDisposition: []string{"good"}, LineWarehouse: []string{f.warehouse}})
	if err != nil {
		t.Fatal(err)
	}
	row, err = f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil || row.Status != "completed" || row.PostAdjustmentID == nil || f.stockOf(t, variant) != 9 {
		t.Fatalf("换货双向完成后没有正确闭环：%+v %v", row, err)
	}
	entries, err := f.orderModel.SumPostAdjustmentsByKind(ctx, f.projectID, order.ID)
	if err != nil || entries["refund"] != 200 || entries["after_sale_cost"] != 1200 {
		t.Fatalf("同 SKU 换货应只记运费和差价：%+v %v", entries, err)
	}
}

func TestWorkbenchCancelAndShipUseSameCommitBoundary(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "作废竞争商品", 60, 10)
	order := f.workbenchOrder(t, variant, true)
	f.finishWorkbenchOrder(t, order.ID)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	attachments := []int64{stableAttachmentID(t, f)}
	id, err := f.orders.CreateAftersale(ctx, &orderdto.AftersaleCreateForm{
		ProjectID: f.projectID, OrderID: order.ID, ServiceType: "gift", Reason: "补赠", AttachmentIDs: attachments,
		ReshipItemIDs: f.orderItemIDs(t, order.ID), ReshipQuantities: []int{1},
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil {
		t.Fatal(err)
	}
	var outboundID, itemID string
	if err := f.db.Raw("SELECT i.outbound_order_id, i.id FROM inventory_outbound_order_items i JOIN inventory_outbound_orders o ON o.id = i.outbound_order_id WHERE o.source_ref = ?", row.OutboundSourceRef).Row().Scan(&outboundID, &itemID); err != nil {
		t.Fatal(err)
	}
	start, shipped, cancelled := make(chan struct{}), make(chan error, 1), make(chan error, 1)
	go func() {
		<-start
		_, err := f.inventory.ShipOutbound(ctx, &inventorydto.ShipOutboundReq{ProjectID: f.projectID, ID: outboundID, CarrierName: "顺丰", TrackingNo: "SF-RACE",
			AttachmentIDs: attachments, ShippingCost: "12.00", ItemID: []string{itemID}, ItemWarehouse: []string{f.warehouse}, ItemShipQty: []string{"1"}})
		shipped <- err
	}()
	go func() {
		<-start
		cancelled <- f.orders.CancelAftersale(ctx, &orderdto.AftersaleActionForm{ProjectID: f.projectID, ReturnID: id})
	}()
	close(start)
	shipErr, cancelErr := <-shipped, <-cancelled
	if (shipErr == nil) == (cancelErr == nil) || ctx.Err() != nil {
		t.Fatalf("发包与作废应仅一方成功：发包 %v，作废 %v，上下文 %v", shipErr, cancelErr, ctx.Err())
	}
	row, err = f.returnModel.GetByID(ctx, f.projectID, id)
	if err != nil {
		t.Fatal(err)
	}
	if shipErr == nil && (row.Status != "completed" || row.PostAdjustmentID == nil || f.stockOf(t, variant) != 8) {
		t.Fatalf("发包胜出后缺少冻结事实：%+v", row)
	}
	if cancelErr == nil && (row.Status != "cancelled" || row.PostAdjustmentID != nil || f.stockOf(t, variant) != 9) {
		t.Fatalf("作废胜出后出现账务或库存变化：%+v", row)
	}
}

func TestWorkbenchSettlementGrainsAndRanking(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "冻结排行商品", 50, 20)
	_, openVariant := f.addProduct(t, "未完结排除商品", 60, 20)
	f.workbenchOrder(t, openVariant, false)
	now := time.Now().UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	first, second := f.workbenchOrder(t, variant, true), f.workbenchOrder(t, variant, true)
	// 冻结前补齐套装快照：排行只读本体，不重复统计组件。
	parent := f.orderItemIDs(t, first.ID)[0]
	if err := f.db.Exec("UPDATE order_items SET is_bundle = true WHERE id = ?", parent).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("INSERT INTO order_items(order_id, product_id, variant_id, product_name, quantity, parent_item_id) SELECT order_id, product_id, variant_id, '套装子件不计入排行', 3, id FROM order_items WHERE id = ?", parent).Error; err != nil {
		t.Fatal(err)
	}
	for i, order := range []*orderdto.CreateOrderResp{first, second} {
		at := month.AddDate(0, 0, i-1)
		if err := f.patchOrder(context.Background(), order.ID, map[string]any{"status": "completed", "completed_at": at, "frozen_at": at, "profit_amount": order.Total - 2000, "cost_total": 2000}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := month.AddDate(0, 0, -3).Format(time.DateOnly), now.Format(time.DateOnly)
	for _, grain := range []string{"day", "week", "month"} {
		r, err := f.orders.CompletedWorkbench(context.Background(), f.projectID, &orderdto.OverviewQuery{From: from, To: to, Grain: grain})
		if err != nil {
			t.Fatal(err)
		}
		var n, revenue int64
		for _, bucket := range r.Settlement.Periods {
			n += bucket.Orders
			revenue += bucket.Revenue
		}
		total := r.Settlement.Total
		if n != 2 || n != total.Orders || revenue != first.Total+second.Total || revenue != total.Revenue || total.AOV != revenue/n || total.Margin != float64(total.Profit)/float64(revenue)*100 {
			t.Fatalf("%s 汇总口径不符：%+v", grain, total)
		}
		if len(r.Products) != 1 || r.Products[0].Units != 2 || r.Products[0].ProductName != "冻结排行商品" {
			t.Fatalf("%s 商品排行范围不符：%+v", grain, r.Products)
		}
	}
}

func TestSettlementRevenueUsesFrozenBaseAndShippingDelta(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "结算运费", 50, 20)
	now := time.Now().UTC()
	for _, tc := range []struct{ base, shipping int64 }{{8123, 99}, {0, 100}} {
		order := f.workbenchOrder(t, variant, true)
		if err := f.patchOrder(t.Context(), order.ID, map[string]any{
			"status": "completed", "completed_at": now, "frozen_at": now, "total": 5001,
			"base_total": tc.base, "shipping_total": 100, "customer_shipping_fee": tc.shipping, "fx_rate": "1.5", "refund_total": 10,
		}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := now.Add(-time.Minute), now.Add(time.Minute)
	rows, n, err := f.orderModel.SettlementOrders(t.Context(), f.projectID, "completed", from, to, pagination.ByPage(1, 10))
	if err != nil || n != 2 || len(rows) != 2 || rows[0].Revenue != 7502-10 || rows[1].Revenue != 8123-2-10 {
		t.Fatalf("主币快照、运费差额或退款口径错误 %+v %v", rows, err)
	}
	buckets, _, err := f.orderModel.SettlementBuckets(t.Context(), f.projectID, "completed", "day", from, to, ordermodel.OrderOverviewFilter{})
	if err != nil || len(buckets) != 1 || buckets[0].Revenue != rows[0].Revenue+rows[1].Revenue {
		t.Fatalf("结算汇总与明细不一致 %+v %v", buckets, err)
	}
}

func TestDispatchAndShipmentShareOrderItemBudget(t *testing.T) {
	f := newOrderFixture(t)
	ctx := t.Context()
	_, v := f.addProduct(t, "混合发货", 70, 10)
	order, err := f.orders.CreateOrder(ctx, f.createBaseReq(v, 4))
	if err != nil {
		t.Fatal(err)
	}
	f.payOrder(t, order.ID)
	item := f.orderItemIDs(t, order.ID)[0]
	direct := func(n int) error {
		_, err := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{ProjectID: f.projectID, OrderID: order.ID, Lines: []orderdto.ShipLineReq{{OrderItemID: item, Quantity: n}}})
		return err
	}
	dispatch := func(n int) error {
		_, err := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{ProjectID: f.projectID, OrderID: order.ID, Packages: []orderdto.PackagePlanReq{{Lines: []orderdto.PackagePlanLine{{OrderItemID: item, Quantity: n}}}}})
		return err
	}
	if err := direct(1); err != nil {
		t.Fatal(err)
	}
	if err := dispatch(4); err == nil {
		t.Fatal("分包未扣除直发")
	}
	if err := dispatch(1); err != nil {
		t.Fatal(err)
	}
	if err := direct(3); err == nil {
		t.Fatal("直发未扣除待发包")
	}
	req := &orderdto.ListShipmentReq{ProjectID: f.projectID, OrderID: order.ID}
	form, err := f.orders.BuildShipForm(ctx, req)
	if err != nil || len(form.Lines) != 1 || form.Lines[0].Remaining != 2 || form.Lines[0].Shipped != 1 {
		t.Fatalf("待发包不能计入已发或剩余 %+v %v", form, err)
	}
	left, err := f.orders.DispatchItems(ctx, f.projectID, order.ID)
	if err != nil || len(left) != 1 || left[0].Quantity != form.Lines[0].Remaining {
		t.Fatalf("分包与直发口径不符 %+v %v", left, err)
	}
	if err := direct(2); err != nil {
		t.Fatal(err)
	}
	if f.orderStatusOf(t, order.ID) != "partial_shipped" || f.reservedOf(t, v) != 1 {
		t.Fatal("最后一包发货前不应结案")
	}
	shipPackage(t, f, order)
	if err := f.orders.SyncFulfillment(ctx, f.projectID, order.ID); err != nil {
		t.Fatal(err)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: order.ID})
	if err != nil || detail.Head.Status != "shipped" || detail.Head.ShippedQty != 4 || f.stockOf(t, v) != 6 || f.reservedOf(t, v) != 0 {
		t.Fatalf("混合履约件数、状态或库存不符 %+v %v", detail, err)
	}
}

func TestAftersaleDuplicateItemRejectsBeforeWarehouse(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "售后重复行", 80, 10)
	order := f.workbenchOrder(t, variant, true)
	item := f.orderItemIDs(t, order.ID)[0]
	before := f.tableCount(t, "inventory_outbound_orders")
	req := &orderdto.AftersaleCreateForm{ProjectID: f.projectID, OrderID: order.ID, ServiceType: "exchange", Reason: "换货", AttachmentIDs: []int64{stableAttachmentID(t, f)}, ReshipItemIDs: []uint64{item}, ReshipQuantities: []int{1}, ReturnItemIDs: []uint64{item, item}}
	for _, q := range [][]int{{1, 0}, {0, 1}, {1, 1}} {
		req.ReturnQuantities = q
		if _, err := f.orders.CreateAftersale(t.Context(), req); err == nil {
			t.Fatalf("重复行未拒绝 %v", q)
		}
	}
	if f.tableCount(t, "order_returns") != 0 || f.tableCount(t, "inventory_return_inbounds") != 0 || f.tableCount(t, "inventory_outbound_orders") != before {
		t.Fatal("重复行留下了售后或仓库单据")
	}
	req.ReturnItemIDs, req.ReturnQuantities = []uint64{item}, []int{1}
	if _, err := f.orders.CreateAftersale(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if _, err := f.orders.CreateAftersale(t.Context(), req); err == nil || f.tableCount(t, "order_return_items") != 1 || f.tableCount(t, "inventory_return_inbounds") != 1 {
		t.Fatal("同一商品行可重复退换")
	}
}

// 快捷抽屉的动作只能来自路由，不能借用别的写权限或靠查询参数切换动作。
func TestOrderQuickActionGuards(t *testing.T) {
	f := newOrderFixture(t)
	_, variant := f.addProduct(t, "抽屉分权", 50, 10)
	pending, err := f.orders.CreateOrder(t.Context(), f.createBaseReq(variant, 1))
	if err != nil {
		t.Fatal(err)
	}
	paid := f.workbenchOrder(t, variant, false)
	user := int64(920)
	e := workbenchEngine(t, f, &user)
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(c *web.Ctx, path, method string) bool {
		ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
		return err == nil && ok
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	drawers := []struct {
		path, target, code, override string
		orderID                      uint64
	}{
		{"/admin/orders/pay-form", "/api/order/status", "order:status", "note", pending.ID},
		{"/admin/orders/cancel-form", "/api/order/cancel", "order:cancel", "address", paid.ID},
		{"/admin/orders/address-form", "/admin/orders/shipping-address", "order:shipping_address", "cancel", paid.ID},
		{"/admin/orders/note-form", "/api/order/note", "order:note", "pay", pending.ID},
	}
	for _, granted := range drawers {
		user++
		ok, err := casbin.GetEnforcer().AddPolicy(strconv.FormatInt(user, 10), granted.target, "POST", granted.code)
		if err != nil || !ok {
			t.Fatalf("授予 %s 失败 %v", granted.target, err)
		}
		for _, d := range drawers {
			query := fmt.Sprintf("?project=%s&orderId=%d&action=%s", f.projectID, d.orderID, d.override)
			if granted != d {
				workbenchGet(t, e, d.path+query, http.StatusForbidden)
				continue
			}
			got := workbenchGet(t, e, d.path+query, http.StatusOK)
			if !strings.Contains(got, "data-drawer-fragment") || !strings.Contains(got, `action="`+d.target+`"`) || strings.Count(got, "<form ") != 1 {
				t.Fatalf("%s 的表单与授权动作不符：%.500s", d.path, got)
			}
		}
		if granted.target == "/api/order/status" {
			workbenchGet(t, e, fmt.Sprintf("%s?project=%s&orderId=%d", granted.path, f.projectID, paid.ID), http.StatusConflict)
		}
	}
}

func TestDiscountRuleDrawerGuards(t *testing.T) {
	f := newOrderFixture(t)
	rule := &orderdto.DiscountRuleResp{ProjectID: f.projectID, Name: "精确回显", Priority: 1,
		Conditions: []orderdto.DiscountRuleConditionReq{{Kind: "min_subtotal", Values: []string{"9007199254740993"}}},
		Actions:    []orderdto.DiscountRuleActionReq{{Kind: "fixed", Value: 1}, {Kind: "bogo", BuyQty: 2, GetQty: 1}}}
	if err := f.orders.SaveDiscountRule(t.Context(), rule); err != nil {
		t.Fatal(err)
	}
	user := int64(940)
	e := workbenchEngine(t, f, &user)
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(c *web.Ctx, path, method string) bool {
		ok, err := mw.EnforceForUser(mw.GetUserID(c), path, method)
		return err == nil && ok
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	for _, tc := range []struct {
		read, save bool
		want       int
	}{
		{false, false, http.StatusForbidden}, {true, false, http.StatusForbidden}, {false, true, http.StatusForbidden}, {true, true, http.StatusOK},
	} {
		user++
		grant := func(path, method, code string) {
			ok, err := casbin.GetEnforcer().AddPolicy(strconv.FormatInt(user, 10), path, method, code)
			if err != nil || !ok {
				t.Fatalf("授予 %s 失败 %v", path, err)
			}
		}
		if tc.read {
			grant("/admin/discounts", "GET", "order:discount_list")
		}
		if tc.save {
			grant("/admin/discounts/save", "POST", "order:discount_save")
		}
		path := "/admin/discounts/drawer?project=" + f.projectID
		workbenchGet(t, e, path, tc.want)
		body := workbenchGet(t, e, path+"&id="+rule.ID, tc.want)
		if tc.want == http.StatusOK {
			for _, want := range []string{`action="/admin/discounts/save"`, `value="90071992547409.93"`, `value="0.01"`, `value="100"`, `精确回显`} {
				if !strings.Contains(body, want) {
					t.Errorf("编辑抽屉缺少 %q", want)
				}
			}
		}
	}
}
