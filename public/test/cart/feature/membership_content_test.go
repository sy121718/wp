package feature

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipservice "go_wp/internal/module/membership/service"
	orderdto "go_wp/internal/module/order/dto"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
)

func TestMemberLibraryPurchaseAndRevocationPG(t *testing.T) {
	f, ctx, site, user, v, _, _ := growthFixture(t)
	sites := projectservice.NewSiteService(f.db, nil)
	svc := membershipservice.NewService(f.db, f.projects, f.users)
	svc.Link(membershipservice.LinkDeps{Features: f.projects, Purchases: f.orders, ContentOrders: f.orders, Sites: sites, Products: f.products})
	var product string
	growthCheck(t, f.db.Table("order_items").Where("variant_id=?", v).Limit(1).Pluck("product_id", &product).Error)
	req := membershipdto.ContentSaveReq{ID: uuid.NewString(), ProjectID: f.projectID, SiteID: site, Title: "组装课程", Body: "本期教程", Audience: "product:" + product, Enabled: true, ValidDays: 3}
	growthCheck(t, svc.SaveContent(ctx, &req))
	projects, err := f.projects.List(ctx)
	growthCheck(t, err)
	catalog, err := svc.ContentCatalog(ctx, &membershipdto.ContentQuery{ProjectID: f.projectID, SiteID: site, Edit: req.ID}, projects)
	growthCheck(t, err)
	matched := false
	for _, v := range catalog.Products {
		if v.Audience == req.Audience {
			matched = true
			break
		}
	}
	if !matched || catalog.Current.Audience != req.Audience || len(catalog.Contents) != 1 || catalog.Contents[0].ProductName == "" {
		t.Fatal("商品阅读资格选项、目录和正文回显不一致")
	}
	if svc.SaveContent(ctx, &req) == nil {
		t.Fatal("重放创建不能覆盖原稿")
	}
	check := func(uid uint64, want bool) {
		t.Helper()
		out, e := svc.Library(ctx, f.projectID, site, uid, &membershipdto.LibraryQuery{Read: req.ID})
		if !want {
			if e == nil || out != nil {
				t.Fatalf("不符合资格仍可读 uid=%d %+v", uid, out)
			}
			return
		}
		growthCheck(t, e)
		if len(out.Entries) != 1 || out.Entries[0].Body != req.Body {
			t.Fatalf("正文错误 %+v", out)
		}
	}
	check(0, false)
	// growthFixture 已通过相同邮箱生成访客账号并完成付款，仍不能代替登录身份。
	check(user, false)
	// 会员文库关闭期间，即使其它消费者保存了订单事实，恢复及旧库核对均不得追授阅读权。
	f.setSiteFeatures(t, site, projectcontract.FeatureFunnel)
	masked, _ := growthPaidSource(t, f, ctx, site, user, v)
	f.enableCommerce(t, site)
	check(user, false)
	paid, _ := growthPaidSource(t, f, ctx, site, user, v)
	reconcileOldOrder(t, f, paid, projectcontract.FeatureMemberContent)
	var preserved int64
	growthCheck(t, f.db.Table("order_benefit_facts").Where("order_id=?", masked).Pluck("consumer_mask", &preserved).Error)
	if projectcontract.FeatureSet(preserved) != projectcontract.FeatureFunnel {
		t.Fatal("已标记的关闭期订单被补发权益")
	}
	check(user, true)
	check(user+1, false)
	listing, e := svc.Library(ctx, f.projectID, site, user, &membershipdto.LibraryQuery{})
	growthCheck(t, e)
	if len(listing.Entries) != 1 || listing.Entries[0].Body != "" {
		t.Fatal("目录不应预取正文")
	}
	const domain = "library-second.example.test"
	row, e := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.projectID, Code: "second", Name: "第二站", PrimaryDomain: domain, DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	growthCheck(t, e)
	second := row.ID
	domains, e := sites.ListSiteDomains(ctx, f.projectID, second)
	growthCheck(t, e)
	growthCheck(t, sites.VerifyDomainDNS(ctx, f.projectID, second, domain, func(context.Context, string) ([]string, error) { return []string{domains[0].VerifyToken}, nil }))
	growthCheck(t, sites.ActivateSite(ctx, f.projectID, second))
	f.enableCommerce(t, second)
	if second == site {
		t.Fatal("两站应独立")
	}
	if out, err := svc.Library(ctx, f.projectID, second, user, &membershipdto.LibraryQuery{Read: req.ID}); out != nil || err == nil {
		t.Fatal("同工程跨站读到正文")
	}
	parallel := req
	parallel.ID, parallel.SiteID = uuid.NewString(), second
	growthCheck(t, svc.SaveContent(ctx, &parallel))
	if out, err := svc.Library(ctx, f.projectID, second, user, &membershipdto.LibraryQuery{Read: parallel.ID}); out != nil || err == nil {
		t.Fatal("同一商品在另一站的购买不应授权本站文章")
	}
	bad := req
	bad.Revision = 1
	bad.SiteID = second
	if svc.SaveContent(ctx, &bad) == nil {
		t.Fatal("篡改站点更新成功")
	}
	bad.ProjectID = uuid.NewString()
	if svc.SaveContent(ctx, &bad) == nil {
		t.Fatal("跨工程写入成功")
	}
	req.Revision = 1
	req.DelayDays = 1
	growthCheck(t, svc.SaveContent(ctx, &req))
	check(user, false)
	req.Revision++
	req.DelayDays = 0
	growthCheck(t, svc.SaveContent(ctx, &req))
	check(user, true)
	growthCheck(t, f.orders.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: paid, Reason: "退课"}))
	check(user, false)
	// 后台将汇款订单标记为已收款也必须在同一事务更新权益，无需另调支付回调。
	no := false
	order, e := f.orders.CreateOrder(ctx, &orderdto.CreateOrderReq{
		ProjectID: f.projectID, SourceSiteID: site, SourceDomain: "growth.example.test",
		CustomerEmail: "subscriber@example.invalid", CustomerName: "会员本人", Currency: "CNY",
		Items:    []orderdto.OrderItemReq{{VariantID: v, Quantity: 1}},
		Shipping: orderdto.OrderAddress{Name: "会员本人", Phone: "13800000000", Country: "CN", Address: "隔离测试地址"},
		UserID:   &user, AuthenticatedUserID: &user, PricingUserID: &user, PricingIdentityFrozen: true,
		ProvisionGuestAccount: &no, AutomaticShipping: true, RequestID: uuid.NewString(),
	})
	growthCheck(t, e)
	check(user, false)
	growthCheck(t, f.orders.ChangeStatus(ctx, &orderdto.ChangeStatusReq{OrderID: order.ID, ToStatus: "paid"}))
	check(user, true)
	req.Revision++
	req.Enabled = false
	growthCheck(t, svc.SaveContent(ctx, &req))
	check(user, false)
	def, e := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: f.projectID, Name: "普通会员", IsDefault: true})
	growthCheck(t, e)
	premium, e := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: f.projectID, Name: "进阶会员", SortOrder: 5})
	growthCheck(t, e)
	req.Revision++
	req.Enabled = true
	req.Audience = "tier:" + strconv.FormatInt(premium.ID, 10)
	growthCheck(t, svc.SaveContent(ctx, &req))
	check(user, false)
	until := time.Now().Add(time.Hour)
	_, e = svc.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: f.projectID, UserID: user, TierID: premium.ID, ExpiresAt: &until})
	growthCheck(t, e)
	check(user, true)
	_, e = svc.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: f.projectID, UserID: user, TierID: def.ID})
	growthCheck(t, e)
	check(user, false)
	growthCheck(t, svc.DeleteTier(ctx, &membershipdto.DeleteTierReq{ProjectID: f.projectID, TierID: premium.ID}))
	req.Revision++
	req.Audience = "unchanged"
	if svc.SaveContent(ctx, &req) == nil {
		t.Fatal("资格已移除不能再开放")
	}
	req.Enabled = false
	growthCheck(t, svc.SaveContent(ctx, &req))
	check(user, false)
}
