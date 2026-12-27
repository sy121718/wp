package feature

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"testing"
	"time"

	membershipdto "go_wp/internal/module/membership/dto"
	membershipmodel "go_wp/internal/module/membership/model"
	membershipservice "go_wp/internal/module/membership/service"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/i18n"
	"go_wp/public/test/support"
)

type recalcProjects []string

type recalcUsers struct{}

func (recalcUsers) GetBasic(_ context.Context, id uint64) (*usercontract.CustomerBasic, error) {
	return &usercontract.CustomerBasic{ID: id}, nil
}

func (p recalcProjects) ListProjectIDs(context.Context) ([]string, error) { return p, nil }
func (p recalcProjects) Exists(_ context.Context, id string) (bool, error) {
	for _, v := range p {
		if v == id {
			return true, nil
		}
	}
	return false, nil
}

func TestRecalcUsesNetBaseCurrencyAndAutomaticMembers(t *testing.T) {
	ctx := t.Context()
	db, m, orders := newRangeFixture(t)
	a, b := uuid.NewString(), uuid.NewString()
	svc := membershipservice.NewService(db, recalcProjects{a, b}, recalcUsers{})
	svc.Link(membershipservice.LinkDeps{Purchases: orders})
	for i, id := range []string{a, b} {
		support.SeedProjectRow(t, db, id, id)
		for _, tier := range []map[string]any{
			{"project_id": id, "id": 10*i + 1, "name": "普通", "is_default": true},
			{"project_id": id, "id": 10*i + 2, "name": "金级", "threshold_amount": 7500, "sort_order": 1, "auto_upgrade": true},
		} {
			if err := db.Table("membership_tiers").Create(tier).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	create := func(table string, row map[string]any) {
		t.Helper()
		if err := db.Table(table).Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, fields := range []map[string]any{
		{"currency": "USD", "total": 1000, "base_total": 7200, "fx_rate": "7.2", "fx_base_code": "CNY"},
		{"currency": "CNY", "total": 3000, "base_total": 3000, "status": "completed", "completed_at": rangeTime(2), "frozen_at": rangeTime(2), "refund_total": 400},
		{"currency": "JPY", "total": 10000, "base_total": 0, "fx_rate": "0.05", "fx_base_code": "CNY"},
	} {
		fields["project_id"], fields["user_id"], fields["id"], fields["order_no"], fields["create_time"] = a, 1, 101+i, uuid.NewString(), rangeTime(1)
		fields["paid_at"] = rangeTime(1)
		if i != 1 {
			fields["status"] = "paid"
		}
		create("orders", fields)
	}
	create("order_fees", map[string]any{"project_id": a, "order_id": 101, "kind": "refund", "amount": 250, "currency": "USD", "base_amount": 1800})
	create("order_returns", map[string]any{"project_id": a, "order_id": 101, "return_no": "RT-101", "status": "completed", "refund_amount": 250})
	create("order_fees", map[string]any{"project_id": a, "order_id": 102, "kind": "refund", "base_amount": 400})
	create("order_post_adjustments", map[string]any{"project_id": a, "order_id": 102, "kind": "refund", "base_amount": 700})
	create("order_post_adjustments", map[string]any{"project_id": a, "order_id": 102, "kind": "fee", "base_amount": 300})
	// 7200 - 1800 + 3000 - 400 - 700 + 500 = 7800。冻结前的退款不重复扣。
	const want = 7800
	amounts, err := m.SpentTotalsByProject(ctx, a)
	if err != nil || amounts[1] != want {
		t.Fatalf("主币净消费 %+v %v", amounts, err)
	}
	summary, err := m.SummaryByUser(ctx, a, 1)
	if err != nil || summary.TotalAmount != want {
		t.Fatalf("客户摘要 %+v %v", summary, err)
	}
	rows, err := m.CustomerRfmList(ctx, a, rangeTime(0), rangeTime(5), "", 10, 0)
	if err != nil || len(rows) != 1 || rows[0].Monetary != want {
		t.Fatalf("RFM %+v %v", rows, err)
	}
	totals, err := m.SummaryByRange(ctx, a, rangeTime(0), rangeTime(5))
	if err != nil || totals.NetSales != want {
		t.Fatalf("区间 %+v %v", totals, err)
	}
	for i, project := range []string{a, b} {
		create("membership_assignments", map[string]any{"project_id": project, "user_id": 2, "source": "auto", "tier_id": 10*i + 2})
	}
	create("orders", map[string]any{"project_id": a, "order_no": "full", "user_id": 2, "status": "refunded", "total": 9000, "paid_at": rangeTime(1)})
	create("orders", map[string]any{"project_id": a, "order_no": "manual", "user_id": 3, "status": "paid", "total": 100, "paid_at": rangeTime(1)})
	create("orders", map[string]any{"project_id": a, "order_no": "zero", "user_id": 5, "status": "paid", "total": 0, "paid_at": rangeTime(1)})
	for _, user := range []uint64{3, 4} {
		if _, err := svc.AssignManual(ctx, &membershipdto.AssignManualReq{ProjectID: a, UserID: user, TierID: 2}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.UnlockManual(ctx, &membershipdto.UnlockManualReq{ProjectID: a, UserID: 4}); err != nil {
		t.Fatal(err)
	}
	check := func(project string, user uint64, tier int64, source string) {
		t.Helper()
		var r membershipmodel.AssignmentEntity
		if err := db.Where("project_id=? AND user_id=?", project, user).Take(&r).Error; err != nil || r.TierID != tier || r.Source != source {
			t.Fatalf("用户 %d 期望 %s 等级 %d，实际 %+v %v", user, source, tier, r, err)
		}
	}
	res, err := svc.RecalcProject(ctx, &membershipdto.RecalcProjectReq{ProjectID: a})
	if err != nil || res.Scanned != 5 || res.Changed != 3 || res.Skipped != 2 {
		t.Fatalf("重算 %+v %v", res, err)
	}
	check(a, 1, 2, "auto")
	check(a, 2, 1, "auto")
	check(a, 3, 2, "manual")
	check(a, 4, 1, "auto")
	check(a, 5, 1, "auto")
	check(b, 2, 12, "auto")
	res, err = svc.RecalcAllProjects(ctx)
	if err != nil || res.Changed != 1 {
		t.Fatalf("日结 %+v %v", res, err)
	}
	check(b, 2, 11, "auto")
	create("order_fees", map[string]any{"project_id": a, "order_id": 101, "kind": "refund", "base_amount": 500})
	if _, err := svc.RecalcProject(ctx, &membershipdto.RecalcProjectReq{ProjectID: a}); err != nil {
		t.Fatal(err)
	}
	check(a, 1, 1, "auto")
	// 旧外币单缺汇率时整个工程拒绝，不能按原币直接累加，也不能使会员误降级。
	create("membership_assignments", map[string]any{"project_id": a, "user_id": 6, "source": "auto", "tier_id": 2})
	create("orders", map[string]any{"project_id": a, "order_no": "missing", "create_time": rangeTime(2), "paid_at": rangeTime(2), "user_id": 1, "currency": "USD", "status": "paid", "total": 9500, "base_total": 9500})
	if _, err := svc.RecalcProject(ctx, &membershipdto.RecalcProjectReq{ProjectID: a}); err == nil {
		t.Fatal("缺失外币快照不得重算")
	}
	check(a, 1, 1, "auto")
	check(a, 6, 2, "auto")
	if _, err := m.SummaryByUser(ctx, a, 1); err == nil {
		t.Fatal("客户金额应拒绝混币")
	}
	if _, err := m.SummaryByRange(ctx, a, rangeTime(0), rangeTime(5)); err == nil {
		t.Fatal("区间金额应拒绝混币")
	}
	if _, err := m.CustomerRfmList(ctx, a, rangeTime(0), rangeTime(5), "", 10, 0); err == nil {
		t.Fatal("RFM 应拒绝混币")
	}
	if _, err := m.CustomerRfmSummary(ctx, a, rangeTime(0), rangeTime(5)); err == nil {
		t.Fatal("RFM 汇总应拒绝混币")
	}
	if _, _, _, err := m.CustomerRfmScoreBuckets(ctx, a, rangeTime(0), rangeTime(5)); err == nil {
		t.Fatal("RFM 分布应拒绝混币")
	}
}

func TestRecalcProjectRollbackAndManualGuard(t *testing.T) {
	db, _, orders := newRangeFixture(t)
	p := uuid.NewString()
	support.SeedProjectRow(t, db, p, "批量重算")
	svc := membershipservice.NewService(db, recalcProjects{p}, recalcUsers{})
	svc.Link(membershipservice.LinkDeps{Purchases: orders})
	req := &membershipdto.RecalcProjectReq{ProjectID: p}
	for id := 1; id <= 2; id++ {
		threshold := 0
		if id == 2 {
			threshold = 200
		}
		if err := db.Table("membership_tiers").Create(map[string]any{"id": id, "name": []string{"普通", "金级"}[id-1], "is_default": id == 1, "project_id": p, "sort_order": id, "threshold_amount": threshold, "auto_upgrade": id == 2}).Error; err != nil {
			t.Fatal(err)
		}
	}
	rows := make([]membershipmodel.AssignmentEntity, 501)
	for i := range rows {
		rows[i] = membershipmodel.AssignmentEntity{ProjectID: p, UserID: uint64(i + 1), Source: "auto", TierID: 2}
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var batches int
	failure := errors.New("second batch")
	if err := db.Callback().Create().Before("gorm:create").Register("test:recalc", func(tx *gorm.DB) {
		if tx.Statement.Table == "membership_assignments" {
			batches++
			if batches == 2 {
				tx.AddError(failure)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecalcProject(t.Context(), req); !errors.Is(err, failure) {
		t.Fatalf("第二批预期失败 %v", err)
	}
	db.Callback().Create().Remove("test:recalc")
	var n int64
	if err := db.Model(&membershipmodel.AssignmentEntity{}).Where("project_id=? AND tier_id=?", p, 2).Count(&n).Error; err != nil || n != 501 {
		t.Fatalf("自动重算必须整工程回滚，剩余 %d %v", n, err)
	}
	done := make(chan error, 3)
	for range 2 {
		go func() { _, err := svc.RecalcProject(t.Context(), req); done <- err }()
	}
	go func() {
		_, err := svc.AssignManual(t.Context(), &membershipdto.AssignManualReq{ProjectID: p, TierID: 2, UserID: 111})
		done <- err
	}()
	for range 3 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&membershipmodel.AssignmentEntity{}).Where("project_id=? AND source=? AND tier_id=?", p, "auto", 1).Count(&n).Error; err != nil || n != 500 {
		t.Fatalf("自动等级行 %d %v", n, err)
	}
	if err := db.Model(&membershipmodel.AssignmentEntity{}).Where("project_id=? AND source=? AND tier_id=? AND user_id=?", p, "manual", 2, 111).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("不得覆盖手工等级 %d %v", n, err)
	}
}

func TestSpentTotalsRejectDifferentBaseCurrency(t *testing.T) {
	db, m, _ := newRangeFixture(t)
	id := uuid.NewString()
	support.SeedProjectRow(t, db, id, "币种验证")
	mkGrowthOrder(t, m, id, "CNY-old", "paid", 500, rangeTime(1), growthUser(2))
	old := i18n.RuntimeValues{DefaultCurrency: i18n.GetDefaultCurrency(), DefaultLang: i18n.GetDefaultLang(), DefaultCountry: i18n.GetDefaultCountry()}
	set := func(vals i18n.RuntimeValues) {
		i18n.SetValueLoader(func(context.Context) (i18n.RuntimeValues, error) { return vals, nil })
	}
	t.Cleanup(func() { set(old); i18n.SetValueLoader(nil) })
	set(i18n.RuntimeValues{DefaultCurrency: "USD", DefaultLang: "zh-CN"})
	if _, err := m.SpentTotalsByProject(t.Context(), id); err == nil {
		t.Fatal("基准币切换不能把旧币当作新币")
	}
}

func TestRecalcCombinesPurchaseWindowsAmountAndOrderCounts(t *testing.T) {
	db, _, orders := newRangeFixture(t)
	if db == nil {
		return
	}
	project := uuid.NewString()
	support.SeedProjectRow(t, db, project, "组合会员条件")
	svc := membershipservice.NewService(db, recalcProjects{project}, recalcUsers{})
	svc.Link(membershipservice.LinkDeps{Purchases: orders})
	var tiers []int64
	for _, req := range []*membershipdto.CreateTierReq{
		{ProjectID: project, Name: "普通", IsDefault: true},
		{ProjectID: project, Name: "近周双条件", AutoUpgrade: true, SortOrder: 1, WindowDays: 7, RuleMode: "all", ThresholdAmount: 1000, ThresholdOrders: 2},
		{ProjectID: project, Name: "近月任一条件", AutoUpgrade: true, SortOrder: 2, WindowDays: 30, RuleMode: "any", ThresholdAmount: 5000, ThresholdOrders: 3},
	} {
		tier, err := svc.CreateTier(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		tiers = append(tiers, tier.ID)
	}
	at := time.Now().UTC()
	create := func(id int, user uint64, total int64, days int) {
		t.Helper()
		if err := db.Table("orders").Create(map[string]any{
			"id": id, "project_id": project, "order_no": uuid.NewString(), "user_id": user,
			"status": "paid", "currency": "CNY", "total": total, "paid_at": at.Add(-time.Duration(days) * 24 * time.Hour),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(2001, 1, 600, 1)
	create(2002, 1, 600, 2)
	for i := range 3 {
		create(2010+i, 2, 100, 20)
	}
	create(2020, 3, 5000, 20)
	create(2030, 4, 1000, 1)
	if _, err := svc.RecalcProject(t.Context(), &membershipdto.RecalcProjectReq{ProjectID: project}); err != nil {
		t.Fatal(err)
	}
	check := func(user uint64, tierID int64) {
		t.Helper()
		var row membershipmodel.AssignmentEntity
		if err := db.Where("project_id=? AND user_id=?", project, user).Take(&row).Error; err != nil || row.TierID != tierID {
			t.Fatalf("账号%d等级应为%d，实际%+v %v", user, tierID, row, err)
		}
	}
	check(1, tiers[1])
	check(2, tiers[2])
	check(3, tiers[2])
	check(4, tiers[0])
	if err := db.Table("order_fees").Create(map[string]any{
		"project_id": project, "order_id": 2001, "kind": "refund", "amount": 400, "base_amount": 400,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecalcProject(t.Context(), &membershipdto.RecalcProjectReq{ProjectID: project}); err != nil {
		t.Fatal(err)
	}
	check(1, tiers[0])
	check(2, tiers[2])
}
