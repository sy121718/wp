package feature

import (
	"context"
	"github.com/google/uuid"
	affiliatedto "go_wp/internal/module/affiliate/dto"
	affiliateservice "go_wp/internal/module/affiliate/service"
	ordercontract "go_wp/internal/module/order/contract"
	orderservice "go_wp/internal/module/order/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
	"gorm.io/gorm"
	"sync"
	"testing"
	"time"
)

type benefitSource struct {
	ordercontract.BenefitConsumerPort
	mu    sync.RWMutex
	facts map[uint64]ordercontract.BenefitOrderFact
}

func (p *benefitSource) LockBenefitFactsTx(_ context.Context, _ *gorm.DB, project string, ids []uint64) ([]ordercontract.BenefitOrderFact, error) {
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
	source                      *benefitSource
	db                          *gorm.DB
	svc                         *affiliateservice.Service
	project, site, member, code string
	seller, buyer               uint64
	projects                    *projectservice.Service
	sites                       *projectservice.SiteService
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	projects := projectservice.NewService(db)
	p, err := projects.Create(t.Context(), &projectdto.CreateReq{Name: "推广对账隔离工程"})
	if err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	list, err := sites.ListSites(t.Context(), p.ID)
	if err != nil || len(list) == 0 {
		t.Fatal(err)
	}
	seller := usermodel.UserEntity{Username: "affiliate-owner", Email: "owner@example.test", Status: 1}
	buyer := usermodel.UserEntity{Username: "real-buyer", Email: "buyer@example.test", Status: 1}
	if err := db.Create(&seller).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&buyer).Error; err != nil {
		t.Fatal(err)
	}
	source := &benefitSource{BenefitConsumerPort: orderservice.NewService(orderservice.ServiceDeps{Features: projects, DB: db}), facts: map[uint64]ordercontract.BenefitOrderFact{}}
	if err := db.Table("sites").Where("project_id=? AND id=?", p.ID, list[0].ID).Update("status", projectdto.SiteStatusActive).Error; err != nil {
		t.Fatal(err)
	}
	support.EnableFeatures(t, db, p.ID, list[0].ID, projectcontract.FeatureAffiliate)
	if err := projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	svc := affiliateservice.NewService(db, source, projects, sites)
	req := &affiliatedto.ProgramReq{ScopeReq: affiliatedto.ScopeReq{ProjectID: p.ID, SiteID: list[0].ID}, Enabled: true, RateBP: 1000, HoldDays: 0, WindowDays: 30}
	if err := svc.SaveProgram(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if err := svc.Join(t.Context(), p.ID, list[0].ID, seller.ID); err != nil {
		t.Fatal(err)
	}
	view, err := svc.Workspace(t.Context(), &req.ScopeReq, seller.ID, false)
	if err != nil || len(view.Members) != 1 {
		t.Fatalf("推广申请未落库: %+v %v", view, err)
	}
	member := view.Members[0]
	if err := svc.SetMember(t.Context(), &affiliatedto.MemberReq{ScopeReq: req.ScopeReq, ID: member.ID, Status: "approved"}); err != nil {
		t.Fatal(err)
	}
	return &fixture{source: source, db: db, svc: svc, project: p.ID, site: list[0].ID, seller: seller.ID, buyer: buyer.ID, member: member.ID, code: member.Code, projects: projects, sites: sites}
}
func (f *fixture) fact(t *testing.T, id uint64, actorKey string) ordercontract.BenefitOrderFact {
	t.Helper()
	visit, err := f.svc.Track(t.Context(), f.project, f.site, actorKey, f.code, f.buyer)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	return ordercontract.BenefitOrderFact{ConsumerMask: int64(projectcontract.FeatureAffiliate), OrderID: id, OrderNo: "AFF-" + uuid.NewString(), ProjectID: f.project, SourceSiteID: f.site, AuthenticatedUserID: f.buyer, AcquisitionID: visit.ID, ActorHash: visit.ActorHash, PaidAt: &now, CreateTime: now, Currency: "CNY", Basis: 10000, Total: 11000, Revision: 1, Status: "paid"}
}

// 订单读口是假事实源，佣金/调整/结算均真实落隔离PG；跨域回归另走正式订单。
func (f *fixture) apply(ctx context.Context, fact ordercontract.BenefitOrderFact) error {
	f.source.mu.Lock()
	f.source.facts[fact.OrderID] = fact
	f.source.mu.Unlock()
	return f.svc.ApplyOrder(ctx, fact)
}
func (f *fixture) view(t *testing.T) *affiliateservice.Workspace {
	t.Helper()
	view, err := f.svc.Workspace(t.Context(), &affiliatedto.ScopeReq{ProjectID: f.project, SiteID: f.site}, f.seller, false)
	if err != nil {
		t.Fatal(err)
	}
	return view
}
func (f *fixture) settlement() *affiliatedto.SettlementReq {
	return &affiliatedto.SettlementReq{ScopeReq: affiliatedto.ScopeReq{ProjectID: f.project, SiteID: f.site}, ID: uuid.NewString(), AffiliateID: f.member, Currency: "CNY", Reference: "隔离测试对账，不真实打款", Confirmed: true}
}
func TestAffiliateReplayRefundAndReconciledDebtPG(t *testing.T) {
	f := newFixture(t)
	ctx := actor.WithActor(t.Context(), actor.Actor{ID: 1, Name: "test-admin"})
	first := f.fact(t, 1, "buyer-session")
	for range 2 {
		if err := f.apply(ctx, first); err != nil {
			t.Fatal(err)
		}
	}
	req := f.settlement()
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- f.svc.Settle(actor.WithActor(context.Background(), actor.Actor{ID: 1}), req)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	view := f.view(t)
	if len(view.Settlements) != 1 || view.Settlements[0].Amount != 1000 || len(view.Events) != 1 {
		t.Fatalf("重复同步/结算不得重复记账: %+v", view)
	}
	// 暂停推广人不撤销已登记对账；同一请求仍应返回既有成功结果，新的操作被拒。
	memberReq := &affiliatedto.MemberReq{ScopeReq: req.ScopeReq, ID: f.member, Status: "paused"}
	if err := f.svc.SetMember(ctx, memberReq); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Settle(ctx, req); err != nil {
		t.Fatalf("暂停后已完成请求重放: %v", err)
	}
	if err := f.svc.Settle(ctx, f.settlement()); err == nil {
		t.Fatal("暂停推广人不得新增对账")
	}
	memberReq.Status = "approved"
	if err := f.svc.SetMember(ctx, memberReq); err != nil {
		t.Fatal(err)
	}
	first.Revision = 2
	first.Refunded = 5500
	if err := f.apply(ctx, first); err != nil {
		t.Fatal(err)
	}
	view = f.view(t)
	if len(view.Balances) != 1 || view.Balances[0].Payable != -500 {
		t.Fatalf("退款必须保留历史结算并产生负调整: %+v", view.Balances)
	}
	second := f.fact(t, 2, "buyer-session")
	if err := f.apply(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Settle(ctx, f.settlement()); err != nil {
		t.Fatal(err)
	}
	view = f.view(t)
	var reconciled int64
	for _, s := range view.Settlements {
		reconciled += s.Amount
	}
	if reconciled != 1500 || view.Balances[0].Payable != 0 {
		t.Fatalf("正负调整应对平：已对账=%d 余额=%+v", reconciled, view.Balances)
	}
	first.Revision = 3
	first.Status = "refunded"
	first.Refunded = 11000
	if err := f.apply(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := f.apply(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Settle(ctx, f.settlement()); err == nil {
		t.Fatal("负结转不能登记正数结算")
	}
	view = f.view(t)
	if len(view.Settlements) != 2 || view.Balances[0].Payable != -500 || len(view.Events) != 4 {
		t.Fatalf("终态退款重放不能覆盖对账或丢调整: %+v", view)
	}
	var items []struct{ Amount int64 }
	if err := f.db.Table("affiliate_settlement_items").Select("amount").Find(&items).Error; err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, item := range items {
		sum += item.Amount
	}
	if sum != reconciled {
		t.Fatal("结算明细与账头不守恒")
	}
}
func TestAffiliateAttributionIsolationHoldAndSelfPurchasePG(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	if _, err := f.svc.Track(ctx, f.project, f.site, "owner-session", f.code, f.seller); err == nil {
		t.Fatal("推广人不能给本人归因")
	}
	fact := f.fact(t, 10, "buyer-identity")
	wrong := fact
	wrong.OrderID = 11
	wrong.ActorHash = "forged-other-session"
	if err := f.apply(ctx, wrong); err != nil {
		t.Fatal(err)
	}
	self := fact
	self.OrderID = 12
	self.AuthenticatedUserID = f.seller
	if err := f.apply(ctx, self); err != nil {
		t.Fatal(err)
	}
	guest := fact
	guest.OrderID = 13
	guest.AuthenticatedUserID = 0
	if err := f.apply(ctx, guest); err != nil {
		t.Fatal(err)
	}
	other, err := f.sites.CreateSite(ctx, &projectdto.SiteCreateReq{ProjectID: f.project, Code: "other", Name: "推广另站", PrimaryDomain: "affiliate-other.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Track(ctx, f.project, other.ID, "other", f.code, f.buyer); err == nil {
		t.Fatal("未开启推广的站点不应记录归因")
	}
	support.EnableFeatures(t, f.db, f.project, other.ID, projectcontract.FeatureAffiliate)
	if err := f.projects.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	cross := fact
	cross.OrderID = 14
	cross.SourceSiteID = other.ID
	if err := f.apply(ctx, cross); err != nil {
		t.Fatal(err)
	}
	if len(f.view(t).Commissions) != 0 {
		t.Fatal("伪造会话/本人/匿名/跨站订单不得计佣")
	}
	if err := f.svc.SaveProgram(ctx, &affiliatedto.ProgramReq{ScopeReq: affiliatedto.ScopeReq{ProjectID: f.project, SiteID: f.site}, Enabled: true, RateBP: 1000, HoldDays: 30, WindowDays: 30}); err != nil {
		t.Fatal(err)
	}
	if err := f.apply(ctx, fact); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Settle(actor.WithActor(ctx, actor.Actor{ID: 1}), f.settlement()); err == nil {
		t.Fatal("确认期未满不得结算")
	}
	if view := f.view(t); len(view.Commissions) != 1 || view.Commissions[0].Confirmed || view.Balances[0].Payable != 0 || view.Balances[0].Pending != 1000 {
		t.Fatalf("待确认状态必须真实: %+v", view)
	}
	if err := f.svc.Settle(ctx, f.settlement()); err == nil {
		t.Fatal("没有可信操作人不能记对账")
	}
}
