package feature

import (
	"github.com/google/uuid"
	affiliatedto "go_wp/internal/module/affiliate/dto"
	affiliateservice "go_wp/internal/module/affiliate/service"
	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	funneldto "go_wp/internal/module/funnel/dto"
	funnelservice "go_wp/internal/module/funnel/service"
	loyaltydto "go_wp/internal/module/loyalty/dto"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	subscriptiondto "go_wp/internal/module/subscription/dto"
	subscriptionservice "go_wp/internal/module/subscription/service"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
	"gorm.io/gorm"
	"testing"
	"time"
)

// 跨域回归始终使用隔离数据库、正式购物车报价/下单及已激活站点，不触发外部商户调用。

func TestCartTaxQuotePaymentAndRefundConsistencyPG(t *testing.T) {
	for _, inclusive := range []bool{false, true} {
		f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), offlineGateway{})
		f.setShippingPolicy(t, 511, 0)
		prod, v := f.addProduct(t, "库存税价组合", 10.01, 25)
		site := f.publishCartProducts(t, "growth.example.test", prod)
		ctx := cartservice.WithSiteScope(t.Context(), site, "growth.example.test")
		check := func(e error) {
			t.Helper()
			if e != nil {
				t.Fatal(e)
			}
		}
		scope := orderdto.TaxScopeReq{ProjectID: f.projectID, SiteID: site}
		tax := orderdto.TaxRuleSaveReq{TaxScopeReq: scope, Name: "测试税率", Country: "CN", Province: "GD", Rate: "5", TaxShipping: true, PricesIncludeTax: inclusive, Enabled: true}
		check(f.orders.SaveTaxRule(ctx, &tax))
		rules, err := f.orders.TaxRules(ctx, &scope)
		check(err)
		tax.ID = rules.Rules[0].ID
		_, err = f.orders.CreateCoupon(ctx, &orderdto.CouponSaveReq{ProjectID: f.projectID, Code: "SMALL", Name: "组合券", DiscountType: "fixed", DiscountValue: 201, MaxUses: 1, Status: 1})
		check(err)
		snap, err := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: v, Quantity: 3})
		check(err)
		req := f.checkoutReq(snap.Cookie)
		req.CouponCode = "small"
		req.Shipping.Country = "CN"
		req.Shipping.Province = "GD"
		q, err := f.cart.CheckoutQuote(ctx, req)
		check(err)
		req.QuoteToken = q.QuoteToken
		tax.Rate = "10"
		check(f.orders.SaveTaxRule(ctx, &tax))
		if _, err = f.cart.Checkout(ctx, req); err == nil {
			t.Fatal("旧报价在改税后仍可落单")
		}
		if f.reservedOf(t, v) != 0 {
			t.Fatal("过期报价仍占库存")
		}
		q, err = f.cart.CheckoutQuote(ctx, req)
		check(err)
		req.QuoteToken = q.QuoteToken
		res, err := f.cart.Checkout(ctx, req)
		check(err)
		var row struct{ Subtotal, ShippingTotal, DiscountAmount, TaxTotal, Total, NetSubtotal int64 }
		check(f.db.Table("orders").Where("id=?", res.OrderID).Take(&row).Error)
		t.Logf("含税=%v 应付报价=%d 订单=%+v", inclusive, q.Total, row)
		want, taxWant, net := int64(3644), int64(331), int64(2802)
		if inclusive {
			want, taxWant, net = 3313, 301, 2547
		}
		if row.TaxTotal != taxWant || row.Total != want || q.Total != want || row.NetSubtotal != net || row.DiscountAmount != 201 {
			t.Fatal("分摊异常")
		}
		if inclusive {
			in := &ordercontract.PaymentSettlement{ProjectID: f.projectID, OrderNo: res.OrderNo, OrderID: res.OrderID, ChannelCode: "bacs", ProviderTradeNo: "iso-settlement", Currency: res.Currency, AmountMinor: want - 1, FeeAmountMinor: 5}
			apply := func(repeat bool) error {
				return f.db.Transaction(func(tx *gorm.DB) error {
					paid, e := f.orders.ApplyPaymentTx(ctx, tx, in)
					if e != nil {
						return e
					}
					if paid.AlreadySettled != repeat || !repeat && paid.TaxTotal != taxWant {
						t.Fatalf("清算回执 %+v", paid)
					}
					return nil
				})
			}
			if apply(false) == nil {
				t.Fatal("少付 1 分不允许入账")
			}
			in.AmountMinor++
			check(apply(false))
			check(apply(true))
		} else {
			_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: res.OrderID, PaymentMethod: "manual", TransactionID: "isolated-tax"})
			check(err)
		}

		facts, err := f.orders.ListBenefitFacts(ctx, f.projectID, 0, 50)
		check(err)
		if len(facts) != 1 || facts[0].SourceSiteID != site || facts[0].AuthenticatedUserID != 0 || facts[0].Basis != net || facts[0].Total != want || facts[0].PaidAt == nil {
			t.Fatalf("支付依据 %+v", facts)
		}
		tax.Rate = "30"
		check(f.orders.SaveTaxRule(ctx, &tax))
		check(f.orders.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: res.OrderID, Reason: "独立退税回测"}))
		var refund struct{ RefundAmount, TaxAmount int64 }
		check(f.db.Table("order_tax_refunds").Where("order_id=?", res.OrderID).Take(&refund).Error)
		after, err := f.orders.ListBenefitFacts(ctx, f.projectID, 0, 50)
		check(err)
		t.Logf("退款=%+v 变更前后版本=%d/%d", refund, facts[0].Revision, after[0].Revision)
		if refund.RefundAmount != want || refund.TaxAmount != taxWant || after[0].Revision <= facts[0].Revision || after[0].Refunded != want {
			t.Fatal("历史订单退税或权益冲回异常")
		}
	}
}
func TestCartTaxLoyaltySubscriptionAndFunnelPG(t *testing.T) {
	f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), offlineGateway{})
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	prod, v := f.addProduct(t, "登录会员税价组合", 11.00, 25)
	bp, b := f.addProduct(t, "可选搭配", 2.20, 25)
	pp, p := f.addProduct(t, "购后追加", 4.40, 25)
	site := f.publishCartProducts(t, "shop.example.test", prod, bp, pp)
	ctx := cartservice.WithSiteScope(t.Context(), site, "shop.example.test")
	tax := orderdto.TaxRuleSaveReq{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID, SiteID: site}, Name: "测试税率", Country: "CN", Rate: "10", PricesIncludeTax: true, Enabled: true}
	check(f.orders.SaveTaxRule(ctx, &tax))
	svc := loyaltyservice.NewService(f.db, f.orders, f.projects, projectservice.NewSiteService(f.db, nil))
	scope := loyaltydto.ScopeReq{ProjectID: f.projectID, SiteID: site}
	add := func(user *uint64, rid, code string) *cartdto.CartCheckoutReq {
		snap, e := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: v, Quantity: 3, UserID: user})
		check(e)
		r := f.checkoutReq(snap.Cookie)
		r.UserID = user
		r.RequestID = rid
		r.CouponCode = code
		r.Shipping.Country = "CN"
		r.Shipping.Province = "GD"
		return r
	}
	buy := func(r *cartdto.CartCheckoutReq) *cartdto.CheckoutResp {
		q, e := f.cart.CheckoutQuote(ctx, r)
		check(e)
		r.QuoteToken = q.QuoteToken
		res, e := f.cart.Checkout(ctx, r)
		check(e)
		_, e = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: res.OrderID, PaymentMethod: "manual", TransactionID: r.RequestID})
		check(e)
		return res
	}
	guest := add(nil, "guest-user", "")
	q, e := f.cart.CheckoutQuote(ctx, guest)
	check(e)
	check(svc.SavePolicy(ctx, &loyaltydto.PolicyReq{ScopeReq: scope, Enabled: true, Currency: q.Currency, EarnPer100: 1, MaxOrderPoints: 200, MaxBalance: 400, ExpiryDays: 30, RedeemMin: 10, RedeemMax: 50, CentsPerPoint: 10, CouponDays: 7}))
	buy(guest)
	uid, ok, e := f.users.LookupGuestAccount(ctx, guest.Email)
	check(e)
	if !ok || uid == 0 {
		t.Fatal("缺会员")
	}
	syncFacts := func() {
		t.Helper()
		for range 2 {
			err := svc.SyncPending(ctx, f.projectID)
			check(err)
		}
	}
	syncFacts()
	read := func() *loyaltyservice.Workspace {
		t.Helper()
		out, e := svc.Workspace(ctx, &scope, uid, false)
		check(e)
		return out
	}
	if a := read().Account; a != nil && a.Balance != 0 {
		t.Fatal("邮箱关联的未登录订单不该得积分")
	}
	member := buy(add(&uid, "real-user", ""))
	syncFacts()
	out := read()
	if out.Account == nil || out.Account.Balance != 30 {
		t.Fatalf("含税 3300 分净额 3000 分应发30积分 %+v", out.Account)
	}
	sub := subscriptionservice.NewService(f.db, f.orders, projectservice.NewSiteService(f.db, nil), f.projects, growthPayments(t, f), f.products)
	check(sub.SavePlan(ctx, &subscriptiondto.PlanSaveReq{ProjectID: f.projectID, SiteID: site, Name: "小额测试续费", VariantID: v, IntervalUnit: "month", IntervalCount: 1, Enabled: true}))
	admin, err := sub.Admin(ctx, &subscriptiondto.ListReq{ProjectID: f.projectID, SiteID: site})
	check(err)
	var iid uint64
	check(f.db.Table("order_items").Select("id").Where("order_id=?", member.OrderID).Scan(&iid).Error)
	enroll := &subscriptiondto.EnrollReq{Scope: subscriptiondto.Scope{ProjectID: f.projectID, SiteID: site, UserID: uid, Domain: "shop.example.test"}, PlanID: admin.Plans[0].ID, SourceOrderID: member.OrderID, SourceItemID: iid, MaximumTotal: "33.00", Consent: false}
	if _, err = sub.Enroll(ctx, enroll); err == nil {
		t.Fatal("未同意不许订阅")
	}
	enroll.Consent = true
	view, e := sub.Enroll(ctx, enroll)
	check(e)
	sid := view.EnrollmentID
	at := time.Now().UTC().AddDate(0, 2, 0)
	runs := make(chan error, 4)
	for range 4 {
		go func() { runs <- sub.Renew(ctx, f.projectID, sid, at) }()
	}
	for range 4 {
		check(<-runs)
	}
	view, e = sub.View(ctx, &subscriptiondto.ViewReq{Scope: enroll.Scope, ID: sid})
	check(e)
	if len(view.Periods) != 1 || view.Contracts[0].OpenOrderID == nil {
		t.Fatalf("续期重复或缺失 %+v", view.Periods)
	}
	renewID := *view.Contracts[0].OpenOrderID
	check(sub.Renew(ctx, f.projectID, sid, at.AddDate(0, 1, 0)))
	var pending struct {
		Total, TaxTotal      int64
		Status, SourceSiteID string
	}
	check(f.db.Table("orders").Where("id=?", renewID).Take(&pending).Error)
	if pending.Total != 3300 || pending.TaxTotal != 300 || pending.SourceSiteID != site {
		t.Fatalf("续期金额或归属错误 %+v", pending)
	}
	syncFacts()
	if a := read().Account; a.Balance != 30 {
		t.Fatal("待付续单错误授予积分")
	}
	t.Logf("并发续期检验，%s，待付金额%d，含税%d", pending.Status, pending.Total, pending.TaxTotal)
	req := &loyaltydto.RedeemReq{ID: uuid.NewString(), Points: 20}
	errs := make(chan error, 6)
	for range 6 {
		go func() { errs <- svc.Redeem(ctx, f.projectID, site, uid, req) }()
	}
	for range 6 {
		check(<-errs)
	}
	out = read()
	if out.Account.Balance != 10 || len(out.Redemptions) != 1 {
		t.Fatalf("重复扣分或发券 %+v", out.Account)
	}
	code := out.Redemptions[0].CouponCode
	if cq, e := f.cart.CheckoutQuote(ctx, add(nil, "guest-spend", code)); e == nil && cq.CouponDiscount > 0 {
		t.Fatal("游客误用会员兑换券")
	}
	q, e = f.cart.CheckoutQuote(ctx, add(&uid, "member-spend", code))
	check(e)
	if q.CouponDiscount != 200 {
		t.Fatalf("本人用券金额=%d", q.CouponDiscount)
	}
	reconcileOldOrder(t, f, member.OrderID, projectcontract.FeatureLoyalty)
	check(f.orders.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: member.OrderID, Reason: "会员退单"}))
	syncFacts()
	out = read()
	if out.Account.Balance != -20 {
		t.Fatalf("退款积分债务错误 %+v", out.Account)
	}
	t.Logf("税后3300分净额3000分，未登录0，登录30，6次并发兑换扣20并发1张券，退款后余额%d，流水%d", out.Account.Balance, len(out.Entries))
	fs := funnelservice.NewService(f.db, f.orders, f.products, projectservice.NewSiteService(f.db, nil), f.projects, growthPayments(t, f))
	check(fs.SaveCampaign(ctx, &funneldto.CampaignSaveReq{ProjectID: f.projectID, SiteID: site, MainVariantID: v, BumpVariantID: b, PostVariantID: p, Enabled: true, Name: "组合与追加销售"}))
	work, e := fs.Admin(ctx, &funneldto.ListReq{ProjectID: f.projectID, SiteID: site})
	check(e)
	camp := work.Campaigns[0]
	offer := &funneldto.QuoteReq{CampaignID: camp.ID, Version: camp.Version, Scope: funneldto.Scope{UserID: uid, ProjectID: f.projectID, SiteID: site, Domain: "shop.example.test"}, Name: "测试", Email: guest.Email, Country: "CN", Province: "GD", City: "深圳", Phone: "13800000000", Address: "测试地址", Zip: "518000"}
	quote, e := fs.Quote(ctx, offer)
	check(e)
	if quote.Quote == nil || quote.Quote.Total != 1100 {
		t.Fatalf("未同意加购金额错误 %+v", quote.Quote)
	}
	offer.BumpAccepted = true
	quote, e = fs.Quote(ctx, offer)
	check(e)
	accept := &funneldto.AcceptReq{Scope: offer.Scope, RunID: quote.Run.ID, Consent: true}
	fake := *accept
	fake.UserID++
	if _, e = fs.Confirm(ctx, &fake, false); e == nil {
		t.Fatal("他人误确认")
	}
	order, e := fs.Confirm(ctx, accept, false)
	check(e)
	if order.Order == nil || order.Order.Total != 1320 {
		t.Fatalf("加购金额错误 %+v", order.Order)
	}
	if _, e = fs.PostQuote(ctx, accept); e == nil {
		t.Fatal("未付不能追加")
	}
	_, e = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: order.Order.ID, PaymentMethod: "manual", TransactionID: "funnelpay"})
	check(e)
	_, e = fs.PostQuote(ctx, accept)
	check(e)
	for range 3 {
		post, err := fs.Confirm(ctx, accept, true)
		check(err)
		if post.PostOrder == nil || post.PostOrder.Total != 440 || post.PostOrder.ID == order.Order.ID {
			t.Fatalf("追加金额错误 %+v", post.PostOrder)
		}
	}
	var totalOrders int64
	check(f.db.Table("orders").Where("project_id=?", f.projectID).Count(&totalOrders).Error)
	if totalOrders != 5 {
		t.Fatalf("不应多创建，订单总数=%d", totalOrders)
	}
	t.Logf("未选加购1100，选择后1320，付款后另单440，3次确认未重复建单")

}
func TestCartRegionalCouponBatchAtomicityPG(t *testing.T) {
	f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), offlineGateway{})
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	support.EnableFeatures(t, f.db, f.projectID, "", projectcontract.FeatureCouponBatch)
	check(f.projects.ReloadFeatures(ctx))
	_, v := f.addProduct(t, "区域券测试", 10.00, 20)
	snap := f.addToCart(t, v, 1, "")
	template, err := f.orders.CreateCoupon(ctx, &orderdto.CouponSaveReq{ProjectID: f.projectID, Code: "PARENT", Name: "地区样券", DiscountType: "fixed", DiscountValue: 301, MaxUses: 1, Status: 1, CouponEligibility: orderdto.CouponEligibility{Countries: []string{"US"}, Provinces: []string{"US:CA"}, ExcludedEmails: []string{"z@example.com"}}})
	check(err)
	batch := orderdto.CouponBatchCreateReq{ProjectID: f.projectID, TemplateID: template.ID, Count: 2, Prefix: "RE-", RequestID: uuid.NewString(), OperatorID: 1, RecipientEmails: []string{"buyer@example.com", "z@example.com"}}
	if _, e := f.orders.CreateCouponBatch(ctx, &batch); e == nil {
		t.Fatal("部分名单越界仍发券")
	}
	count := func() int64 {
		var n int64
		check(f.db.Table("coupons").Where("project_id=?", f.projectID).Count(&n).Error)
		return n
	}
	if count() != 1 {
		t.Fatal("发券未原子回滚")
	}
	batch.RecipientEmails[1] = "shopper@example.com"
	results := make(chan *orderdto.CouponBatchResp, 5)
	for range 5 {
		go func() {
			b := batch
			o, e := f.orders.CreateCouponBatch(ctx, &b)
			if e != nil {
				t.Error(e)
			}
			results <- o
		}()
	}
	var id, code string
	for range 5 {
		r := <-results
		if r == nil || len(r.Items) != 2 {
			t.Fatal("数量不符")
		}
		if id != "" && id != r.ID {
			t.Fatal("并发重复建批次")
		}
		id = r.ID
		for _, c := range r.Items {
			if c.Email == "buyer@example.com" {
				code = c.Code
			}
		}
	}
	if count() != 3 || code == "" {
		t.Fatal("实际发放数量不符")
	}
	batch.Prefix = "DIFF"
	if _, e := f.orders.CreateCouponBatch(ctx, &batch); e == nil {
		t.Fatal("同号改参误放行")
	}
	for _, tc := range []struct {
		country, province, email string
		allow                    bool
	}{{"CA", "CA", "buyer@example.com", false}, {"US", "NY", "buyer@example.com", false}, {"US", "CA", "shopper@example.com", false}, {"US", "CA", "buyer@example.com", true}} {
		r := f.checkoutReq(snap.Cookie)
		r.CouponCode = code
		r.Shipping.Country = tc.country
		r.Shipping.Province = tc.province
		r.Email = tc.email
		q, e := f.cart.CheckoutQuote(ctx, r)
		if tc.allow {
			check(e)
			if q.Total != 699 || q.CouponDiscount != 301 {
				t.Fatalf("区域券核价异常 %+v", q)
			}
		} else if e == nil && q.CouponDiscount != 0 {
			t.Fatalf("不合格仍折扣 %+v", tc)
		}
	}
	t.Log("5 路并发仅生成1批2码，失败整批回滚，同号异参拒绝，收件人及国家、州匹配")
}
func TestCartTaxAffiliateSettlementAndRefundPG(t *testing.T) {
	f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), offlineGateway{})
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	prod, v := f.addProduct(t, "推广订单", 11, 30)
	site := f.publishCartProducts(t, "aff.example.test", prod)
	ctx := cartservice.WithSiteScope(t.Context(), site, "aff.example.test")
	tax := orderdto.TaxRuleSaveReq{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID, SiteID: site}, Name: "测试税率", Country: "CN", Rate: "10", PricesIncludeTax: true, Enabled: true}
	check(f.orders.SaveTaxRule(ctx, &tax))
	svc := affiliateservice.NewService(f.db, f.orders, f.projects, projectservice.NewSiteService(f.db, nil))
	scope := affiliatedto.ScopeReq{ProjectID: f.projectID, SiteID: site}
	check(svc.SaveProgram(ctx, &affiliatedto.ProgramReq{ScopeReq: scope, Enabled: true, RateBP: 1000, HoldDays: 0, WindowDays: 90}))
	var buyer *uint64
	place := func(email, actor, acq string) *cartdto.CheckoutResp {
		t.Helper()
		snap, e := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: v, Quantity: 2})
		check(e)
		req := f.checkoutReq(snap.Cookie)
		req.Email = email
		req.UserID = buyer
		req.RequestID = uuid.NewString()
		req.CheckoutActorKey = actor
		req.AcquisitionActorKey = actor
		req.AcquisitionID = acq
		req.Shipping.Country = "CN"
		req.Shipping.Province = "GD"
		quote, e := f.cart.CheckoutQuote(ctx, req)
		check(e)
		req.QuoteToken = quote.QuoteToken
		res, e := f.cart.Checkout(ctx, req)
		check(e)
		_, e = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: res.OrderID, PaymentMethod: "manual", TransactionID: req.RequestID})
		check(e)
		return res
	}
	place("agent@example.com", "referrer", "")
	uid, ok, e := f.users.LookupGuestAccount(ctx, "agent@example.com")
	check(e)
	if !ok {
		t.Fatal("缺登录主体")
	}
	check(svc.Join(ctx, f.projectID, site, uid))
	read := func() *affiliateservice.Workspace {
		t.Helper()
		out, e := svc.Workspace(ctx, &scope, uid, false)
		check(e)
		return out
	}
	member := read().Members[0]
	check(svc.SetMember(ctx, &affiliatedto.MemberReq{ScopeReq: scope, ID: member.ID, Status: "approved"}))
	visit, e := svc.Track(ctx, f.projectID, site, "other-visitor", member.Code, 0)
	check(e)
	place("customer@example.com", "anonymous", visit.ID)
	bid, bok, be := f.users.LookupGuestAccount(ctx, "customer@example.com")
	check(be)
	if !bok {
		t.Fatal("缺购买者")
	}
	buyer = &bid
	other := place("unrelated@example.com", "other-session", visit.ID)
	first := place("customer@example.com", "other-visitor", visit.ID)
	syncFacts := func() {
		t.Helper()
		for range 2 {
			err := svc.SyncPending(ctx, f.projectID)
			check(err)
		}
	}
	syncFacts()

	w := read()
	if len(w.Commissions) != 1 || w.Commissions[0].Payable != 200 || w.Commissions[0].OrderID != first.OrderID {
		t.Fatalf("推广佣金不符 %+v", w.Commissions)
	}
	settlement := &affiliatedto.SettlementReq{ScopeReq: scope, ID: uuid.NewString(), AffiliateID: member.ID, Currency: first.Currency, Reference: "隔离测试账单", Confirmed: true}
	for range 2 {
		check(svc.Settle(actor.WithActor(ctx, actor.Actor{ID: 1}), settlement))
	}
	w = read()
	if len(w.Settlements) != 1 || w.Settlements[0].Amount != 200 {
		t.Fatalf("对账不符 %+v", w.Settlements)
	}
	// 即便旧单已有消费游标，若没有对应佣金或积分流水也不能得到补发资格。
	reconcileOldOrder(t, f, other.OrderID, 0)
	reconcileOldOrder(t, f, first.OrderID, projectcontract.FeatureAffiliate)
	check(f.orders.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: first.OrderID, Reason: "推广退款"}))
	syncFacts()
	w = read()
	if w.Commissions[0].Amount != 0 || w.Commissions[0].Settled != 200 {
		t.Fatalf("已结算退款错误 %+v", w.Commissions)
	}
	t.Logf("含税2200按净额2000发放200佣金，错访客排除，重复确认共1笔对账，已结算退款后应付%d", w.Commissions[0].Payable)
}
