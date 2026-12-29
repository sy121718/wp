package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	loyaltydto "go_wp/internal/module/loyalty/dto"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	ordercontract "go_wp/internal/module/order/contract"
	orderservice "go_wp/internal/module/order/service"
	projectcontract "go_wp/internal/module/project/contract"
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
	orders := orderservice.NewService(orderservice.ServiceDeps{Features: projects, DB: db, Projects: projects})
	source := &rewardSource{RewardOrderPort: orders, facts: map[uint64]ordercontract.BenefitOrderFact{}}
	if err := db.Table("sites").Where("project_id=? AND id=?", p.ID, list[0].ID).Update("status", projectdto.SiteStatusActive).Error; err != nil {
		t.Fatal(err)
	}
	support.EnableFeatures(t, db, p.ID, list[0].ID, projectcontract.FeatureLoyalty)
	if err := projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	svc := loyaltyservice.NewService(db, source, projects, sites)
	policy := &loyaltydto.PolicyReq{ScopeReq: loyaltydto.ScopeReq{ProjectID: p.ID, SiteID: list[0].ID}, Enabled: true, Currency: "CNY", EarnPer100: 10, MaxOrderPoints: 1000, MaxBalance: 1000, ExpiryDays: 30, RedeemMin: 1, RedeemMax: 1000, CentsPerPoint: 1, CouponDays: 30}
	if err := svc.SavePolicy(t.Context(), policy); err != nil {
		t.Fatal(err)
	}
	return &fixture{source: source, db: db, svc: svc, orders: orders, projects: projects, sites: sites, project: p.ID, site: list[0].ID, user: user.ID, policy: policy}
}
func (f *fixture) fact(id uint64, basis int64) ordercontract.BenefitOrderFact {
	now := time.Now().UTC()
	return ordercontract.BenefitOrderFact{ConsumerMask: int64(projectcontract.FeatureLoyalty), ProjectID: f.project, SourceSiteID: f.site, OrderID: id, AuthenticatedUserID: f.user, Currency: "CNY", Basis: basis, Total: basis, PaidAt: &now, Revision: 1, Status: "paid", CreateTime: now}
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

// 同工程启停不能让停用站点进入到期批次，也不能在开启后补发停用期间订单。
func TestLoyaltySiteOptOutAndReactivationPG(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	other, err := f.sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.project, Code: "optional", Name: "同工程分站", PrimaryDomain: "optional.example.test"})
	check(err)
	check(f.db.Table("sites").Where("project_id=? AND id=?", f.project, other.ID).Update("status", projectdto.SiteStatusActive).Error)
	support.EnableFeatures(t, f.db, f.project, other.ID, projectcontract.FeatureLoyalty)
	check(f.projects.ReloadFeatures(ctx))
	policy := *f.policy
	policy.SiteID = other.ID
	check(f.svc.SavePolicy(ctx, &policy))
	first, second := f.fact(10, 100), f.fact(11, 100)
	second.SourceSiteID = other.ID
	check(f.apply(ctx, first))
	check(f.apply(ctx, second))
	check(f.db.Table("loyalty_lots").Where("project_id=?", f.project).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	check(f.db.Table("sites").Where("project_id=? AND id=?", f.project, other.ID).Update("feature_mask", 0).Error)
	check(f.projects.ReloadFeatures(ctx))
	if err := f.svc.SavePolicy(ctx, &policy); err == nil {
		t.Fatal("站点关闭后不得修改积分策略")
	}
	if _, err := f.svc.Workspace(ctx, &policy.ScopeReq, f.user, false); err == nil {
		t.Fatal("站点关闭后不得访问积分明细")
	}
	admin, err := f.svc.Workspace(ctx, &loyaltydto.ScopeReq{}, 0, true)
	check(err)
	if len(admin.Sites) != 1 || admin.Sites[0].ID != f.site || !admin.Sites[0].IsDefault {
		t.Fatalf("积分管理页范围 %v", admin.Sites)
	}
	check(f.svc.ExpireDue(ctx, f.project))
	if f.balance(t) != 0 {
		t.Fatal("启用站点的积分必须正常到期")
	}
	support.EnableFeatures(t, f.db, f.project, other.ID, projectcontract.FeatureLoyalty)
	check(f.projects.ReloadFeatures(ctx))
	skipped := f.fact(12, 200)
	skipped.SourceSiteID, skipped.ConsumerMask = other.ID, int64(projectcontract.FeatureGiftCard)
	check(f.apply(ctx, skipped))
	view, err := f.svc.Workspace(ctx, &policy.ScopeReq, f.user, false)
	check(err)
	if view.Account.Balance != 10 {
		t.Fatalf("停用期错误发分或扣分，当前余额 %d", view.Account.Balance)
	}
	check(f.svc.ExpireDue(ctx, f.project))
	view, err = f.svc.Workspace(ctx, &policy.ScopeReq, f.user, false)
	check(err)
	if view.Account.Balance != 0 {
		t.Fatal("恢复启用后未继续到期处理")
	}
}

// 兑换按工程、站点和用户锁定批次。匹配索引键而非索引名，避免依赖小样本下的扫描方式。
func TestLotLockHasAccountIndex(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	var covered bool
	err := db.Raw(`SELECT EXISTS (
		SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
		JOIN pg_am a ON a.oid = c.relam
		WHERE i.indrelid = 'public.loyalty_lots'::regclass AND a.amname = 'btree'
		  AND i.indisvalid AND i.indisready AND i.indpred IS NULL AND i.indnkeyatts >= 3
		  AND pg_get_indexdef(i.indexrelid, 1, true) = 'project_id'
		  AND pg_get_indexdef(i.indexrelid, 2, true) = 'site_id'
		  AND pg_get_indexdef(i.indexrelid, 3, true) = 'user_id'
	)`).Scan(&covered).Error
	if err != nil {
		t.Fatal(err)
	}
	if !covered {
		t.Fatal("积分批次缺少按工程、站点、用户检索的索引")
	}
}
