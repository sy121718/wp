package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	cartservice "go_wp/internal/module/cart/service"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
	"testing"
)

type mutateCheckoutQuote struct {
	ordercontract.OrderService
	mutate func()
}

func (s *mutateCheckoutQuote) QuoteCheckout(ctx context.Context, req *ordercontract.CreateOrderReq) (*ordercontract.CheckoutQuote, error) {
	quoted, err := s.OrderService.QuoteCheckout(ctx, req)
	if err == nil && s.mutate != nil {
		action := s.mutate
		s.mutate = nil
		action()
	}
	return quoted, err
}

func TestCheckoutPriceAndPolicyChangesConflictWithoutSideEffectsPG(t *testing.T) {
	for _, kind := range []string{"price_down", "price_up", "shipping_policy", "same_price_new_sku"} {
		t.Run(kind, func(t *testing.T) {
			f := newCartFixture(t)
			if f == nil {
				return
			}
			ctx := t.Context()
			price := 100.0
			if kind == "price_up" {
				price = 90
			}
			productID, variantID := f.addProduct(t, "报价一致性", price, 10)
			f.setShippingPolicy(t, 800, 10000)
			snap := f.addToCart(t, variantID, 1, "")
			port := &mutateCheckoutQuote{OrderService: f.orders, mutate: func() {
				switch kind {
				case "price_down", "price_up":
					value := "90.00"
					if kind == "price_up" {
						value = "100.00"
					}
					if err := f.products.SavePurchaseRule(ctx, &productdto.PurchaseRuleSaveReq{ProjectID: f.projectID, ProductID: productID, MinimumQuantity: 1, Kind: "fixed", Tiers: []productdto.PurchaseTierReq{{MinimumQuantity: 1, Price: value}}}); err != nil {
						t.Fatal(err)
					}
				case "shipping_policy":
					f.setShippingPolicy(t, 1000, 20000)
				case "same_price_new_sku":
					_, other := f.addProduct(t, "替代库存", 100, 10)
					_ = other
					if _, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: variantID, SKULines: []productdto.SKULineReq{{SKUCode: "SKU-替代库存", Qty: 1}}}); err != nil {
						t.Fatal(err)
					}
				}
			}}
			f.cart = cartservice.NewService(port, f.products, offlineGateway{}, cartTestSecret, f.projects, f.db, nil, f.projects)
			req := f.checkoutReq(snap.Cookie)
			req.CheckoutActorKey = "same-verified-visitor"
			if _, err := f.cart.Checkout(ctx, req); facing.KeyOf(err) != orderenums.ErrPurchaseChanged {
				t.Fatalf("报价漂移必须409: %v", err)
			}
			var orders, redemptions int64
			if err := f.db.Table("orders").Where("project_id=?", f.projectID).Count(&orders).Error; err != nil {
				t.Fatal(err)
			}
			if err := f.db.Table("coupon_redemptions").Where("project_id=?", f.projectID).Count(&redemptions).Error; err != nil {
				t.Fatal(err)
			}
			if orders != 0 || redemptions != 0 || f.reservedOf(t, variantID) != 0 {
				t.Fatalf("冲突不能留下订单/核销/预占: orders=%d redemptions=%d", orders, redemptions)
			}
			created, err := f.cart.Checkout(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.OrderID})
			if err != nil {
				t.Fatal(err)
			}
			if detail.Head.Total != detail.Head.Subtotal-detail.Head.DiscountAmount+detail.Head.ShippingTotal {
				t.Fatal("订单总额不守恒")
			}
			if kind == "price_down" && (detail.Head.Subtotal != 9000 || detail.Head.ShippingTotal != 800) {
				t.Fatalf("9000分应收800运费: %+v", detail.Head)
			}
			if kind == "price_up" && (detail.Head.Subtotal != 10000 || detail.Head.ShippingTotal != 0) {
				t.Fatalf("10000分应免运费: %+v", detail.Head)
			}
			replay, err := f.cart.Checkout(ctx, req)
			if err != nil || replay.OrderID != created.OrderID {
				t.Fatalf("同一请求应恢复原单，不重读当前会员: %+v %v", replay, err)
			}
			stranger := *req
			stranger.CheckoutActorKey = "another-visitor"
			if _, err = f.cart.Checkout(ctx, &stranger); facing.KeyOf(err) != orderenums.ErrPurchaseChanged {
				t.Fatalf("不能跨访客重放: %v", err)
			}
			otherEmail := *req
			otherEmail.Email = "other@example.test"
			if _, err = f.cart.Checkout(ctx, &otherEmail); facing.KeyOf(err) != orderenums.ErrPurchaseChanged {
				t.Fatalf("不能跨收件客户重放: %v", err)
			}
			cross := cartservice.WithSiteScope(ctx, uuid.NewString(), "other.example.test")
			if _, err = f.cart.Checkout(cross, req); facing.KeyOf(err) != orderenums.ErrPurchaseChanged {
				t.Fatalf("不能跨站重放: %v", err)
			}
		})
	}
}

type failedShippingProject struct {
	*projectservice.Service
	failure error
}

func (s failedShippingProject) ShippingPolicyOf(context.Context, string) (projectcontract.ShippingPolicy, error) {
	return projectcontract.ShippingPolicy{}, s.failure
}
func TestCheckoutPolicyAndCouponReadFailuresStopBeforeCreatePG(t *testing.T) {
	for _, kind := range []string{"shipping", "coupon"} {
		t.Run(kind, func(t *testing.T) {
			f := newCartFixture(t)
			if f == nil {
				return
			}
			ctx := t.Context()
			_, variantID := f.addProduct(t, "读取失败", 100, 10)
			snap := f.addToCart(t, variantID, 1, "")
			failure := errors.New("运费策略读取失败")
			if kind == "shipping" {
				f.orders = orderservice.NewService(orderservice.ServiceDeps{DB: f.db, Product: f.products, Inventory: f.inventory, Projects: failedShippingProject{Service: f.projects, failure: failure}, Guest: f.users})
				f.cart = cartservice.NewService(f.orders, f.products, offlineGateway{}, cartTestSecret, f.projects, f.db, nil, f.projects)
			} else {
				// 仅隔离测试库制造存储读取失败，业务服务不能把它当作无券继续建单。
				if err := f.db.Exec("ALTER TABLE coupons RENAME TO coupons_read_failure").Error; err != nil {
					t.Fatal(err)
				}
			}
			req := f.checkoutReq(snap.Cookie)
			if kind == "coupon" {
				req.CouponCode = "READ-FAIL"
			}
			_, err := f.cart.Checkout(ctx, req)
			if err == nil || kind == "shipping" && !errors.Is(err, failure) {
				t.Fatalf("读取失败必须传播: %v", err)
			}
			var count int64
			if err := f.db.Table("orders").Where("project_id=?", f.projectID).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if count != 0 || f.reservedOf(t, variantID) != 0 {
				t.Fatal("读取失败留下订单或预占")
			}
		})
	}
}
