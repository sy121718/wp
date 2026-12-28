package cartservice

import (
	"context"
	"testing"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	ordercontract "go_wp/internal/module/order/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/sitehttps"
)

type stubOrderQuote struct {
	ordercontract.OrderService
	lastQuoteReq  *ordercontract.DiscountQuoteReq
	quoteResp     *ordercontract.DiscountQuoteResp
	couponResp    *ordercontract.CouponValidateResp
	createdOrder  *ordercontract.CreateOrderReq
	checkoutQuote *ordercontract.CheckoutQuote
}

func (s *stubOrderQuote) QuoteDiscountRules(_ context.Context, req *ordercontract.DiscountQuoteReq) (*ordercontract.DiscountQuoteResp, error) {
	s.lastQuoteReq = req
	return s.quoteResp, nil
}

func (s *stubOrderQuote) ValidateCoupon(_ context.Context, _ *ordercontract.CouponValidateReq) (*ordercontract.CouponValidateResp, error) {
	return s.couponResp, nil
}

func (s *stubOrderQuote) CreateOrder(_ context.Context, req *ordercontract.CreateOrderReq) (*ordercontract.CreateOrderResp, error) {
	s.createdOrder = req
	return &ordercontract.CreateOrderResp{ID: 1, OrderNo: "ORD-1", Status: "pending", Total: 0}, nil
}

func (s *stubOrderQuote) PayOrder(_ context.Context, _ *ordercontract.PayOrderReq) (*ordercontract.PayOrderResp, error) {
	return &ordercontract.PayOrderResp{ID: 1, OrderNo: "ORD-1", Status: "paid"}, nil
}

type stubModuleSettings struct {
	saved json.RawMessage
}

func (s *stubModuleSettings) GetModuleSettings(_ context.Context, _, _ string) (json.RawMessage, error) {
	return s.saved, nil
}

func (s *stubModuleSettings) SaveModuleSettings(_ context.Context, _, _ string, data json.RawMessage) error {
	s.saved = data
	return nil
}

type stubSiteReader struct {
	projectcontract.SiteReader
	site *projectcontract.SiteResp
}

func (s *stubSiteReader) GetSite(_ context.Context, _, _ string) (*projectcontract.SiteResp, error) {
	return s.site, nil
}

func TestFillRuleDiscountSkipsMissingItems(t *testing.T) {
	orders := &stubOrderQuote{quoteResp: &ordercontract.DiscountQuoteResp{Amount: 500, FreeShipping: false}}
	svc := &Service{orders: orders}
	res := &cartdto.CartSnapshot{
		Total:       2000,
		PricedLines: &productcontract.PurchaseQuote{Subtotal: 2000, Lines: []*productcontract.PurchaseLineQuote{{PriceValid: true, Quantity: 2, UnitPrice: 1000, LineTotal: 2000, Variant: &productcontract.VariantSnapshot{VariantID: "v-ok"}}}},
		Items: []*cartdto.CartItem{
			{VariantID: "v-ok", Quantity: 2, PriceValid: true},
			{VariantID: "v-miss", Quantity: 1, PriceValid: false},
		},
	}
	svc.fillRuleDiscount(context.Background(), "p-1", nil, false, res)
	if orders.lastQuoteReq == nil || len(orders.lastQuoteReq.Items) != 1 || orders.lastQuoteReq.Items[0].VariantID != "v-ok" {
		t.Fatalf("应过滤 Missing 商品行，实际传入: %+v", orders.lastQuoteReq)
	}
	if res.PayableTotal != 1500 {
		t.Fatalf("PayableTotal 应为 1500，实际 %d", res.PayableTotal)
	}
}

func TestResolveSiteOriginPriority(t *testing.T) {
	sitehttps.ResetForTest()
	t.Setenv("WP_SITE_BASE_URL", "https://fallback.example.com/")
	reader := &stubSiteReader{site: &projectcontract.SiteResp{PrimaryDomain: "site-b.example.com"}}
	svc := &Service{siteDomain: func(ctx context.Context, projectID, siteID string) (string, error) {
		site, err := reader.GetSite(ctx, projectID, siteID)
		if err != nil || site == nil {
			return "", err
		}
		return site.PrimaryDomain, nil
	}}

	// 1. 优先请求上下文中的站点域名。
	ctx := WithSiteScope(context.Background(), "s-1", "REQ.Example.COM")
	if got := svc.resolveSiteOrigin(ctx, "p-1", "s-1"); got != "http://req.example.com" {
		t.Fatalf("应优先使用请求站点域名，实际 %q", got)
	}
	// 2. 无请求站点域名时走 SiteReader 查站点主域名。
	if got := svc.resolveSiteOrigin(context.Background(), "p-1", "s-2"); got != "http://site-b.example.com" {
		t.Fatalf("应使用 SiteReader 主域名，实际 %q", got)
	}
	// 3. 均无时回落 WP_SITE_BASE_URL。
	svcNoSite := &Service{}
	if got := svcNoSite.resolveSiteOrigin(context.Background(), "p-1", ""); got != "https://fallback.example.com" {
		t.Fatalf("应回落 WP_SITE_BASE_URL，实际 %q", got)
	}
}

type recoveryTestFeatures struct{ projectcontract.FeatureReader }

func (recoveryTestFeatures) Features(project, site string) projectcontract.FeatureSet {
	return projectcontract.FeatureRecovery
}
func TestSaveCartSettingsValidationAndFormParsing(t *testing.T) {
	ms := &stubModuleSettings{}
	svc := &Service{moduleSettings: ms}
	ctx := context.Background()
	if err := svc.SaveCartSettingsFromForm(ctx, &cartdto.CartSettingsFormReq{ProjectID: "p-1", AbandonAfterMinutes: "60", RecoveryCouponExpireDays: "7"}, "1", "admin"); err == nil || err.Error() != cartenums.ErrRecoveryOff {
		t.Fatalf("关闭弃购功能仍可写入 %v", err)
	}
	svc.features = recoveryTestFeatures{}
	// 非法券面额和有效期不得吞错。
	if err := svc.SaveCartSettingsFromForm(ctx, &cartdto.CartSettingsFormReq{
		ProjectID: "p-1", AbandonAfterMinutes: "60", RecoveryCouponAmount: "abc", RecoveryCouponExpireDays: "7",
	}, "1", "admin"); err == nil || err.Error() != cartenums.ErrInvalidParam {
		t.Fatalf("非法券面额应返回 ErrInvalidParam，实际 %v", err)
	}
	if err := svc.SaveCartSettingsFromForm(ctx, &cartdto.CartSettingsFormReq{
		ProjectID: "p-1", AbandonAfterMinutes: "60", RecoveryCouponAmount: "10", RecoveryCouponExpireDays: "xyz",
	}, "1", "admin"); err == nil || err.Error() != cartenums.ErrInvalidParam {
		t.Fatalf("非法有效期应返回 ErrInvalidParam，实际 %v", err)
	}
	// 百分比 > 100 应拒绝。
	if err := svc.SaveCartSettingsFromForm(ctx, &cartdto.CartSettingsFormReq{
		ProjectID: "p-1", AbandonAfterMinutes: "60", RecoveryCouponEnabled: "1",
		RecoveryCouponType: "percent", RecoveryCouponAmount: "101", RecoveryCouponExpireDays: "7",
	}, "1", "admin"); err == nil || err.Error() != cartenums.ErrInvalidParam {
		t.Fatalf("百分比超过 100 应返回 ErrInvalidParam，实际 %v", err)
	}
	// 开启召回券时券面额 <= 0 应拒绝。
	if err := svc.SaveCartSettingsFromForm(ctx, &cartdto.CartSettingsFormReq{
		ProjectID: "p-1", AbandonAfterMinutes: "60", RecoveryCouponEnabled: "1",
		RecoveryCouponType: "fixed", RecoveryCouponAmount: "0", RecoveryCouponExpireDays: "7",
	}, "1", "admin"); err == nil || err.Error() != cartenums.ErrInvalidParam {
		t.Fatalf("开启召回券且面额为 0 应返回 ErrInvalidParam，实际 %v", err)
	}
}

func TestCheckoutPassesAuthoritativeQuoteWithoutRepricing(t *testing.T) {
	codec := cookieCodec{secret: []byte("secret-key")}
	cookie, err := codec.encode(cartPayload{I: []cartPayloadLine{{VariantID: "v-1", Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	orders := &stubOrderQuote{checkoutQuote: &ordercontract.CheckoutQuote{Subtotal: 10000, CouponDiscount: 1000, RulesDiscount: 3000, ShippingTotal: 800, Total: 6800}}
	svc := &Service{codec: codec, orders: orders}
	if _, err = svc.Checkout(t.Context(), &cartdto.CartCheckoutReq{ProjectID: "p-1", Cookie: cookie, Email: "a@b.com", Name: "张三", Phone: "13800138000", CouponCode: "SAVE10", RequestID: "req-1", Shipping: ordercontract.OrderAddress{Address: "测试地址"}}); err != nil {
		t.Fatal(err)
	}
	if orders.createdOrder == nil || orders.createdOrder.ExpectedCheckout != orders.checkoutQuote || orders.createdOrder.ShippingTotal != 0 {
		t.Fatalf("必须交付订单权威报价，cart不补算运费: %+v", orders.createdOrder)
	}
}

func (s *stubOrderQuote) QuoteCheckout(_ context.Context, _ *ordercontract.CreateOrderReq) (*ordercontract.CheckoutQuote, error) {
	return s.checkoutQuote, nil
}

func (s *stubOrderQuote) QuoteCartPricing(_ context.Context, req *ordercontract.CartPricingReq) (*ordercontract.CartPricingResp, error) {
	s.lastQuoteReq = &ordercontract.DiscountQuoteReq{ProjectID: req.ProjectID, UserID: req.UserID, Items: req.Items, PurchaseQuote: req.PurchaseQuote}
	total := req.PurchaseQuote.Subtotal
	out := &ordercontract.CartPricingResp{Total: total}
	if s.quoteResp != nil {
		out.RulesDiscount = s.quoteResp.Amount
		out.FreeShipping = s.quoteResp.FreeShipping
		out.Total = max(int64(0), total-s.quoteResp.Amount)
	}
	return out, nil
}
