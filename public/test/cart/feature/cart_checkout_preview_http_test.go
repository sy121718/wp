package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go_wp/internal/middleware/builtin"
	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	carthttp "go_wp/internal/module/cart/inbound/http"
	cartservice "go_wp/internal/module/cart/service"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/view"
	jet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type checkoutPreviewHTTP struct {
	cartcontract.CartService
	req   *cartdto.CartCheckoutReq
	scope cartservice.CartSiteScope
	err   error
}

func (s *checkoutPreviewHTTP) CheckoutQuote(ctx context.Context, req *cartdto.CartCheckoutReq) (*cartdto.CheckoutQuoteResp, error) {
	s.req, s.scope = req, cartservice.SiteScopeFromContext(ctx)
	return &cartdto.CheckoutQuoteResp{Currency: "CNY", Subtotal: 6000, Total: 5400, CouponDiscount: 600, CouponName: "<script>券名</script>", EligibleSubtotal: 6000, QuoteToken: "opaque-test-token", ExpiresAt: time.Now().Add(time.Minute)}, s.err
}

func TestCheckoutPreviewHTTPIsSafeFragmentAndKeepsSiteGuards(t *testing.T) {
	const project = "00000000-0000-4000-8000-000000000001"
	svc := &checkoutPreviewHTTP{}
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	mode := "retail"
	router.Use(func(c *web.Ctx) {
		jet.AttachScope(c)
		c.Set(builtin.SiteIDKey, "trusted-site")
		c.Set(builtin.SiteProjectIDKey, project)
		c.Set(builtin.SiteDomainKey, "trusted.example.test")
		c.Set(builtin.SiteSalesModeKey, mode)
		c.Set(usercontract.VisitorCSRFContextKey, "verified-visitor")
		c.Next()
	})
	g := router.Scene("cart").Group("/api/site/cart/ui")
	g.POST("/checkout/quote", carthttp.NewCartPublicHandle(svc).CheckoutQuote).Fragment("site/checkout_quote.html")
	if err := g.BindViews(); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"projectId": {project}, "requestId": {"preview-request"}, "email": {"buyer@example.test"}, "name": {"张三"}, "phone": {"123"}, "address": {"可信表单地址"}, "paymentToken": {"must-not-render"}, "quoteToken": {"old-quote"}}
	post := func(values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/site/cart/ui/checkout/quote", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: cartcontract.CartCookieName, Value: "signed-cart"})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	rec := post(form)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") || rec.Header().Get("X-UI-Action") != "" || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("只读试算必须是无cookie的HTML片段: %d %s", rec.Code, body)
	}
	for _, marker := range []string{"data-checkout-quote", `data-quote-total="5400"`, "opaque-test-token", "&lt;script&gt;券名&lt;/script&gt;"} {
		if !strings.Contains(body, marker) {
			t.Fatalf("缺少试算事实 %s: %s", marker, body)
		}
	}
	for _, forbidden := range []string{"data-cart-receipt", "data-cart-checkout-quote", "must-not-render", "<script>券名</script>", "<!DOCTYPE"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("试算片段混入%s: %s", forbidden, body)
		}
	}
	if svc.req == nil || svc.req.Cookie != "signed-cart" || svc.req.CheckoutActorKey != "verified-visitor" || svc.req.Shipping.Address != "可信表单地址" || svc.req.QuoteToken != "old-quote" || svc.scope.SiteID != "trusted-site" {
		t.Fatalf("必须沿正式表单构造与可信元数据: %+v %+v", svc.req, svc.scope)
	}
	form.Set("projectId", "00000000-0000-4000-8000-000000000099")
	svc.req = nil
	if rec := post(form); rec.Code != http.StatusForbidden || svc.req != nil {
		t.Fatalf("跨工程必须由原站点守卫拒绝: %d %s", rec.Code, rec.Body)
	}
	form.Set("projectId", project)
	mode = "showcase"
	if rec := post(form); rec.Code != http.StatusForbidden || svc.req != nil {
		t.Fatalf("展示站点不能试算: %d %s", rec.Code, rec.Body)
	}
	mode = "retail"
	svc.err = cartenums.Err(cartenums.ErrQuoteChanged)
	if rec := post(form); rec.Code != http.StatusConflict || rec.Header().Get("X-UI-Action") != "" || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("试算冲突须为409错误片段: %d %s", rec.Code, rec.Body)
	}
}
