package feature

import (
	"context"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
)

// 阶段 E：订单概览的已结算与预估两组口径绝不相加。
func TestOrderOverviewKeepsSettledAndEstimatedSeparate(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "概览商品", 80, 10)
	// 一单完结（已结算）+ 一单只付款（预估）。
	done, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, done.ID)
	if _, derr := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: f.projectID, OrderID: done.ID,
		Packages: []orderdto.PackagePlanReq{{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: f.orderItemIDs(t, done.ID)[0], Quantity: 1}}}},
	}); derr != nil {
		t.Fatalf("分包失败: %v", derr)
	}
	shipPackage(t, f, done)
	_ = f.orders.SyncFulfillment(ctx, f.projectID, done.ID)
	if ferr := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: done.ID}); ferr != nil {
		t.Fatalf("完结失败: %v", ferr)
	}
	open, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, open.ID)

	view, verr := f.orders.OrderOverview(ctx, f.projectID, "", "", "day")
	if verr != nil {
		t.Fatalf("读订单概览失败: %v", verr)
	}
	if view.SettledOrderCount != 1 || view.EstimatedOrderCount != 1 {
		t.Fatalf("两组口径各 1 单，实际 已结算=%d 预估=%d", view.SettledOrderCount, view.EstimatedOrderCount)
	}
	if view.SettledRevenue <= 0 {
		t.Fatalf("已结算收入应为正，实际 %d", view.SettledRevenue)
	}
	// 利润瀑布最后一行等于已结算利润。
	if len(view.ProfitWaterfall) == 0 || view.ProfitWaterfall[len(view.ProfitWaterfall)-1].Value != view.SettledProfit {
		t.Fatalf("利润瀑布终点应等于已结算利润: %+v vs %d", view.ProfitWaterfall, view.SettledProfit)
	}
	for _, row := range view.EstimatedOrders {
		if row.OrderID != open.ID {
			t.Fatalf("预估清单只应含未完结订单，出现 %d", row.OrderID)
		}
	}
}

// 阶段 E：商品概览按订单行快照聚合销量与销售额。
func TestProductOverviewAggregatesBySnapshot(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	pid, vid := f.addProduct(t, "概览统计商品", 120, 20)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	view, verr := f.orders.ProductOverview(ctx, f.projectID, "", "")
	if verr != nil {
		t.Fatalf("读商品概览失败: %v", verr)
	}
	if len(view.Stats) != 1 {
		t.Fatalf("按商品聚合应 1 行，实际 %d", len(view.Stats))
	}
	if view.Stats[0].ProductID != pid || view.Stats[0].Units != 2 {
		t.Fatalf("商品快照聚合不对: %+v", view.Stats[0])
	}
	if view.Stats[0].Sales != created.Total {
		t.Fatalf("销售额应与订单合计一致: %d vs %d", view.Stats[0].Sales, created.Total)
	}
}

// 阶段 E：订单设置页数据往返一致（读回即保存值）。
func TestOrderSettingsPageDataRoundTrips(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if err := f.orders.SaveOrderSettingsPage(ctx, &orderdto.OrderSettingsFormReq{AutoFinishDays: 14,
		ProjectID: f.projectID, UnpaidCancelMinutes: 15, PendingRemindDays: 2, ReturnWindowDays: 9, OrderNoPrefix: "EE",
	}, "1", "tester"); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	page, err := f.orders.OrderSettingsPageData(ctx, f.projectID)
	if err != nil {
		t.Fatalf("读设置页失败: %v", err)
	}
	if page.Settings.UnpaidCancelMinutes != 15 || page.Settings.ReturnWindowDays != 9 || page.Settings.OrderNoPrefix != "EE" {
		t.Fatalf("设置页读回不对: %+v", page.Settings)
	}
	if page.CarrierHref == "" || page.CouponHref == "" {
		t.Fatalf("入口收口链接缺失: %+v", page)
	}
}
