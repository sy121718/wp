package feature

import (
	"context"
	"strings"
	"testing"

	cartenums "go_wp/internal/module/cart/enums"
	cartservice "go_wp/internal/module/cart/service"
	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	paymentcontract "go_wp/internal/module/payment/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

type previewGateway struct{ calls int }

func (g *previewGateway) Initiate(ctx context.Context, req *paymentcontract.InitiateReq) (*paymentcontract.PaymentAction, error) {
	g.calls++
	return offlineGateway{}.Initiate(ctx, req)
}

func previewCounts(t *testing.T, f *cartFixture) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, table := range []string{"orders", "users", "coupon_redemptions", "cart_snapshots", "cart_recovery_runs"} {
		var n int64
		if err := f.db.Table(table).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		out[table] = n
	}
	return out
}

func TestCheckoutPreviewIsReadOnlyAndMatchesCheckoutPG(t *testing.T) {
	gateway := &previewGateway{}
	f := newCartFixtureWithGateway(t, gateway)
	ctx := context.Background()
	_, variant := f.addProduct(t, "只读核价", 30, 10)
	f.setShippingPolicy(t, 800, 10000)
	coupons := seedCoupon(t, f, "PRIVATE-AUTO-CODE", ordermodel.CouponTypePercent, 10)
	coupon, err := coupons.GetByCode(ctx, f.projectID, "PRIVATE-AUTO-CODE")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(coupon).Update("auto_apply", true).Error; err != nil {
		t.Fatal(err)
	}
	snap := f.addToCart(t, variant, 2, "")
	req := f.checkoutReq(snap.Cookie)
	req.CheckoutActorKey = "verified-preview-visitor"
	before := previewCounts(t, f)
	for range 2 {
		quote, err := f.cart.CheckoutQuote(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if quote.Subtotal != 6000 || quote.CouponDiscount != 600 || quote.EligibleSubtotal != 6000 || quote.ShippingTotal != 800 || quote.Total != 6200 || quote.CouponName != "测试券" || quote.QuoteToken == "" {
			t.Fatalf("试算金额错误: %+v", quote)
		}
		raw, err := json.Marshal(quote)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"PRIVATE-AUTO-CODE", "couponBasis", "ruleBasis", "skuLines", "lines", "paymentToken"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("访客试算暴露内部依据 %s: %s", secret, raw)
			}
		}
		req.QuoteToken = quote.QuoteToken
	}
	for table, n := range previewCounts(t, f) {
		if n != before[table] {
			t.Fatalf("试算写入 %s: %d -> %d", table, before[table], n)
		}
	}
	if f.reservedOf(t, variant) != 0 || f.stockOf(t, variant) != 10 || len(f.mail.calls) != 0 || gateway.calls != 0 {
		t.Fatal("试算改变库存、预占或发出邮件")
	}
	got, err := coupons.GetByCode(ctx, f.projectID, "PRIVATE-AUTO-CODE")
	if err != nil || got.UsedCount != 0 {
		t.Fatalf("试算核销券: %+v %v", got, err)
	}
	created, err := f.cart.Checkout(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.OrderID})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Head.Total != 6200 || detail.Head.DiscountTotal != 600 {
		t.Fatalf("结算与试算不一致: %+v", detail.Head)
	}
	if _, err := f.cart.CheckoutQuote(ctx, req); facing.KeyOf(err) != cartenums.ErrQuoteExisting {
		t.Fatalf("已建订单不能显示零元试算: %v", err)
	}
	if replay, err := f.cart.Checkout(ctx, req); err != nil || replay.OrderID != created.OrderID {
		t.Fatalf("已建订单须可原请求恢复: %+v %v", replay, err)
	}
}

func TestCheckoutPreviewRejectsChangedPriceAndIdentityPG(t *testing.T) {
	f := newCartFixture(t)
	productID, variant := f.addProduct(t, "报价确认", 30, 10)
	f.setShippingPolicy(t, 800, 10000)
	snap := f.addToCart(t, variant, 1, "")
	req := f.checkoutReq(snap.Cookie)
	req.CheckoutActorKey = "verified-preview-visitor"
	for _, kind := range []string{"visitor", "site", "tamper", "price", "shipping"} {
		t.Run(kind, func(t *testing.T) {
			quote, err := f.cart.CheckoutQuote(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			input := *req
			input.QuoteToken = quote.QuoteToken
			ctx := t.Context()
			switch kind {
			case "visitor":
				input.CheckoutActorKey = "another-visitor"
			case "site":
				ctx = cartservice.WithSiteScope(ctx, "00000000-0000-4000-8000-000000000099", "other.example.test")
			case "tamper":
				input.QuoteToken += "x"
			case "price":
				if err := f.products.SavePurchaseRule(ctx, &productdto.PurchaseRuleSaveReq{ProjectID: f.projectID, ProductID: productID, MinimumQuantity: 1, Kind: "fixed", Tiers: []productdto.PurchaseTierReq{{MinimumQuantity: 1, Price: "40.00"}}}); err != nil {
					t.Fatal(err)
				}
			case "shipping":
				f.setShippingPolicy(t, 1000, 10000)
			}
			_, err = f.cart.Checkout(ctx, &input)
			if kind == "site" && err != nil {
				return
			} // 本站未发布商品的守卫也须在任何写入前拒绝。
			if facing.KeyOf(err) != cartenums.ErrQuoteChanged {
				t.Fatalf("旧试算必须冲突: %v", err)
			}
		})
	}
	if counts := previewCounts(t, f); counts["orders"] != 0 || counts["users"] != 0 || counts["coupon_redemptions"] != 0 || f.reservedOf(t, variant) != 0 {
		t.Fatalf("核价冲突留下副作用: %+v", counts)
	}
}
