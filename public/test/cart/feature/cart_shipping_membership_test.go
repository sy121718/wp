package feature

import (
	"context"
	"testing"

	cartservice "go_wp/internal/module/cart/service"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipservice "go_wp/internal/module/membership/service"
	orderdto "go_wp/internal/module/order/dto"
)

func (f *cartFixture) shippingTotalOfOrder(t *testing.T, orderID uint64) int64 {
	t.Helper()
	detail, err := f.orders.GetOrder(context.Background(), &orderdto.GetOrderReq{
		ProjectID: f.projectID, OrderID: orderID,
	})
	if err != nil {
		t.Fatalf("读订单失败: %v", err)
	}
	return detail.Head.ShippingTotal
}

func (f *cartFixture) subtotalOfOrder(t *testing.T, orderID uint64) int64 {
	t.Helper()
	detail, err := f.orders.GetOrder(context.Background(), &orderdto.GetOrderReq{
		ProjectID: f.projectID, OrderID: orderID,
	})
	if err != nil {
		t.Fatalf("读订单失败: %v", err)
	}
	return detail.Head.Subtotal
}

func (f *cartFixture) orderUserID(t *testing.T, orderID uint64) uint64 {
	t.Helper()
	detail, err := f.orders.GetOrder(context.Background(), &orderdto.GetOrderReq{
		ProjectID: f.projectID, OrderID: orderID,
	})
	if err != nil || detail.Head.UserID == nil {
		t.Fatalf("读订单 user_id 失败: %v", err)
	}
	return *detail.Head.UserID
}

func TestCartCheckoutFreeShippingChangesOrderShipping(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, variantID := f.addProduct(t, "免运费商品", 100, 20)

	f.setShippingPolicy(t, 800, 0)

	member := membershipservice.NewService(f.db, f.projects, f.users)
	f.cart = cartservice.NewService(f.orders, f.products, offlineGateway{}, cartTestSecret, f.projects, f.db, nil, f.projects)

	guestSnap := f.addToCart(t, variantID, 1, "")
	guestReq := f.checkoutReq(guestSnap.Cookie)
	guestReq.RequestID = "req-ship-guest"
	guestRes, err := f.cart.Checkout(ctx, guestReq)
	if err != nil {
		t.Fatalf("访客结算失败: %v", err)
	}
	if got := f.shippingTotalOfOrder(t, guestRes.OrderID); got != 800 {
		t.Fatalf("非会员应照收 800 分运费，实际 %d", got)
	}
	memberID := f.orderUserID(t, guestRes.OrderID)

	// 工程尚无默认等级，真实会员读口失败仍应能按基准运费下单。
	fallbackReq := f.checkoutReq(f.addToCart(t, variantID, 1, "").Cookie)
	fallbackReq.RequestID, fallbackReq.UserID = "req-ship-fallback", &memberID
	fallbackRes, err := f.cart.Checkout(ctx, fallbackReq)
	if err != nil {
		t.Fatalf("会员查询失败不应拒单: %v", err)
	}
	if got := f.shippingTotalOfOrder(t, fallbackRes.OrderID); got != 800 {
		t.Fatalf("会员查询失败应按基准运费 800 分落单，实际 %d", got)
	}

	if _, err := member.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: f.projectID, Name: "普通会员", IsDefault: true}); err != nil {
		t.Fatalf("创建默认等级失败: %v", err)
	}
	tier, err := member.CreateTier(ctx, &membershipdto.CreateTierReq{
		ProjectID: f.projectID, Name: "黄金会员", ThresholdAmount: 10000,
		Entitlements: []membershipdto.EntitlementReq{{Kind: membershipenums.KindFreeShipping, ValueInt: 1}},
	})
	if err != nil {
		t.Fatalf("创建免运费等级失败: %v", err)
	}
	if _, err := member.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: f.projectID, UserID: memberID, TierID: tier.ID}); err != nil {
		t.Fatalf("指定免运费会员失败: %v", err)
	}

	memberSnap := f.addToCart(t, variantID, 1, "")
	memberReq := f.checkoutReq(memberSnap.Cookie)
	memberReq.RequestID = "req-ship-member"
	memberReq.UserID = &memberID
	memberRes, err := f.cart.Checkout(ctx, memberReq)
	if err != nil {
		t.Fatalf("会员结算失败: %v", err)
	}
	if got := f.shippingTotalOfOrder(t, memberRes.OrderID); got != 0 {
		t.Fatalf("会员免运费后运费应为 0，实际 %d", got)
	}
	if got := f.subtotalOfOrder(t, memberRes.OrderID); got != 10000 {
		t.Fatalf("商品小计不应被会员权益改动，实际 %d", got)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: memberRes.OrderID})
	if err != nil {
		t.Fatalf("读订单失败: %v", err)
	}
	if detail.Head.Total != 10000 {
		t.Fatalf("免运费后总额应等于小计 10000，实际 %d", detail.Head.Total)
	}

	// 同一会员改为收取运费、减免 15%。新单按新权益结算，已下单金额保持原值。
	if _, err := member.SaveEntitlements(ctx, &membershipdto.SaveEntitlementsReq{
		ProjectID: f.projectID, TierID: tier.ID,
		Items: []membershipdto.EntitlementReq{
			{Kind: membershipenums.KindFreeShipping, ValueInt: 0},
			{Kind: membershipenums.KindDiscount, ValueInt: 15},
		},
	}); err != nil {
		t.Fatalf("替换会员权益失败 %v", err)
	}
	nextReq := f.checkoutReq(f.addToCart(t, variantID, 1, "").Cookie)
	nextReq.RequestID, nextReq.UserID = "req-ship-discount", &memberID
	next, err := f.cart.Checkout(ctx, nextReq)
	if err != nil {
		t.Fatalf("变更权益后结算失败 %v", err)
	}
	for _, want := range []struct {
		id                        uint64
		shipping, discount, total int64
	}{
		{memberRes.OrderID, 0, 0, 10000},
		{next.OrderID, 800, 1500, 9300},
	} {
		got, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: want.id})
		if err != nil {
			t.Fatalf("复核订单 %d 失败 %v", want.id, err)
		}
		h := got.Head
		if h.ShippingTotal != want.shipping || h.MembershipDiscountTotal != want.discount || h.Total != want.total {
			t.Fatalf("订单 %d 运费、会员折扣、总额为 %d、%d、%d，预期 %d、%d、%d", want.id,
				h.ShippingTotal, h.MembershipDiscountTotal, h.Total, want.shipping, want.discount, want.total)
		}
	}
}

func TestCartCheckoutThresholdFreeShipping(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, variantID := f.addProduct(t, "满额免运费商品", 100, 20)

	f.setShippingPolicy(t, 800, 10000)
	snap := f.addToCart(t, variantID, 1, "")
	req := f.checkoutReq(snap.Cookie)
	req.RequestID = "req-threshold-hit"
	res, err := f.cart.Checkout(ctx, req)
	if err != nil {
		t.Fatalf("结算失败: %v", err)
	}
	if got := f.shippingTotalOfOrder(t, res.OrderID); got != 0 {
		t.Fatalf("小计 10000 达门槛 10000 应免运费，实际 %d", got)
	}

	f.setShippingPolicy(t, 800, 20000)
	snap = f.addToCart(t, variantID, 1, "")
	req = f.checkoutReq(snap.Cookie)
	req.RequestID = "req-threshold-miss"
	res, err = f.cart.Checkout(ctx, req)
	if err != nil {
		t.Fatalf("结算失败: %v", err)
	}
	if got := f.shippingTotalOfOrder(t, res.OrderID); got != 800 {
		t.Fatalf("小计 10000 未达门槛 20000 应照收 800，实际 %d", got)
	}
}

func TestCartCheckoutWithoutShippingPolicy(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, variantID := f.addProduct(t, "无运费商品", 100, 20)
	f.setShippingPolicy(t, 0, 0)

	snap := f.addToCart(t, variantID, 1, "")
	req := f.checkoutReq(snap.Cookie)
	req.RequestID = "req-no-shipping"
	res, err := f.cart.Checkout(ctx, req)
	if err != nil {
		t.Fatalf("结算失败: %v", err)
	}
	if got := f.shippingTotalOfOrder(t, res.OrderID); got != 0 {
		t.Fatalf("未配置运费时应为 0，实际 %d", got)
	}
	if got := f.subtotalOfOrder(t, res.OrderID); got != 10000 {
		t.Fatalf("商品小计应为 10000，实际 %d", got)
	}
}
