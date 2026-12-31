package feature

import (
	"context"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
)

// 订单列表按商品筛：productId 只命中含该商品订单行的订单。
func TestOrderListFiltersByProduct(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	pidA, vidA := f.addProduct(t, "筛选商品甲", 50, 10)
	pidB, _ := f.addProduct(t, "筛选商品乙", 60, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vidA, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)

	hit, err := f.orders.ListOrders(ctx, &orderdto.ListOrderReq{ProjectID: f.projectID, ProductID: pidA})
	if err != nil {
		t.Fatalf("按商品列订单失败: %v", err)
	}
	if hit.Total != 1 || len(hit.List) != 1 {
		t.Fatalf("按商品应命中 1 单，实际 total=%d list=%d", hit.Total, len(hit.List))
	}
	miss, err := f.orders.ListOrders(ctx, &orderdto.ListOrderReq{ProjectID: f.projectID, ProductID: pidB})
	if err != nil {
		t.Fatalf("按商品列订单失败: %v", err)
	}
	if miss.Total != 0 || len(miss.List) != 0 {
		t.Fatalf("不含该商品的订单不该命中，实际 total=%d", miss.Total)
	}
	all, err := f.orders.ListOrders(ctx, &orderdto.ListOrderReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("不带商品筛选列订单失败: %v", err)
	}
	if all.Total != 1 {
		t.Fatalf("不带 productId 应返回全部 1 单，实际 total=%d", all.Total)
	}
}

// 退货列表按商品筛：productId 只命中含该商品退货项的退货单。
func TestReturnListFiltersByProduct(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	pid, vid := f.addProduct(t, "退货筛选商品", 50, 10)
	otherPID, _ := f.addProduct(t, "无关商品", 60, 10)
	orderID, userID, itemID := f.paidOrder(t, "ret-filter@example.com", vid, 1)
	req := f.returnReq(t, orderID, []orderdto.ReturnItemReq{{OrderItemID: itemID, Quantity: 1}})
	req.UserID = userID
	if _, err := f.orders.RequestReturn(ctx, req); err != nil {
		t.Fatalf("申请退货失败: %v", err)
	}

	hit, err := f.orders.ListReturns(ctx, &orderdto.ReturnListReq{ProjectID: f.projectID, ProductID: pid})
	if err != nil {
		t.Fatalf("按商品列退货失败: %v", err)
	}
	if hit.Total != 1 || len(hit.List) != 1 {
		t.Fatalf("按商品应命中 1 张退货单，实际 total=%d list=%d", hit.Total, len(hit.List))
	}
	miss, err := f.orders.ListReturns(ctx, &orderdto.ReturnListReq{ProjectID: f.projectID, ProductID: otherPID})
	if err != nil {
		t.Fatalf("按商品列退货失败: %v", err)
	}
	if miss.Total != 0 {
		t.Fatalf("不含该商品的退货单不该命中，实际 total=%d", miss.Total)
	}
	all, err := f.orders.ListReturns(ctx, &orderdto.ReturnListReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("不带商品筛选列退货失败: %v", err)
	}
	if all.Total != 1 {
		t.Fatalf("不带 productId 应返回 1 张退货单，实际 total=%d", all.Total)
	}
}
