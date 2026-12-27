package membershipservice

import (
	"context"
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipmodel "go_wp/internal/module/membership/model"
	"go_wp/pkg/utils/money"
	"gorm.io/gorm"
	"math"
	"testing"
	"time"
)

func TestRuleMatchingCombinesEnabledConditions(t *testing.T) {
	for _, tc := range []struct {
		name, mode     string
		amount, orders int64
		want           bool
	}{
		{"all金额够订单不足", "all", 10000, 1, false}, {"all边界", "all", 10000, 2, true}, {"any金额达标", "any", 10000, 0, true}, {"any订单达标", "any", 0, 2, true}, {"any都不足", "any", 9999, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tier := &membershipmodel.TierEntity{AutoUpgrade: true, ThresholdAmount: 10000, ThresholdOrders: 2, RuleMode: tc.mode}
			if got := tierMatches(tier, membershipcontract.PurchaseStats{Amount: tc.amount, Orders: tc.orders}); got != tc.want {
				t.Fatalf("匹配=%v，期待%v", got, tc.want)
			}
		})
	}
	for _, mode := range []string{"all", "any"} {
		tier := &membershipmodel.TierEntity{AutoUpgrade: true, ThresholdOrders: 2, RuleMode: mode}
		if !tierMatches(tier, membershipcontract.PurchaseStats{Orders: 2}) {
			t.Fatal("未启用金额不应影响订单数条件")
		}
		tier.ThresholdOrders = 0
		if tierMatches(tier, membershipcontract.PurchaseStats{}) {
			t.Fatal("空条件不可匹配")
		}
		tier.IsDefault = true
		if tierMatches(tier, membershipcontract.PurchaseStats{Amount: math.MaxInt64}) {
			t.Fatal("默认不是门槛候选")
		}
	}
}

func TestRuleLifecycleUsesFixedExpiryAndCorrectWindow(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	def := &membershipmodel.TierEntity{ID: 1, IsDefault: true, SortOrder: 999}
	gold := &membershipmodel.TierEntity{ID: 2, SortOrder: 2, AutoUpgrade: true, ThresholdOrders: 3, WindowDays: 30, ValidityDays: 10, DowngradePolicy: "expiry"}
	tiers := []*membershipmodel.TierEntity{def, gold}
	stats := map[int]map[uint64]membershipcontract.PurchaseStats{0: {7: {Orders: 99}}, 30: {7: {Orders: 3}}}
	row := evaluateAssignment("p", 7, tiers, def, stats, nil, now)
	wantExpiry := now.Add(10 * 24 * time.Hour)
	if row.TierID != 2 || row.ExpiresAt == nil || !row.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("升级事实错误 %+v", row)
	}
	stats[30][7] = membershipcontract.PurchaseStats{}
	kept := evaluateAssignment("p", 7, tiers, def, stats, row, now.Add(time.Hour))
	if kept != row || !kept.ExpiresAt.Equal(wantExpiry) {
		t.Fatal("保级期内不能被退款降级或滚动延长")
	}
	dropped := evaluateAssignment("p", 7, tiers, def, stats, row, wantExpiry)
	if dropped.TierID != def.ID || dropped.ExpiresAt != nil {
		t.Fatal("到期边界应回默认，不可套累计窗口")
	}
	stats[30][7] = membershipcontract.PurchaseStats{Orders: 3}
	renewed := evaluateAssignment("p", 7, tiers, def, stats, row, wantExpiry)
	if renewed.TierID != 2 || !renewed.ExpiresAt.Equal(wantExpiry.Add(10*24*time.Hour)) {
		t.Fatal("到期仍达标应从评估时点续期")
	}
	gold.DowngradePolicy = "immediate"
	stats[30][7] = membershipcontract.PurchaseStats{}
	if got := evaluateAssignment("p", 7, tiers, def, stats, row, now.Add(time.Minute)); got.TierID != 1 {
		t.Fatal("立即降级应生效")
	}
	manual := *row
	manual.Source = membershipmodel.SourceManual
	manual.ExpiresAt = nil
	if got := evaluateAssignment("p", 7, tiers, def, stats, &manual, now); got != &manual {
		t.Fatal("永久手工身份不得被覆盖")
	}
	manual.ExpiresAt = &now
	if got := evaluateAssignment("p", 7, tiers, def, stats, &manual, now); got.Source != "auto" || got.TierID != 1 {
		t.Fatal("手工到期须恢复自动")
	}
}
func TestRuleConfigurationChangesDoNotSlideExpiry(t *testing.T) {
	now := time.Now()
	def := &membershipmodel.TierEntity{ID: 1, IsDefault: true}
	tier := &membershipmodel.TierEntity{ID: 2, AutoUpgrade: true, ThresholdOrders: 1, ValidityDays: 30}
	tiers := []*membershipmodel.TierEntity{tier, def}
	stats := map[int]map[uint64]membershipcontract.PurchaseStats{0: {3: {Orders: 1}}}
	old := &membershipmodel.AssignmentEntity{TierID: 2, Source: "auto", AssignedAt: now.Add(-time.Hour)}
	first := evaluateAssignment("p", 3, tiers, def, stats, old, now)
	if first.ExpiresAt == nil || !first.ExpiresAt.Equal(now.Add(30*24*time.Hour)) {
		t.Fatal("永久改有限应在下一评估开始有效期")
	}
	tier.ValidityDays = 10
	next := evaluateAssignment("p", 3, tiers, def, stats, first, now.Add(time.Hour))
	if !next.ExpiresAt.Equal(*first.ExpiresAt) {
		t.Fatal("修改长度不能重置已取得有限有效期")
	}
}
func TestRuleParameterValidation(t *testing.T) {
	cases := []membershipmodel.TierEntity{{AutoUpgrade: true}, {ThresholdAmount: -1}, {ThresholdOrders: -1}, {WindowDays: -1}, {WindowDays: 36501}, {ValidityDays: 36501}, {RuleMode: "or"}, {DowngradePolicy: "never"}, {DowngradePolicy: "expiry"}}
	for _, row := range cases {
		if normalizeRules(&row) == nil {
			t.Errorf("非法规则应拒绝 %+v", row)
		}
	}
	manual := membershipmodel.TierEntity{}
	if err := normalizeRules(&manual); err != nil {
		t.Fatal(err)
	}
}
func TestParseMembershipMoneyExactAndRejectsMalformedGrouping(t *testing.T) {
	for _, v := range []int64{0, 1, 1999, 9007199254740993, math.MaxInt64} {
		raw := money.FormatCentsFixed(v)
		got, err := ParseYuan(raw)
		if err != nil || got != v {
			t.Fatalf("%s往返=%d %v", raw, got, err)
		}
	}
	if got, e := ParseYuan("9,007,199,254,740,993.01"); e != nil || got != 900719925474099301 {
		t.Fatalf("千分位精确解析 %d %v", got, e)
	}
	for _, bad := range []string{"1,2", "1,23,456", "-1", "1.001", "1e3", "92233720368547758.08", "1,000.0,1"} {
		if _, err := ParseYuan(bad); err == nil {
			t.Errorf("必须拒绝 %q", bad)
		}
	}
}

type brokenStats struct {
	value map[int]map[uint64]membershipcontract.PurchaseStats
}

func (s brokenStats) PurchaseStatsByUserTx(context.Context, *gorm.DB, string, membershipcontract.PurchaseStatsQuery) (map[int]map[uint64]membershipcontract.PurchaseStats, error) {
	return s.value, nil
}
func TestPurchaseStatsRejectsMissingWindowAndNegativeFacts(t *testing.T) {
	tiers := []*membershipmodel.TierEntity{{ID: 1, AutoUpgrade: true, ThresholdOrders: 1, WindowDays: 30}}
	for _, v := range []map[int]map[uint64]membershipcontract.PurchaseStats{nil, {0: {}}, {30: nil}, {30: {1: {Amount: -1}}}, {30: {1: {Orders: -1}}}} {
		s := &Service{purchases: brokenStats{v}}
		if _, e := s.purchaseStats(context.Background(), nil, "p", tiers, nil, time.Now()); e == nil {
			t.Fatalf("缺损统计不能当0消费 %+v", v)
		}
	}
	s := &Service{purchases: brokenStats{map[int]map[uint64]membershipcontract.PurchaseStats{30: {}}}}
	if _, e := s.purchaseStats(context.Background(), nil, "p", tiers, nil, time.Now()); e != nil {
		t.Fatal("合法空窗口应成功", e)
	}
	if _, e := (&Service{}).purchaseStats(context.Background(), nil, "p", []*membershipmodel.TierEntity{{IsDefault: true}}, nil, time.Now()); e != nil {
		t.Fatal("仅手工体系不应需要订单源")
	}
}
