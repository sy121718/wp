package feature

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/google/uuid"

	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	orderdto "go_wp/internal/module/order/dto"
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/public/test/support"
)

func runRecentBrowser(t *testing.T, origin string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "python3", "testdata/recent_browser.py", origin).CombinedOutput(); err != nil {
		t.Fatalf("最近浏览验收失败 %v\n%s", err, out)
	}
}

func TestRecentProductsAndShippingProgressPG(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	f := newCartFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, b := cartBrowserProducts(t, f, "候选商品A", "候选商品B")
	site := support.ActivateBrowserSite(t, f.db, f.projectID, "recent.example.test")
	ctx := cartservice.WithSiteScope(t.Context(), site, "recent.example.test")
	f.setShippingPolicy(t, 500, 2400)
	publishBrowserProducts(t, f, site, a.id, b.id)
	owner := usercontract.SavedOwner{ProjectID: f.projectID, SiteID: site, GuestKey: uuid.NewString()}
	req := &cartdto.RecentReq{ProjectID: f.projectID, VariantIDs: []string{a.blue}, Consent: true}
	if _, err := f.cart.Recent(ctx, owner, req); err == nil {
		t.Fatal("未启用时不得记录")
	}
	support.EnableFeatures(t, f.db, f.projectID, site, projectcontract.FeatureRecentlyViewed|projectcontract.FeatureShippingProgress)
	check(f.projects.ReloadFeatures(ctx))
	req.Consent = false
	if _, err := f.cart.Recent(ctx, owner, req); err == nil {
		t.Fatal("未经同意不得记录")
	}
	req.Consent = true
	first, err := f.cart.Recent(ctx, owner, req)
	check(err)
	if len(first.Items) != 1 || first.Items[0].Name != "候选商品A" || first.Items[0].Path != "/products/browser-0" {
		t.Fatalf("首项异常 %+v", first)
	}
	req.History, req.Consent, req.VariantIDs = first.History, false, []string{b.blue}
	second, err := f.cart.Recent(ctx, owner, req)
	check(err)
	if len(second.Items) != 2 || second.Items[0].Name != "候选商品B" {
		t.Fatalf("重排异常 %+v", second)
	}
	req.History, req.VariantIDs = second.History, []string{a.red, a.blue}
	third, err := f.cart.Recent(ctx, owner, req)
	check(err)
	if len(third.Items) != 2 || third.Items[0].Name != "候选商品A" {
		t.Fatalf("同商品其他规格应去重 %+v", third)
	}
	other := owner
	other.GuestKey = uuid.NewString()
	cross, err := f.cart.Recent(ctx, other, req)
	check(err)
	if cross.History != "" || len(cross.Items) != 0 {
		t.Fatal("访客不能沿用他人记录")
	}
	other = owner
	other.UserID = 12
	cross, err = f.cart.Recent(ctx, other, req)
	check(err)
	if cross.History != "" || len(cross.Items) != 0 {
		t.Fatal("登录后不能沿用匿名授权")
	}
	req.History, req.VariantIDs = third.History, nil
	check(f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: b.id, Status: "draft"}))
	hidden, err := f.cart.Recent(ctx, owner, req)
	check(err)
	if len(hidden.Items) != 1 || hidden.Items[0].Name != "候选商品A" {
		t.Fatal("下架后须移除")
	}
	added, err := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: a.blue, Quantity: 2})
	check(err)
	view := &cartdto.CartViewReq{ProjectID: f.projectID, Cookie: added.Cookie}
	ordinary, err := f.cart.View(ctx, view)
	check(err)
	if ordinary.ShippingProgress != nil {
		t.Fatal("未勾选组件不返回进度")
	}
	view.ShippingProgress = true
	met, err := f.cart.View(ctx, view)
	check(err)
	if p := met.ShippingProgress; p == nil || !p.Eligible || p.Net != 2468 || met.PayableTotal != ordinary.PayableTotal {
		t.Fatalf("免邮进度异常 %+v", p)
	}
	_, err = f.orders.CreateCoupon(ctx, &orderdto.CouponSaveReq{ProjectID: f.projectID, Code: "PROGRESS", Name: "免邮临界券", DiscountType: "fixed", DiscountValue: 100, MaxUses: 1, Status: 1})
	check(err)
	quoteReq := f.checkoutReq(added.Cookie)
	quoteReq.CouponCode = "PROGRESS"
	quoteReq.ShippingProgress = true
	q, err := f.cart.CheckoutQuote(ctx, quoteReq)
	check(err)
	if p := q.ShippingProgress; p == nil || p.Eligible || p.Net != 2368 || p.Remaining != 32 || q.ShippingTotal != 500 {
		t.Fatalf("结算用券破坏免邮条件，必须按真实净额显示 %+v 费用 %d", p, q.ShippingTotal)
	}
	check(f.db.Table("sites").Where("project_id=? AND id=?", f.projectID, site).Update("feature_mask", 0).Error)
	check(f.projects.ReloadFeatures(ctx))
	off, err := f.cart.View(ctx, view)
	check(err)
	if off.ShippingProgress != nil {
		t.Fatal("停用后旧页面不得显示进度")
	}
	if _, err := f.cart.Recent(ctx, owner, req); err == nil {
		t.Fatal("停用后旧页面不得更新记录")
	}
}
