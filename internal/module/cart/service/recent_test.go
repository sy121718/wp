package cartservice

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	cartdto "go_wp/internal/module/cart/dto"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
)

type recentFeatureScope struct {
	projectcontract.FeatureReader
	mask projectcontract.FeatureSet
}

func (s *recentFeatureScope) Features(_, _ string) projectcontract.FeatureSet {
	return s.mask
}

type recentProductSource struct {
	productcontract.PurchaseProductPort
	t     *testing.T
	owner usercontract.SavedOwner
	calls int
}

func (p *recentProductSource) QuotePurchaseLines(_ context.Context, scope productcontract.PurchaseScope, lines []productcontract.PurchaseLineReq) (*productcontract.PurchaseQuote, error) {
	p.calls++
	if scope.ProjectID != p.owner.ProjectID || scope.SiteID != p.owner.SiteID || !scope.PublishedOnly || !scope.CompareIndividually || !scope.AllowUnavailable || len(lines) > recentLimit+1 {
		p.t.Fatalf("最近浏览未按本站发布及可售范围批量核价 %+v", scope)
	}
	out := &productcontract.PurchaseQuote{}
	for _, line := range lines {
		id := line.VariantID
		v := &productcontract.VariantSnapshot{ProjectID: scope.ProjectID, ProductID: id, VariantID: id, Published: true, Enabled: true, ProductName: id}
		out.Lines = append(out.Lines, &productcontract.PurchaseLineQuote{Variant: v, ActivePath: "/p/" + id, Quantity: 1, UnitPrice: 100, State: "purchasable", PriceValid: true})
	}
	return out, nil
}

func TestRecentProductsBoundedAndScoped(t *testing.T) {
	owner := usercontract.SavedOwner{ProjectID: uuid.NewString(), SiteID: uuid.NewString(), GuestKey: uuid.NewString()}
	products := &recentProductSource{owner: owner, t: t}
	features := &recentFeatureScope{}
	s := &Service{product: products, features: features, codec: cookieCodec{secret: []byte("test secret")}}
	req := &cartdto.RecentReq{ProjectID: owner.ProjectID, Consent: true, VariantIDs: []string{uuid.NewString()}}
	if _, err := s.Recent(t.Context(), owner, req); err == nil || products.calls != 0 {
		t.Fatal("关闭时仍然核价或授权")
	}
	features.mask = projectcontract.FeatureRecentlyViewed
	req.Consent = false
	if _, err := s.Recent(t.Context(), owner, req); err == nil || products.calls != 0 {
		t.Fatal("未同意时仍然核价或授权")
	}
	var ids []string
	var expiry int64
	for i := 0; i < 10; i++ {
		req.Consent = i == 0
		id := uuid.NewString()
		ids = append(ids, id)
		req.VariantIDs = []string{id}
		out, err := s.Recent(t.Context(), owner, req)
		if err != nil || out.History == "" || products.calls != i+1 || len(out.Items) != min(i+1, 8) {
			t.Fatalf("第 %d 次浏览输出异常 %+v , err=%v，核价次数 %d", i, out, err, products.calls)
		}
		if i == 0 {
			expiry = out.ExpiresUnix
		}
		if out.ExpiresUnix != expiry || expiry <= time.Now().Unix() || expiry > time.Now().Add(2*time.Hour).Unix() {
			t.Fatalf("浏览不能延长固定授权期 %+v", out)
		}
		for j, item := range out.Items {
			if item.Name != ids[i-j] {
				t.Fatalf("最近浏览顺序异常 %+v", out.Items)
			}
		}
		req.History = out.History
	}
	crossSite := owner
	crossSite.SiteID = uuid.NewString()
	expired := strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10) + "," + ids[0]
	for _, tc := range []struct {
		owner   usercontract.SavedOwner
		history string
	}{
		{crossSite, req.History},
		{owner, req.History + "x"},
		{owner, expired + "." + s.codec.recentSignature(owner, expired)},
	} {
		req.History = tc.history
		out, err := s.Recent(t.Context(), tc.owner, req)
		if err != nil || out.History != "" || len(out.Items) != 0 || products.calls != 10 {
			t.Fatalf("失效授权不应访问商品或恢复记录 %+v err=%v", out, err)
		}
	}
}

func TestShippingProgressUsesQuotedShipping(t *testing.T) {
	if p := shippingProgress(1200, 500, 2000, 0); p == nil || !p.Eligible || p.Remaining != 0 {
		t.Fatalf("会员免邮不应提示继续凑单：%+v", p)
	}
	if p := shippingProgress(1999, 500, 2000, 500); p == nil || p.Eligible || p.Remaining != 1 {
		t.Fatalf("差额应按实际优惠后商品金额算至分：%+v", p)
	}
	for _, args := range [][4]int64{{0, 0, 2000, 0}, {0, 500, 0, 500}, {2000, 500, 2000, 500}, {-1, 500, 2000, 500}, {0, 500, 2000, -1}} {
		if p := shippingProgress(args[0], args[1], args[2], args[3]); p != nil {
			t.Fatalf("无门槛或报价不一致时不能承诺免邮 %v: %+v", args, p)
		}
	}
}
