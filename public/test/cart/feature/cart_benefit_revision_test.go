package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	loyaltydto "go_wp/internal/module/loyalty/dto"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectservice "go_wp/internal/module/project/service"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/public/test/support"
	"testing"
)

type failBenefitConfirmation struct {
	ordercontract.RewardOrderPort
	fail bool
}

func (p *failBenefitConfirmation) ConfirmBenefitFacts(ctx context.Context, project, consumer string, versions []ordercontract.BenefitRevision) error {
	if p.fail {
		p.fail = false
		return errors.New("隔离注入：域提交后确认前中断")
	}
	return p.RewardOrderPort.ConfirmBenefitFacts(ctx, project, consumer, versions)
}
func TestBenefitConsumersChangedRevisionAndOldRefundPG(t *testing.T) {
	f := cartFixtureOnDB(t, support.NewMigratedPGTestDB(t), offlineGateway{})
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	product, variant := f.addProduct(t, "权益水位商品", 10, 500)
	sites := projectservice.NewSiteService(f.db, nil)
	siteID := f.publishCartProducts(t, "benefit-revision.example.test", product)
	site, err := sites.GetSite(ctx, f.projectID, siteID)
	check(err)
	buyer := usermodel.UserEntity{Username: "revision-buyer", Email: "revision@example.test", Status: 1}
	check(f.db.Create(&buyer).Error)
	loyalty := loyaltyservice.NewService(f.db, f.orders, f.projects, sites)
	scope := loyaltydto.ScopeReq{ProjectID: f.projectID, SiteID: site.ID}
	check(loyalty.SavePolicy(ctx, &loyaltydto.PolicyReq{ScopeReq: scope, Enabled: true, Currency: "CNY", EarnPer100: 10, MaxOrderPoints: 1000, MaxBalance: 10000, ExpiryDays: 30, RedeemMin: 1, RedeemMax: 1000, CentsPerPoint: 1, CouponDays: 30}))
	var old uint64
	for i := range 151 {
		created, err := f.orders.CreateOrder(ctx, &orderdto.CreateOrderReq{ProjectID: f.projectID, SourceSiteID: site.ID, CustomerEmail: buyer.Email, CustomerName: "真实测试买家", CustomerPhone: "123", UserID: &buyer.ID, AuthenticatedUserID: &buyer.ID, CheckoutActorKey: "authenticated-buyer", RequestID: uuid.NewString(), PaymentMethod: "bacs", Shipping: orderdto.OrderAddress{Name: "买家", Phone: "123", Address: "测试地址"}, Items: []orderdto.OrderItemReq{{VariantID: variant, Quantity: 1}}})
		check(err)
		if i == 0 {
			old = created.ID
			_, err = f.orders.PayOrder(ctx, &orderdto.PayOrderReq{OrderID: old, PaymentMethod: "manual", TransactionID: uuid.NewString()})
			check(err)
		}
	}
	check(loyalty.SyncPending(ctx, f.projectID))
	check(loyalty.SyncPending(ctx, f.projectID))
	pending, err := f.orders.PendingBenefitFacts(ctx, f.projectID, ordercontract.BenefitLoyalty, 200)
	check(err)
	if len(pending) != 0 {
		t.Fatalf("已应用151条事实不应再重扫: %d", len(pending))
	}
	affiliate, err := f.orders.PendingBenefitFacts(ctx, f.projectID, ordercontract.BenefitAffiliate, 200)
	check(err)
	if len(affiliate) != 151 {
		t.Fatalf("积分确认不得推进推广消费水位: %d", len(affiliate))
	}
	versions := make([]ordercontract.BenefitRevision, len(affiliate))
	for i, fact := range affiliate {
		versions[i] = ordercontract.BenefitRevision{OrderID: fact.OrderID, Revision: fact.Revision}
	}
	check(f.orders.ConfirmBenefitFacts(ctx, f.projectID, ordercontract.BenefitAffiliate, versions))
	check(f.orders.RefundNoReturn(ctx, &orderdto.RefundNoReturnReq{ProjectID: f.projectID, OrderID: old, Amount: 5, Reason: "旧单部分退款"}))
	pending, err = f.orders.PendingBenefitFacts(ctx, f.projectID, ordercontract.BenefitLoyalty, 200)
	check(err)
	if len(pending) != 1 || pending[0].OrderID != old || pending[0].Refunded != 500 {
		t.Fatalf("旧单退款应直接成为唯一变更，不越过150条历史扫描: %+v", pending)
	}
	stale := ordercontract.BenefitRevision{OrderID: old, Revision: pending[0].Revision}
	failed := loyaltyservice.NewService(f.db, &failBenefitConfirmation{RewardOrderPort: f.orders, fail: true}, f.projects, sites)
	if err := failed.SyncPending(ctx, f.projectID); err == nil {
		t.Fatal("确认失败不能吞掉")
	}
	check(loyalty.SyncPending(ctx, f.projectID))
	view, err := loyalty.Workspace(ctx, &scope, buyer.ID, false)
	check(err)
	if view.Account.Balance != 50 || len(view.Entries) != 2 {
		t.Fatalf("重启重放不能重复冲正: %+v %+v", view.Account, view.Entries)
	}
	check(f.orders.RefundNoReturn(ctx, &orderdto.RefundNoReturnReq{ProjectID: f.projectID, OrderID: old, Amount: 2, Reason: "并发新退款"}))
	check(f.orders.ConfirmBenefitFacts(ctx, f.projectID, ordercontract.BenefitLoyalty, []ordercontract.BenefitRevision{stale}))
	pending, err = f.orders.PendingBenefitFacts(ctx, f.projectID, ordercontract.BenefitLoyalty, 200)
	check(err)
	if len(pending) != 1 || pending[0].Revision <= stale.Revision {
		t.Fatal("旧版本确认不能吞掉新版本退款")
	}
	check(loyalty.SyncPending(ctx, f.projectID))
	view, err = loyalty.Workspace(ctx, &scope, buyer.ID, false)
	check(err)
	if view.Account.Balance != 30 || len(view.Entries) != 3 {
		t.Fatalf("累计退款应只撤销70积分: %+v %+v", view.Account, view.Entries)
	}
	affiliate, err = f.orders.PendingBenefitFacts(ctx, f.projectID, ordercontract.BenefitAffiliate, 200)
	check(err)
	if len(affiliate) != 1 || affiliate[0].OrderID != old {
		t.Fatal("两个域必须分别消费旧单新版本")
	}
	all, err := f.orders.ListBenefitFacts(ctx, f.projectID, 0, 200)
	check(err)
	if len(all) != 151 {
		t.Fatal("原有只读ListBenefitFacts行为不变")
	}
}
