package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipmodel "go_wp/internal/module/membership/model"
	membershipservice "go_wp/internal/module/membership/service"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/public/test/support"
	"gorm.io/gorm"
	"sync"
	"testing"
	"time"
)

type memberProjects string

func (p memberProjects) ListProjectIDs(context.Context) ([]string, error) {
	return []string{string(p)}, nil
}
func (p memberProjects) Exists(_ context.Context, id string) (bool, error) {
	return id == string(p), nil
}

type memberUsers struct{}

func (memberUsers) GetBasic(_ context.Context, id uint64) (*usercontract.CustomerBasic, error) {
	if id == 999 {
		return nil, nil
	}
	return &usercontract.CustomerBasic{ID: id}, nil
}

type memberStats struct {
	mu      sync.Mutex
	value   map[int]map[uint64]membershipcontract.PurchaseStats
	err     error
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *memberStats) PurchaseStatsByUserTx(_ context.Context, _ *gorm.DB, _ string, q membershipcontract.PurchaseStatsQuery) (map[int]map[uint64]membershipcontract.PurchaseStats, error) {
	if s.started != nil {
		s.once.Do(func() { close(s.started); <-s.release })
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	out := map[int]map[uint64]membershipcontract.PurchaseStats{}
	for _, days := range q.WindowDays {
		out[days] = map[uint64]membershipcontract.PurchaseStats{}
		for id, fact := range s.value[days] {
			out[days][id] = fact
		}
	}
	return out, nil
}
func (s *memberStats) set(days int, id uint64, value membershipcontract.PurchaseStats) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.value == nil {
		s.value = map[int]map[uint64]membershipcontract.PurchaseStats{}
	}
	if s.value[days] == nil {
		s.value[days] = map[uint64]membershipcontract.PurchaseStats{}
	}
	s.value[days][id] = value
}
func newMemberLifecycle(t *testing.T) (*gorm.DB, *membershipservice.Service, string, *memberStats, int64) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	project := uuid.NewString()
	support.SeedProjectRow(t, db, project, "会员生命周期")
	svc := membershipservice.NewService(db, memberProjects(project), memberUsers{})
	stats := &memberStats{}
	svc.Link(membershipservice.LinkDeps{Purchases: stats})
	def, e := svc.CreateTier(t.Context(), &membershipdto.CreateTierReq{ProjectID: project, Name: "普通", IsDefault: true})
	if e != nil {
		t.Fatal(e)
	}
	return db, svc, project, stats, def.ID
}
func readMemberAssignment(t *testing.T, db *gorm.DB, project string, id uint64) membershipmodel.AssignmentEntity {
	t.Helper()
	var row membershipmodel.AssignmentEntity
	if e := db.Where("project_id=? AND user_id=?", project, id).First(&row).Error; e != nil {
		t.Fatal(e)
	}
	return row
}
func TestMembershipLifecyclePersistsExpiryAndRefundDowngrades(t *testing.T) {
	db, svc, project, stats, def := newMemberLifecycle(t)
	ctx := t.Context()
	gold, e := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: project, Name: "黄金", SortOrder: 2, AutoUpgrade: true, ThresholdAmount: 10000, ThresholdOrders: 3, WindowDays: 30, RuleMode: "all", ValidityDays: 30, DowngradePolicy: "expiry"})
	if e != nil {
		t.Fatal(e)
	}
	stats.set(0, 7, membershipcontract.PurchaseStats{Amount: 999999, Orders: 99})
	stats.set(30, 7, membershipcontract.PurchaseStats{Amount: 10000, Orders: 2})
	got, e := svc.Resolve(ctx, project, 7)
	if e != nil || got.TierID != def {
		t.Fatalf("all未达订单门槛 %v %v", got, e)
	}
	stats.set(30, 7, membershipcontract.PurchaseStats{Amount: 10000, Orders: 3})
	got, e = svc.Resolve(ctx, project, 7)
	if e != nil || got.TierID != gold.ID || got.ExpiresAt == nil {
		t.Fatalf("升级 %v %v", got, e)
	}
	first := readMemberAssignment(t, db, project, 7)
	stats.set(30, 7, membershipcontract.PurchaseStats{})
	got, e = svc.Resolve(ctx, project, 7)
	kept := readMemberAssignment(t, db, project, 7)
	if e != nil || got.TierID != gold.ID || !kept.ExpiresAt.Equal(*first.ExpiresAt) {
		t.Fatal("退款后保级或固定有效期失效", got, e)
	}
	past := time.Now().Add(-time.Minute)
	if e = db.Model(&membershipmodel.AssignmentEntity{}).Where("project_id=? AND user_id=?", project, 7).Update("expires_at", past).Error; e != nil {
		t.Fatal(e)
	}
	got, e = svc.Resolve(ctx, project, 7)
	if e != nil || got.TierID != def || !got.IsDefaultTier || got.ExpiresAt != nil {
		t.Fatal("到期应持久降级至默认", got, e)
	}
	if row := readMemberAssignment(t, db, project, 7); row.TierID != got.TierID {
		t.Fatal("返回身份与数据库不一致")
	}
	anyMode := "any"
	immediate := "immediate"
	_, e = svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{ProjectID: project, TierID: gold.ID, RuleMode: &anyMode, DowngradePolicy: &immediate})
	if e != nil {
		t.Fatal(e)
	}
	stats.set(30, 7, membershipcontract.PurchaseStats{Orders: 3})
	got, e = svc.Resolve(ctx, project, 7)
	if e != nil || got.TierID != gold.ID {
		t.Fatal("any订单达标应升级", got, e)
	}
	stats.set(30, 7, membershipcontract.PurchaseStats{})
	got, e = svc.Resolve(ctx, project, 7)
	if e != nil || got.TierID != def {
		t.Fatal("立即降级未反映退款", got, e)
	}
	// 手工指定可以永久保留，解除后必须在同一事务立即回到自动结果。
	_, e = svc.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: project, UserID: 7, TierID: gold.ID})
	if e != nil {
		t.Fatal(e)
	}
	stats.err = errors.New("stats failed")
	if e = svc.UnlockManual(ctx, &membershipdto.UnlockManualReq{ProjectID: project, UserID: 7}); e == nil {
		t.Fatal("统计失败不可声称解锁成功")
	}
	if row := readMemberAssignment(t, db, project, 7); row.Source != "manual" || row.TierID != gold.ID {
		t.Fatal("失败后手工身份没有回滚")
	}
	stats.err = nil
	if e = svc.UnlockManual(ctx, &membershipdto.UnlockManualReq{ProjectID: project, UserID: 7}); e != nil {
		t.Fatal(e)
	}
	if row := readMemberAssignment(t, db, project, 7); row.Source != "auto" || row.TierID != def {
		t.Fatal("解除手工应立即重算")
	}
	expires := time.Now().Add(time.Hour)
	if _, e = svc.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: project, UserID: 7, TierID: gold.ID, ExpiresAt: &expires}); e != nil {
		t.Fatal(e)
	}
	if e = db.Model(&membershipmodel.AssignmentEntity{}).Where("project_id=? AND user_id=?", project, 7).Update("expires_at", past).Error; e != nil {
		t.Fatal(e)
	}
	got, e = svc.Resolve(ctx, project, 7)
	if e != nil || got.Source != "auto" || got.TierID != def {
		t.Fatal("手工过期必须恢复自动", got, e)
	}
	for _, call := range []func() error{func() error {
		_, e := svc.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: project, UserID: 999, TierID: gold.ID})
		return e
	}, func() error { _, e := svc.Resolve(ctx, project, 999); return e }} {
		if e = call(); e == nil {
			t.Fatal("不存在客户不可创建会员归属")
		}
	}
	var missing int64
	db.Model(&membershipmodel.AssignmentEntity{}).Where("project_id=? AND user_id=999", project).Count(&missing)
	if missing != 0 {
		t.Fatal("错误请求留下归属")
	}
}
func TestMembershipConcurrentFirstResolveReturnsActualManualAssignment(t *testing.T) {
	db, svc, project, stats, _ := newMemberLifecycle(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	automatic, e := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: project, Name: "自动", AutoUpgrade: true, ThresholdOrders: 1})
	if e != nil {
		t.Fatal(e)
	}
	manual, e := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: project, Name: "仅手工", SortOrder: 2})
	if e != nil {
		t.Fatal(e)
	}
	stats.set(0, 17, membershipcontract.PurchaseStats{Orders: 1})
	stats.started = make(chan struct{})
	stats.release = make(chan struct{})
	type result struct {
		value *membershipcontract.Membership
		err   error
	}
	done := make(chan result, 1)
	go func() { v, e := svc.Resolve(ctx, project, 17); done <- result{v, e} }()
	select {
	case <-stats.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, e = svc.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: project, UserID: 17, TierID: manual.ID}); e != nil {
		close(stats.release)
		t.Fatal(e)
	}
	close(stats.release)
	select {
	case got := <-done:
		if got.err != nil || got.value.TierID != manual.ID || got.value.Source != "manual" {
			t.Fatalf("Resolve不能返回未落库自动档%d: %+v %v", automatic.ID, got.value, got.err)
		}
	case <-ctx.Done():
		t.Fatal("Resolve与手工锁竞争未完成", ctx.Err())
	}
	row := readMemberAssignment(t, db, project, 17)
	if row.TierID != manual.ID || row.Source != "manual" {
		t.Fatal("并发手工被自动覆盖")
	}
}
func TestMembershipPermanentToFiniteAndDefaultFilter(t *testing.T) {
	db, svc, project, stats, def := newMemberLifecycle(t)
	ctx := t.Context()
	tier, e := svc.CreateTier(ctx, &membershipdto.CreateTierReq{ProjectID: project, Name: "订单会员", AutoUpgrade: true, ThresholdOrders: 1})
	if e != nil {
		t.Fatal(e)
	}
	stats.set(0, 8, membershipcontract.PurchaseStats{Orders: 1})
	if _, e = svc.Resolve(ctx, project, 8); e != nil {
		t.Fatal(e)
	}
	before := readMemberAssignment(t, db, project, 8)
	if before.ExpiresAt != nil {
		t.Fatal("原等级应永久")
	}
	days := 10
	if _, e = svc.UpdateTier(ctx, &membershipdto.UpdateTierReq{ProjectID: project, TierID: tier.ID, ValidityDays: &days}); e != nil {
		t.Fatal(e)
	}
	start := time.Now()
	if _, e = svc.Resolve(ctx, project, 8); e != nil {
		t.Fatal(e)
	}
	after := readMemberAssignment(t, db, project, 8)
	if after.ExpiresAt == nil || after.ExpiresAt.Before(start.Add(10*24*time.Hour-time.Second)) {
		t.Fatal("永久改有限应从评估时点生效")
	}
	want := *after.ExpiresAt
	if _, e = svc.Resolve(ctx, project, 8); e != nil {
		t.Fatal(e)
	}
	after = readMemberAssignment(t, db, project, 8)
	if !after.ExpiresAt.Equal(want) {
		t.Fatal("重复读取不能滑动有效期")
	}
	filter, e := svc.FilterUserIDs(ctx, project, []int64{def})
	if e != nil || filter.IncludeUserIDs != nil || len(filter.ExcludeUserIDs) != 1 || filter.ExcludeUserIDs[0] != 8 {
		t.Fatalf("默认等级必须包含无归属客户并排除非默认 %+v %v", filter, e)
	}
	filter, e = svc.FilterUserIDs(ctx, project, []int64{tier.ID})
	if e != nil || len(filter.IncludeUserIDs) != 1 || filter.IncludeUserIDs[0] != 8 {
		t.Fatalf("非默认筛选 %+v %v", filter, e)
	}
}

type pooledMemberUsers struct{ db *gorm.DB }

func (u pooledMemberUsers) GetBasic(ctx context.Context, id uint64) (*usercontract.CustomerBasic, error) {
	var row usercontract.CustomerBasic
	if err := u.db.WithContext(ctx).Raw("SELECT ?::bigint AS id", id).Scan(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}
func TestMembershipFirstResolveUsesSingleConnectionPool(t *testing.T) {
	db, _, project, _, def := newMemberLifecycle(t)
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	svc := membershipservice.NewService(db, memberProjects(project), pooledMemberUsers{db: db})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	got, e := svc.Resolve(ctx, project, 31)
	if e != nil || got.TierID != def {
		t.Fatalf("单连接池首次Resolve不可嵌套借连接: %+v %v", got, e)
	}
}
