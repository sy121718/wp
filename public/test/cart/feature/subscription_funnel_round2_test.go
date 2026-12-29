package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	funneldto "go_wp/internal/module/funnel/dto"
	funnelservice "go_wp/internal/module/funnel/service"
	orderdto "go_wp/internal/module/order/dto"
	paymentdto "go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/outbound/drivers"
	paymentservice "go_wp/internal/module/payment/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	subscriptiondto "go_wp/internal/module/subscription/dto"
	subscriptionservice "go_wp/internal/module/subscription/service"
	"go_wp/pkg/risk"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"strconv"
	"sync"
	"testing"
	"time"
)

func growthCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func growthFixture(t *testing.T) (*cartFixture, context.Context, string, uint64, string, string, string) {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	f := newCartFixture(t)
	main, v := f.addProduct(t, "主商品-"+uuid.NewString(), 11, 100)
	bp, b := f.addProduct(t, "加购-"+uuid.NewString(), 2.2, 100)
	pp, p := f.addProduct(t, "购后-"+uuid.NewString(), 4.4, 100)
	site := f.publishCartProducts(t, "growth.example.test", main, bp, pp)
	ctx := cartservice.WithSiteScope(t.Context(), site, "growth.example.test")
	snap, err := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: v, Quantity: 1})
	growthCheck(t, err)
	req := f.checkoutReq(snap.Cookie)
	req.RequestID = uuid.NewString()
	req.Email = "subscriber@example.invalid"
	req.Shipping.Country = "CN"
	guest, err := f.cart.Checkout(ctx, req)
	growthCheck(t, err)
	_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: guest.OrderID, PaymentMethod: "bacs", TransactionID: uuid.NewString()})
	growthCheck(t, err)
	user, ok, err := f.users.LookupGuestAccount(ctx, req.Email)
	growthCheck(t, err)
	if !ok || user == 0 {
		t.Fatal("应由原生下单获得真实账号")
	}
	return f, ctx, site, user, v, b, p
}
func growthPaidSource(t *testing.T, f *cartFixture, ctx context.Context, site string, user uint64, variant string) (uint64, uint64) {
	t.Helper()
	no := false
	order, err := f.orders.CreateOrder(ctx, &orderdto.CreateOrderReq{ProjectID: f.projectID, SourceSiteID: site, SourceDomain: "growth.example.test", CustomerEmail: "subscriber@example.invalid", CustomerName: "订阅本人", Currency: "CNY", Items: []orderdto.OrderItemReq{{VariantID: variant, Quantity: 1}}, Shipping: orderdto.OrderAddress{Name: "订阅本人", Phone: "13800000000", Country: "CN", Address: "隔离测试地址"}, UserID: &user, AuthenticatedUserID: &user, PricingUserID: &user, PricingIdentityFrozen: true, ProvisionGuestAccount: &no, AutomaticShipping: true, RequestID: uuid.NewString()})
	growthCheck(t, err)
	_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: order.ID, PaymentMethod: "bacs", TransactionID: uuid.NewString()})
	growthCheck(t, err)
	var item uint64
	growthCheck(t, f.db.Table("order_items").Select("id").Where("order_id = ?", order.ID).Scan(&item).Error)
	return order.ID, item
}
func TestSubscriptionConsentPeriodsAndCancellation(t *testing.T) {
	f, ctx, site, user, v, _, _ := growthFixture(t)
	svc := subscriptionservice.NewService(f.db, f.orders, projectservice.NewSiteService(f.db, nil), f.projects, growthPayments(t, f), f.products)
	growthCheck(t, svc.SavePlan(ctx, &subscriptiondto.PlanSaveReq{ProjectID: f.projectID, SiteID: site, Name: "按月手动续费", VariantID: v, IntervalUnit: "month", IntervalCount: 1, Enabled: true}))
	admin, err := svc.Admin(ctx, &subscriptiondto.ListReq{})
	growthCheck(t, err)
	if admin.ProjectID == "" || len(admin.Projects) == 0 {
		t.Fatal("菜单空参数必须提供工程站点选择")
	}
	admin, err = svc.Admin(ctx, &subscriptiondto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	order, item := growthPaidSource(t, f, ctx, site, user, v)
	scope := subscriptiondto.Scope{ProjectID: f.projectID, SiteID: site, UserID: user, Domain: "growth.example.test"}
	query := &subscriptiondto.PlanQueryReq{ProjectID: f.projectID, SiteID: site, ID: admin.Plans[0].ID}
	plan, err := svc.Plan(ctx, query)
	growthCheck(t, err)
	if plan.Name != "按月手动续费" || plan.Version != admin.Plans[0].Version {
		t.Fatalf("订阅计划回填错误 %+v", plan)
	}
	query.SiteID = uuid.NewString()
	if _, err := svc.Plan(ctx, query); err == nil {
		t.Fatal("站点与计划不符应拒绝加载")
	}
	req := &subscriptiondto.EnrollReq{Scope: scope, PlanID: admin.Plans[0].ID, SourceOrderID: order, SourceItemID: item, MaximumTotal: "11.00"}
	if _, err = svc.Enroll(ctx, req); err == nil {
		t.Fatal("未主动授权不得建立合约")
	}
	req.Consent = true
	wrong := *req
	wrong.UserID++
	if _, err = svc.Enroll(ctx, &wrong); err == nil {
		t.Fatal("不得代他人授权")
	}
	out, err := svc.Enroll(ctx, req)
	growthCheck(t, err)
	id := out.EnrollmentID
	replay, err := svc.Enroll(ctx, req)
	growthCheck(t, err)
	if replay.EnrollmentID != id {
		t.Fatal("重复授权不得生成第二合约")
	}
	at := time.Now().UTC().AddDate(0, 2, 0)
	errs := make(chan error, 8)
	for range 8 {
		go func() { errs <- svc.Renew(ctx, f.projectID, id, at) }()
	}
	for range 8 {
		growthCheck(t, <-errs)
	}
	out, err = svc.View(ctx, &subscriptiondto.ViewReq{Scope: scope, ID: id})
	growthCheck(t, err)
	if len(out.Periods) != 1 || out.Contracts[0].OpenOrderID == nil {
		t.Fatalf("并发应仅一笔待付单 %+v", out.Periods)
	}
	pending := out.Periods[0].OrderID
	growthCheck(t, svc.Renew(ctx, f.projectID, id, at.AddDate(0, 3, 0)))
	out, err = svc.View(ctx, &subscriptiondto.ViewReq{Scope: scope, ID: id})
	growthCheck(t, err)
	if len(out.Periods) != 1 {
		t.Fatal("未付重试不得新增期次")
	}
	c := out.Contracts[0]
	out, err = svc.Control(ctx, &subscriptiondto.ControlReq{Scope: scope, ID: id, Version: c.Version, Action: "pause"})
	growthCheck(t, err)
	growthCheck(t, svc.Renew(ctx, f.projectID, id, at))
	if out.Contracts[0].State != "paused" {
		t.Fatal("暂停状态未持久化")
	}
	out, err = svc.Control(ctx, &subscriptiondto.ControlReq{Scope: scope, ID: id, Version: out.Contracts[0].Version, Action: "resume"})
	growthCheck(t, err)
	out, err = svc.Control(ctx, &subscriptiondto.ControlReq{Scope: scope, ID: id, Version: out.Contracts[0].Version, Action: "cancel"})
	growthCheck(t, err)
	var status string
	growthCheck(t, f.db.Table("orders").Select("status").Where("id = ?", pending).Scan(&status).Error)
	if status != "cancelled" || out.Contracts[0].State != "cancelled" {
		t.Fatalf("取消应同事务取消待付期次 %s", status)
	}
	growthCheck(t, svc.Renew(ctx, f.projectID, id, at.AddDate(1, 0, 0)))
	var count int64
	growthCheck(t, f.db.Table("subscription_periods").Where("contract_id = ?", id).Count(&count).Error)
	if count != 1 {
		t.Fatal("取消后仍建立期次")
	}
}
func TestSubscriptionCapAndPaidPeriodAdvance(t *testing.T) {
	f, ctx, site, user, v, _, _ := growthFixture(t)
	svc := subscriptionservice.NewService(f.db, f.orders, projectservice.NewSiteService(f.db, nil), f.projects, growthPayments(t, f), f.products)
	growthCheck(t, svc.SavePlan(ctx, &subscriptiondto.PlanSaveReq{ProjectID: f.projectID, SiteID: site, Name: "上限保护", VariantID: v, IntervalUnit: "day", IntervalCount: 1, Enabled: true}))
	a, err := svc.Admin(ctx, &subscriptiondto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	order, item := growthPaidSource(t, f, ctx, site, user, v)
	scope := subscriptiondto.Scope{ProjectID: f.projectID, SiteID: site, UserID: user, Domain: "growth.example.test"}
	view, err := svc.Enroll(ctx, &subscriptiondto.EnrollReq{Scope: scope, PlanID: a.Plans[0].ID, SourceOrderID: order, SourceItemID: item, MaximumTotal: "11.00", Consent: true})
	growthCheck(t, err)
	id := view.EnrollmentID
	at := time.Now().UTC().Add(48 * time.Hour)
	growthCheck(t, svc.Renew(ctx, f.projectID, id, at))
	view, err = svc.View(ctx, &subscriptiondto.ViewReq{Scope: scope, ID: id})
	growthCheck(t, err)
	renew := view.Periods[0].OrderID
	_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: renew, PaymentMethod: "bacs", TransactionID: uuid.NewString()})
	growthCheck(t, err)
	growthCheck(t, svc.Renew(ctx, f.projectID, id, at))
	view, err = svc.View(ctx, &subscriptiondto.ViewReq{Scope: scope, ID: id})
	growthCheck(t, err)
	if view.Periods[0].State != "paid" || view.Contracts[0].OpenOrderID != nil {
		t.Fatal("付款后未推进期次")
	}
	growthCheck(t, rls.InProjectScope(ctx, f.db, f.projectID, func(tx *gorm.DB) error {
		return tx.Table("product_variants").Where("id = ?", v).Update("price", 12).Error
	}))
	if err = svc.Renew(ctx, f.projectID, id, at.Add(96*time.Hour)); err == nil {
		t.Fatal("超上限应拒绝续费")
	}
	view, err = svc.View(ctx, &subscriptiondto.ViewReq{Scope: scope, ID: id})
	growthCheck(t, err)
	if len(view.Periods) != 1 || view.Contracts[0].State != "attention" {
		t.Fatal("超上限产生订单或未保留可恢复失败")
	}
}
func TestFunnelVersionExplicitAddsAndSeparatePostOrder(t *testing.T) {
	f, ctx, site, user, v, b, p := growthFixture(t)
	svc := funnelservice.NewService(f.db, f.orders, f.products, projectservice.NewSiteService(f.db, nil), f.projects, growthPayments(t, f))
	growthCheck(t, svc.SaveCampaign(ctx, &funneldto.CampaignSaveReq{ProjectID: f.projectID, SiteID: site, MainVariantID: v, BumpVariantID: b, PostVariantID: p, Name: "版本一", Enabled: true}))
	admin, err := svc.Admin(ctx, &funneldto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	campaign := admin.Campaigns[0]
	if campaign.Variants != nil {
		t.Fatal("列表不应预加载活动编辑规格")
	}
	edit, err := svc.Admin(ctx, &funneldto.ListReq{ProjectID: f.projectID, SiteID: site, Edit: campaign.ID})
	growthCheck(t, err)
	campaign = edit.Campaigns[0]
	if campaign.Variants == nil || campaign.Variants.MainVariantID != v || campaign.Variants.BumpVariantID != b || campaign.Variants.PostVariantID != p {
		t.Fatalf("活动行未绑定当前版本商品 %+v", campaign)
	}
	scope := funneldto.Scope{ProjectID: f.projectID, SiteID: site, UserID: user, Domain: "growth.example.test"}
	req := &funneldto.QuoteReq{Scope: scope, CampaignID: campaign.ID, Version: campaign.Version, Email: "subscriber@example.invalid", Name: "活动本人", Country: "CN", Address: "隔离测试地址"}
	plain, err := svc.Quote(ctx, req)
	growthCheck(t, err)
	if plain.Quote.Total != 1100 {
		t.Fatal("未选加购仍加价")
	}
	req.BumpAccepted = true
	quoted, err := svc.Quote(ctx, req)
	growthCheck(t, err)
	if quoted.Quote.Total != 1320 {
		t.Fatal("加购未按原生报价计价")
	}
	accept := &funneldto.AcceptReq{Scope: scope, RunID: quoted.Run.ID, Consent: true}
	other := *accept
	other.UserID++
	if _, err = svc.Confirm(ctx, &other, false); err == nil {
		t.Fatal("他人可确认活动订单")
	}
	no := *accept
	no.Consent = false
	if _, err = svc.Confirm(ctx, &no, false); err == nil {
		t.Fatal("未确认可建单")
	}
	denied := errors.New("拒绝")
	reject := risk.WithCheck(ctx, func(action risk.Action, sub risk.Subject) error {
		if action != risk.Checkout || sub != (risk.Subject{Project: f.projectID, Site: site, Account: strconv.FormatUint(user, 10)}) {
			t.Fatal("活动订单应按已核验归属检查")
		}
		return denied
	})
	if result, err := svc.Confirm(reject, accept, false); result != nil || !errors.Is(err, denied) {
		t.Fatalf("活动确认未拒绝，得到 %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Go(func() { _, e := svc.Confirm(ctx, accept, false); errs <- e })
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		growthCheck(t, e)
	}
	out, err := svc.View(ctx, &funneldto.ViewReq{Scope: scope, RunID: accept.RunID})
	growthCheck(t, err)
	if out.Order == nil || out.Order.Total != 1320 || out.CanPostQuote {
		t.Fatal("未付款不应获得购后加购")
	}
	if _, err = svc.PostQuote(ctx, accept); err == nil {
		t.Fatal("未付款仍可购后核价")
	}
	mainID := out.Order.ID
	_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: mainID, PaymentMethod: "bacs", TransactionID: uuid.NewString()})
	growthCheck(t, err)
	growthCheck(t, svc.SaveCampaign(ctx, &funneldto.CampaignSaveReq{ProjectID: f.projectID, SiteID: site, ID: campaign.ID, Version: campaign.Version, MainVariantID: b, PostVariantID: v, Name: "版本二", Enabled: true}))
	out, err = svc.PostQuote(ctx, accept)
	growthCheck(t, err)
	if out.Quote.Total != 440 || out.Version.Version != 1 {
		t.Fatal("旧活动参与被新版本替换")
	}
	if result, err := svc.Confirm(reject, accept, true); result != nil || !errors.Is(err, denied) {
		t.Fatalf("购后确认未拒绝，得到 %v", err)
	}
	out, err = svc.Confirm(ctx, accept, true)
	growthCheck(t, err)
	if out.PostOrder == nil || out.PostOrder.ID == mainID || out.PostOrder.Total != 440 {
		t.Fatal("购后必须独立订单")
	}
	again, err := svc.Confirm(reject, accept, true)
	growthCheck(t, err)
	if again.PostOrder.ID != out.PostOrder.ID {
		t.Fatal("购后重放重复下单")
	}
	source, err := f.orders.GetLifecycleOrder(ctx, f.projectID, site, mainID, user)
	growthCheck(t, err)
	if source.Total != 1320 || len(source.Items) != 2 {
		t.Fatal("购后修改了原订单")
	}
	growthCheck(t, svc.Reconcile(ctx, f.projectID))
	_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: out.PostOrder.ID, PaymentMethod: "bacs", TransactionID: uuid.NewString()})
	growthCheck(t, err)
	growthCheck(t, svc.Reconcile(ctx, f.projectID))
	out, err = svc.View(ctx, &funneldto.ViewReq{Scope: scope, RunID: accept.RunID})
	growthCheck(t, err)
	if out.Run.State != "post_converted" {
		t.Fatal("真实支付未登记转化")
	}

	stats, err := svc.Admin(ctx, &funneldto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	if len(stats.Statistics) != 1 || stats.Statistics[0].Orders != 1 || stats.Statistics[0].Quoted != 2 || stats.Statistics[0].MainPaid != 1 || stats.Statistics[0].BumpPaid != 1 || stats.Statistics[0].PostPaid != 1 || stats.Statistics[0].MainPaidPercent != 100 || stats.Statistics[0].PostNet != 440 {
		t.Fatalf("聚合口径不等式 %+v", stats.Statistics)
	}
	growthCheck(t, f.orders.RefundOrder(ctx, &orderdto.RefundOrderReq{OrderID: mainID, Reason: "活动退款口径验收"}))
	growthCheck(t, svc.Reconcile(ctx, f.projectID))
	stats, err = svc.Admin(ctx, &funneldto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	if stats.Statistics[0].MainPaid != 0 || stats.Statistics[0].MainRefunded != 1 || stats.Statistics[0].MainNet != 0 || stats.Statistics[0].PostNet != 440 || stats.Statistics[0].PostPaidPercent != 100 {
		t.Fatalf("全退应冲回主单有效成交，保留独立购后收款 %+v", stats.Statistics[0])
	}
}

// growthPayments用生产银行驱动保存公开的隔离测试收款资料，绝不接商户或网络。
func growthPayments(t *testing.T, f *cartFixture) *paymentservice.Service {
	t.Helper()
	svc := paymentservice.NewService(f.db, f.orders, drivers.AllForMode("debug"), "isolated-growth-payment-key-32bytes")
	growthCheck(t, svc.SaveChannel(t.Context(), &paymentdto.ChannelWriteReq{ProjectID: f.projectID, Code: "bacs", Driver: "bacs", Title: "隔离测试银行转账", Enabled: true, Mode: "sandbox", Currencies: []string{"CNY"}, Values: map[string]string{"bank_name": "隔离测试银行", "account_name": "模拟收款人", "account_number": "TEST-ACCOUNT-NOT-PAYABLE", "instructions": "仅用于本机模拟测试，不得实际转账。请以本订单号作为对账依据。"}}))
	return svc
}
func TestGrowthManualPaymentReadinessAndQuoteDrift(t *testing.T) {
	f, ctx, site, user, v, b, p := growthFixture(t)
	pay := paymentservice.NewService(f.db, f.orders, drivers.AllForMode("debug"), "isolated-growth-payment-key-32bytes")
	sub := subscriptionservice.NewService(f.db, f.orders, projectservice.NewSiteService(f.db, nil), f.projects, pay, f.products)
	plan := &subscriptiondto.PlanSaveReq{ProjectID: f.projectID, SiteID: site, Name: "必须有实际收款配置", VariantID: v, IntervalUnit: "month", IntervalCount: 1, Enabled: true}
	if err := sub.SavePlan(ctx, plan); err == nil {
		t.Fatal("没有真实银行配置不应启用计划")
	}
	pay = growthPayments(t, f)
	banks, err := pay.BankTransferInstructions(ctx, &paymentdto.AvailableQuery{ProjectID: f.projectID, Currency: "CNY", AmountMinor: 1100})
	growthCheck(t, err)
	if len(banks) != 1 || len(banks[0].BankDetails) != 3 || banks[0].BankDetails["account_number"] != "TEST-ACCOUNT-NOT-PAYABLE" {
		t.Fatalf("公开银行事实不完整或带多余字段 %+v", banks)
	}
	excluded, err := pay.BankTransferInstructions(ctx, &paymentdto.AvailableQuery{ProjectID: f.projectID, Currency: "USD", AmountMinor: 1100})
	growthCheck(t, err)
	if len(excluded) != 0 {
		t.Fatal("币种不匹配仍提供付款资料")
	}
	var attempts int64
	growthCheck(t, f.db.Table("payment_transactions").Where("project_id = ?", f.projectID).Count(&attempts).Error)
	if attempts != 0 {
		t.Fatal("读取银行指引不得发起支付")
	}
	fun := funnelservice.NewService(f.db, f.orders, f.products, projectservice.NewSiteService(f.db, nil), f.projects, pay)
	growthCheck(t, fun.SaveCampaign(ctx, &funneldto.CampaignSaveReq{ProjectID: f.projectID, SiteID: site, MainVariantID: v, BumpVariantID: b, PostVariantID: p, Name: "银行变更保护", Enabled: true}))
	work, err := fun.Admin(ctx, &funneldto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	scope := funneldto.Scope{ProjectID: f.projectID, SiteID: site, Domain: "growth.example.test", UserID: user}
	quote, err := fun.Quote(ctx, &funneldto.QuoteReq{Scope: scope, CampaignID: work.Campaigns[0].ID, Version: 1, Email: "subscriber@example.invalid", Name: "本人", Country: "CN", Address: "隔离测试"})
	growthCheck(t, err)
	var count int64
	growthCheck(t, f.db.Table("orders").Where("project_id = ?", f.projectID).Count(&count).Error)
	growthCheck(t, pay.SaveChannel(ctx, &paymentdto.ChannelWriteReq{ProjectID: f.projectID, Code: "bacs", Driver: "bacs", Title: "隔离测试银行转账", Enabled: false, Mode: "sandbox", Currencies: []string{"CNY"}}))
	if _, err = fun.Confirm(ctx, &funneldto.AcceptReq{Scope: scope, RunID: quote.Run.ID, Consent: true}, false); err == nil {
		t.Fatal("收款渠道停用后仍可创建不能付款的订单")
	}
	var after int64
	growthCheck(t, f.db.Table("orders").Where("project_id = ?", f.projectID).Count(&after).Error)
	if after != count {
		t.Fatal("渠道失效留下订单")
	}
}
func TestSubscriptionRenewalRollbackAndExplicitRecovery(t *testing.T) {
	f, ctx, site, user, v, _, _ := growthFixture(t)
	svc := subscriptionservice.NewService(f.db, f.orders, projectservice.NewSiteService(f.db, nil), f.projects, growthPayments(t, f), f.products)
	growthCheck(t, svc.SavePlan(ctx, &subscriptiondto.PlanSaveReq{ProjectID: f.projectID, SiteID: site, Name: "原子续期恢复", VariantID: v, IntervalUnit: "day", IntervalCount: 1, Enabled: true}))
	a, err := svc.Admin(ctx, &subscriptiondto.ListReq{ProjectID: f.projectID, SiteID: site})
	growthCheck(t, err)
	order, item := growthPaidSource(t, f, ctx, site, user, v)
	scope := subscriptiondto.Scope{ProjectID: f.projectID, SiteID: site, UserID: user, Domain: "growth.example.test"}
	out, err := svc.Enroll(ctx, &subscriptiondto.EnrollReq{Scope: scope, PlanID: a.Plans[0].ID, SourceOrderID: order, SourceItemID: item, MaximumTotal: "11.00", Consent: true})
	growthCheck(t, err)
	id := out.EnrollmentID
	var before int64
	growthCheck(t, f.db.Table("orders").Where("project_id = ?", f.projectID).Count(&before).Error)
	reserved := f.reservedOf(t, v)
	growthCheck(t, f.db.Exec("CREATE FUNCTION public.fail_subscription_period() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated_period_failure'; END $$").Error)
	growthCheck(t, f.db.Exec("CREATE TRIGGER fail_subscription_period BEFORE INSERT ON public.subscription_periods FOR EACH ROW EXECUTE FUNCTION public.fail_subscription_period()").Error)
	at := time.Now().UTC().Add(48 * time.Hour)
	if err = svc.Renew(ctx, f.projectID, id, at); err == nil {
		t.Fatal("注入期次持久化故障应失败")
	}
	var after int64
	growthCheck(t, f.db.Table("orders").Where("project_id = ?", f.projectID).Count(&after).Error)
	if after != before || f.reservedOf(t, v) != reserved {
		t.Fatal("期次失败没有原子回滚订单和预占")
	}
	out, err = svc.View(ctx, &subscriptiondto.ViewReq{Scope: scope, ID: id})
	growthCheck(t, err)
	if out.Contracts[0].State != "attention" || out.Contracts[0].Attempts != 1 || len(out.Periods) != 0 {
		t.Fatal("失败没有持久可恢复事实")
	}
	growthCheck(t, f.db.Exec("DROP TRIGGER fail_subscription_period ON public.subscription_periods").Error)
	out, err = svc.Control(ctx, &subscriptiondto.ControlReq{Scope: scope, ID: id, Version: out.Contracts[0].Version, Action: "retry"})
	growthCheck(t, err)
	growthCheck(t, svc.Renew(ctx, f.projectID, id, at))
	out, err = svc.View(ctx, &subscriptiondto.ViewReq{Scope: scope, ID: id})
	growthCheck(t, err)
	if len(out.Periods) != 1 || out.Periods[0].PeriodNumber != 1 || out.Periods[0].OrderNo == "" {
		t.Fatal("显式恢复未创建首个真实期次")
	}
}

func TestSubscriptionPlanSiteSelection(t *testing.T) {
	f := newCartFixture(t)
	p, v := f.addProduct(t, "site-a-only", 12, 10)
	_, other := f.addProduct(t, "project-only", 14, 10)
	site := f.publishCartProducts(t, "plan-a.example.test", p)
	ctx := t.Context()
	const domain = "plan-b.example.test"
	sites := projectservice.NewSiteService(f.db, nil)
	b, err := sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.projectID, Code: "planb", Name: "计划二站", PrimaryDomain: domain, DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"}})
	growthCheck(t, err)
	otherSite := b.ID
	domains, err := sites.ListSiteDomains(ctx, f.projectID, otherSite)
	growthCheck(t, err)
	growthCheck(t, sites.VerifyDomainDNS(ctx, f.projectID, otherSite, domain, func(context.Context, string) ([]string, error) { return []string{domains[0].VerifyToken}, nil }))
	growthCheck(t, sites.ActivateSite(ctx, f.projectID, otherSite))
	f.enableCommerce(t, otherSite)
	svc := subscriptionservice.NewService(f.db, f.orders, projectservice.NewSiteService(f.db, nil), f.projects, growthPayments(t, f), f.products)
	req := &subscriptiondto.PlanSaveReq{ProjectID: f.projectID, SiteID: otherSite, Name: "测试站点范围", VariantID: v, IntervalUnit: "month", IntervalCount: 1, Enabled: true}
	if err := svc.SavePlan(ctx, req); err == nil {
		t.Fatal("不应启用其他站点独有的商品")
	}
	req.Enabled = false
	growthCheck(t, svc.SavePlan(ctx, req))
	admin, err := svc.Admin(ctx, &subscriptiondto.ListReq{ProjectID: f.projectID, SiteID: otherSite})
	growthCheck(t, err)
	if len(admin.Plans) != 1 || admin.Plans[0].Enabled {
		t.Fatal("应允许保留停用计划")
	}
	req.ID, req.Version, req.Enabled = admin.Plans[0].ID, admin.Plans[0].Version, true
	if err := svc.SavePlan(ctx, req); err == nil {
		t.Fatal("编辑重新启用时也应检查投放")
	}
	for _, tc := range []struct {
		site string
		want map[string]bool
	}{
		{site, map[string]bool{v: true}},
		{otherSite, map[string]bool{}},
		{"", map[string]bool{v: true, other: true}},
	} {
		rows, err := f.orders.LookupOrderVariants(ctx, &orderdto.OrderVariantLookupQuery{Project: f.projectID, SiteID: tc.site})
		growthCheck(t, err)
		for _, r := range rows {
			if !tc.want[r.VariantID] {
				t.Fatalf("站点 %q 出现范围外的规格 %s", tc.site, r.VariantID)
			}
			delete(tc.want, r.VariantID)
		}
		if len(tc.want) > 0 {
			t.Fatalf("站点 %q 缺少候选 %v", tc.site, tc.want)
		}
	}
}
