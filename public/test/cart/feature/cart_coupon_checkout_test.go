package feature

import (
	"context"
	"strings"
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

func seedCoupon(t *testing.T, f *cartFixture, code, discountType string, value int64) *ordermodel.CouponModel {
	t.Helper()
	m := ordermodel.NewCouponModel(f.db)
	now := time.Now()
	if err := m.Create(context.Background(), &ordermodel.CouponEntity{
		ProjectID: f.projectID, Code: code, Name: "测试券",
		DiscountType: discountType, DiscountValue: value,
		Status: 1, CreateTime: now, UpdateTime: now,
	}); err != nil {
		t.Fatalf("建券失败: %v", err)
	}
	return m
}

func TestCartCheckoutAppliesCoupon(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	coupons := seedCoupon(t, f, "SAVE10", ordermodel.CouponTypePercent, 10)

	_, variantID := f.addProduct(t, "券商品", 30, 10)
	snap := f.addToCart(t, variantID, 2, "")

	req := f.checkoutReq(snap.Cookie)
	req.CouponCode = "save10"
	res, err := f.cart.Checkout(ctx, req)
	if err != nil {
		t.Fatalf("带券结算失败: %v", err)
	}
	if res.Paid || res.Action == nil {
		t.Fatalf("应返回待付动作（%s）", res.PaymentError)
	}

	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: res.OrderID})
	if err != nil {
		t.Fatalf("读订单失败: %v", err)
	}

	if detail.Head.DiscountTotal != 600 {
		t.Fatalf("券折扣应为 600 分，实际 %d（券没透传到建单？）", detail.Head.DiscountTotal)
	}
	if detail.Head.Total != 5400 {
		t.Fatalf("券后应付 5400 分，实际 %d", detail.Head.Total)
	}

	got, err := coupons.GetByCode(ctx, f.projectID, "SAVE10")
	if err != nil {
		t.Fatalf("读券失败: %v", err)
	}
	if got.UsedCount != 1 {
		t.Fatalf("券应被核销一次，实际 used_count=%d", got.UsedCount)
	}
}

func TestCartCheckoutRejectsUnknownCoupon(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, variantID := f.addProduct(t, "无券商品", 30, 10)
	snap := f.addToCart(t, variantID, 1, "")

	req := f.checkoutReq(snap.Cookie)
	req.CouponCode = "NOSUCHCODE"
	_, err := f.cart.Checkout(ctx, req)
	if err == nil {
		t.Fatal("未知券码应被拒绝")
	}
	if !strings.Contains(err.Error(), orderenums.ErrCouponNotFound) {
		t.Fatalf("原因应可区分（券不存在 = %s），实际 %v", orderenums.ErrCouponNotFound, err)
	}

	var count int64
	if cerr := f.db.Table("orders").Where("project_id = ?", f.projectID).Count(&count).Error; cerr != nil {
		t.Fatalf("统计订单失败: %v", cerr)
	}
	if count != 0 {
		t.Fatalf("券无效时不该落单，实际 %d 张订单", count)
	}
}
