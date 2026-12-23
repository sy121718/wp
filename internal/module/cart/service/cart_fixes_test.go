package cartservice

import (
	"context"
	"testing"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/sitehttps"
)

type stubOrderQuote struct {
	ordercontract.OrderService
	lastQuoteReq *ordercontract.DiscountQuoteReq
	quoteResp    *ordercontract.DiscountQuoteResp
	couponResp   *orderdto.CouponValidateResp
	createdOrder *ordercontract.CreateOrderReq
}

func (s *stubOrderQuote) QuoteDiscountRules(_ context.Context, req *ordercontract.DiscountQuoteReq) (*ordercontract.DiscountQuoteResp, error) {
	s.lastQuoteReq = req
	return s.quoteResp, nil
}

func (s *stubOrderQuote) ValidateCoupon(_ context.Context, _ *orderdto.CouponValidateReq) (*orderdto.CouponValidateResp, error) {
	return s.couponResp, nil
}

func (s *stubOrderQuote) CreateOrder(_ context.Context, req *ordercontract.CreateOrderReq) (*orderdto.CreateOrderResp, error) {
	s.createdOrder = req
	return &orderdto.CreateOrderResp{ID: 1, OrderNo: "ORD-1", Status: "pending", Total: 0}, nil
}

func (s *stubOrderQuote) PayOrder(_ context.Context, _ *ordercontract.PayOrderReq) (*orderdto.PayOrderResp, error) {
	return &orderdto.PayOrderResp{ID: 1, OrderNo: "ORD-1", Status: "paid"}, nil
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
		Total: 2000,
		Items: []*cartdto.CartItem{
			{VariantID: "v-ok", Quantity: 2, Missing: false},
			{VariantID: "v-miss", Quantity: 1, Missing: true},
		},
	}
	svc.fillRuleDiscount(context.Background(), "p-1", nil, cartPayload{}, res)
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

func TestSaveCartSettingsValidationAndFormParsing(t *testing.T) {
	ms := &stubModuleSettings{}
	svc := &Service{moduleSettings: ms}
	ctx := context.Background()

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

func TestCheckoutFreeShippingUsesPostDiscountSubtotal(t *testing.T) {
	codec := cookieCodec{secret: []byte("secret-key")}
	cookie, err := codec.encode(cartPayload{V: cartCookieVersion, I: []cartPayloadLine{{VariantID: "v-1", Quantity: 1}}})
	if err != nil {
		t.Fatalf("encode cookie: %v", err)
	}
	orders := &stubOrderQuote{
		quoteResp:  &ordercontract.DiscountQuoteResp{Amount: 3000},
		couponResp: &orderdto.CouponValidateResp{Usable: true, DiscountAmount: 1000},
	}
	product := &stubShippingProduct{snaps: []*productcontract.VariantSnapshot{
		{VariantID: "v-1", ProjectID: "p-1", Price: 10000, Enabled: true, Published: true},
	}}
	svc := &Service{
		codec:          codec,
		orders:         orders,
		product:        product,
		shippingPolicy: &stubShippingPolicy{policy: shippingPolicyOf(800, 8000)},
	}
	// 原价 10000 >= 8000，但减规则折扣 3000 与券 1000 后净额 6000 < 8000，应收取运费 800。
	if _, err := svc.Checkout(context.Background(), &cartdto.CartCheckoutReq{
		ProjectID: "p-1", Cookie: cookie, Email: "a@b.com", Name: "张三", Phone: "13800138000",
		CouponCode: "SAVE10", RequestID: "req-1",
		Shipping: ordercontract.OrderAddress{Address: "测试地址"},
	}); err != nil {
		t.Fatalf("Checkout failed: %v", err)
	}
	if orders.createdOrder == nil || orders.createdOrder.ShippingTotal != 800 {
		t.Fatalf("折后净额 6000 未达免邮门槛 8000，应收运费 800，实际 %+v", orders.createdOrder)
	}
}
