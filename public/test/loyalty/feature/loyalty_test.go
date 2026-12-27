package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	loyaltydto "go_wp/internal/module/loyalty/dto"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	ordercontract "go_wp/internal/module/order/contract"
	orderservice "go_wp/internal/module/order/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/public/test/support"
	"gorm.io/gorm"
	"sync"
	"testing"
	"time"
)

type rewardSource struct {
	ordercontract.RewardOrderPort
	mu    sync.RWMutex
	facts map[uint64]ordercontract.BenefitOrderFact
}

func (p *rewardSource) LockBenefitFactsTx(_ context.Context, _ *gorm.DB, project string, ids []uint64) ([]ordercontract.BenefitOrderFact, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]ordercontract.BenefitOrderFact, 0, len(ids))
	for _, id := range ids {
		if f, ok := p.facts[id]; ok && f.ProjectID == project {
			out = append(out, f)
		}
	}
	return out, nil
}

type fixture struct {
	source        *rewardSource
	db            *gorm.DB
	svc           *loyaltyservice.Service
	orders        *orderservice.Service
	projects      *projectservice.Service
	sites         *projectservice.SiteService
	project, site string
	user          uint64
	policy        *loyaltydto.PolicyReq
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	p, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "积分隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	list, err := sites.ListSites(t.Context(), p.ID)
	if err != nil || len(list) == 0 {
		t.Fatal(err)
	}
	user := usermodel.UserEntity{Username: "points-buyer", Email: "points@example.test", Status: 1}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	orders := orderservice.NewService(orderservice.ServiceDeps{DB: db, Projects: projects})
	source := &rewardSource{RewardOrderPort: orders, facts: map[uint64]ordercontract.BenefitOrderFact{}}
	svc := loyaltyservice.NewService(db, source, projects, sites)
	policy := &loyaltydto.PolicyReq{ScopeReq: loyaltydto.ScopeReq{ProjectID: p.ID, SiteID: list[0].ID}, Enabled: true, Currency: "CNY", EarnPer100: 10, MaxOrderPoints: 1000, MaxBalance: 1000, ExpiryDays: 30, RedeemMin: 1, RedeemMax: 1000, CentsPerPoint: 1, CouponDays: 30}
	if err := svc.SavePolicy(t.Context(), policy); err != nil {
		t.Fatal(err)
	}
	return &fixture{source: source, db: db, svc: svc, orders: orders, projects: projects, sites: sites, project: p.ID, site: list[0].ID, user: user.ID, policy: policy}
}
func (f *fixture) fact(id uint64, basis int64) ordercontract.BenefitOrderFact {
	now := time.Now().UTC()
	return ordercontract.BenefitOrderFact{ProjectID: f.project, SourceSiteID: f.site, OrderID: id, AuthenticatedUserID: f.user, Currency: "CNY", Basis: basis, Total: basis, PaidAt: &now, Revision: 1, Status: "paid", CreateTime: now}
}

// 用显式假订单读口隔离积分域的事务与失败注入；正式订单读口另由跨域151单回归验证。
func (f *fixture) apply(ctx context.Context, fact ordercontract.BenefitOrderFact) error {
	f.source.mu.Lock()
	f.source.facts[fact.OrderID] = fact
	f.source.mu.Unlock()
	return f.svc.ApplyOrder(ctx, fact)
}
func (f *fixture) balance(t *testing.T) int64 {
	t.Helper()
	view, err := f.svc.Workspace(t.Context(), &loyaltydto.ScopeReq{ProjectID: f.project, SiteID: f.site}, f.user, false)
	if err != nil {
		t.Fatal(err)
	}
	return view.Account.Balance
}
func TestLoyaltyConcurrentRedemptionRollbackAndScopePG(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	fact := f.fact(1, 1000)
	if err := f.apply(ctx, fact); err != nil {
		t.Fatal(err)
	}
	req := &loyaltydto.RedeemReq{ID: uuid.NewString(), Points: 60}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- f.svc.Redeem(context.Background(), f.project, f.site, f.user, req) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := f.balance(t); got != 40 {
		t.Fatalf("重放重复扣积分: %d", got)
	}
	var coupons, redemptions int64
	if err := f.db.Table("coupons").Where("project_id=?", f.project).Count(&coupons).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Table("loyalty_redemptions").Where("project_id=?", f.project).Count(&redemptions).Error; err != nil {
		t.Fatal(err)
	}
	if coupons != 1 || redemptions != 1 {
		t.Fatalf("兑换应只有一张券一次记录: %d %d", coupons, redemptions)
	}
	if err := f.svc.Redeem(ctx, f.project, f.site, 0, req); err == nil {
		t.Fatal("匿名不得兑换")
	}
	other, err := f.sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.project, Code: "other", Name: "同工程另站", PrimaryDomain: "points-other.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Redeem(ctx, f.project, other.ID, f.user, req); err == nil {
		t.Fatal("不得跨站重用兑换身份")
	}
	failed := loyaltyservice.NewService(f.db, failedRewardIssuer{RewardOrderPort: f.source}, f.projects, f.sites)
	if err := failed.Redeem(ctx, f.project, f.site, f.user, &loyaltydto.RedeemReq{ID: uuid.NewString(), Points: 20}); err == nil {
		t.Fatal("发行失败应返回真实失败")
	}
	if got := f.balance(t); got != 40 {
		t.Fatalf("发行失败没有回滚积分: %d", got)
	}
	if err := f.db.Table("coupons").Where("project_id=?", f.project).Count(&coupons).Error; err != nil {
		t.Fatal(err)
	}
	if coupons != 1 {
		t.Fatal("同事务新券未回滚")
	}
	if err := f.svc.SavePolicy(ctx, &loyaltydto.PolicyReq{Enabled: true}); err == nil {
		t.Fatal("写配置不得隐式选择工程/站点")
	}
}

type failedRewardIssuer struct{ ordercontract.RewardOrderPort }

func (p failedRewardIssuer) IssueCustomerRewardCouponTx(ctx context.Context, tx *gorm.DB, in *ordercontract.CustomerRewardCouponReq) (*ordercontract.CustomerRewardCoupon, error) {
	if _, err := p.RewardOrderPort.IssueCustomerRewardCouponTx(ctx, tx, in); err != nil {
		return nil, err
	}
	return nil, errors.New("隔离注入：券写后失败")
}
func TestLoyaltyCapRefundDebtExpiryAndReplayPG(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	first := f.fact(1, 10000)
	if err := f.apply(ctx, first); err != nil {
		t.Fatal(err)
	}
	zero := f.fact(2, 10000)
	if err := f.apply(ctx, zero); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Redeem(ctx, f.project, f.site, f.user, &loyaltydto.RedeemReq{ID: uuid.NewString(), Points: 600}); err != nil {
		t.Fatal(err)
	}
	f.policy.EarnPer100 = 100
	if err := f.svc.SavePolicy(ctx, f.policy); err != nil {
		t.Fatal(err)
	}
	zero.Revision = 2
	if err := f.apply(ctx, zero); err != nil {
		t.Fatal(err)
	}
	if got := f.balance(t); got != 400 {
		t.Fatalf("零奖励旧单不得因余额变化补发: %d", got)
	}
	first.Revision = 2
	first.Refunded = 10000
	first.Status = "refunded"
	if err := f.apply(ctx, first); err != nil {
		t.Fatal(err)
	}
	if got := f.balance(t); got != -600 {
		t.Fatalf("已兑积分退款须产生债务: %d", got)
	}
	f.policy.EarnPer100 = 10
	if err := f.svc.SavePolicy(ctx, f.policy); err != nil {
		t.Fatal(err)
	}
	next := f.fact(3, 10000)
	if err := f.apply(ctx, next); err != nil {
		t.Fatal(err)
	}
	if got := f.balance(t); got != 400 {
		t.Fatalf("新奖励须先抵债: %d", got)
	}
	// 用隔离夹具推进业务到期时刻，不改变系统时钟或真实客户数据。
	if err := f.db.Table("loyalty_lots").Where("project_id=? AND order_id=?", f.project, 3).Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ExpireDue(ctx, f.project); err != nil {
		t.Fatal(err)
	}
	if got := f.balance(t); got != 0 {
		t.Fatalf("已抵债积分不能到期再扣债: %d", got)
	}
	if err := f.apply(ctx, first); err != nil {
		t.Fatal(err)
	}
	if got := f.balance(t); got != 0 {
		t.Fatalf("退款重放重复冲正: %d", got)
	}
	if err := f.apply(ctx, zero); err != nil {
		t.Fatal(err)
	}
	if got := f.balance(t); got != 0 {
		t.Fatal("旧封顶单重新获奖")
	}
}
