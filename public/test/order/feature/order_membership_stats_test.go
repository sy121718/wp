package feature

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	membershipcontract "go_wp/internal/module/membership/contract"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func TestMembershipPurchaseStatsWindowsRefundsAndIsolation(t *testing.T) {
	db, _, orders := newRangeFixture(t)
	if db == nil {
		return
	}
	a, b := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, a, "会员净消费")
	support.SeedProjectRow(t, db, b, "其他工程")
	at := time.Now().UTC().Truncate(time.Microsecond)
	create := func(table string, row map[string]any) {
		t.Helper()
		if err := db.Table(table).Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	order := func(id int, project string, user uint64, total int64, status string, paid time.Time, extra map[string]any) {
		t.Helper()
		row := map[string]any{"id": id, "project_id": project, "user_id": user, "order_no": uuid.NewString(), "total": total, "currency": "CNY", "status": status, "paid_at": paid, "create_time": at.Add(-60 * 24 * time.Hour)}
		for key, value := range extra {
			row[key] = value
		}
		create("orders", row)
	}
	order(1001, a, 1, 1000, "paid", at.Add(-time.Hour), nil)
	create("order_fees", map[string]any{"project_id": a, "order_id": 1001, "kind": "refund", "amount": 250, "base_amount": 250})
	create("order_returns", map[string]any{"project_id": a, "order_id": 1001, "return_no": "confirmed-not-twice", "status": "completed", "refund_amount": 250})
	order(1002, a, 1, 2000, "paid", at.Add(-2*time.Hour), nil)
	create("order_fees", map[string]any{"project_id": a, "order_id": 1002, "kind": "refund", "amount": 2000, "base_amount": 2000})
	order(1003, a, 1, 3000, "refunded", at.Add(-time.Hour), nil)
	order(1004, a, 1, 4000, "pending", at.Add(-time.Hour), nil)
	order(1005, a, 1, 5000, "cancelled", at.Add(-time.Hour), nil)
	order(1006, a, 1, 600, "paid", at.Add(-7*24*time.Hour), nil)
	order(1007, a, 1, 700, "paid", at.Add(-7*24*time.Hour-time.Microsecond), nil)
	order(1008, a, 1, 800, "paid", at, nil)
	order(1009, a, 1, 900, "completed", at.Add(-time.Hour), map[string]any{"frozen_at": at.Add(-30 * time.Minute), "completed_at": at.Add(-30 * time.Minute), "refund_total": 100})
	create("order_fees", map[string]any{"project_id": a, "order_id": 1009, "kind": "refund", "amount": 100, "base_amount": 100})
	create("order_post_adjustments", map[string]any{"project_id": a, "order_id": 1009, "kind": "refund", "amount": 200, "base_amount": 200})
	order(1010, a, 3, 0, "paid", at.Add(-time.Hour), nil)
	order(1011, a, 1, 1100, "paid", at.Add(-31*24*time.Hour), nil)
	order(1012, a, 1, 1200, "paid", at.Add(-3*time.Hour), nil)
	create("order_returns", map[string]any{"project_id": a, "order_id": 1012, "return_no": "pending-not-refunded", "status": "requested", "refund_amount": 200})
	order(1013, a, 1, 100, "paid", at.Add(-time.Hour), map[string]any{"currency": "EUR", "base_total": 800, "fx_rate": "8", "fx_base_code": "CNY"})
	order(1014, a, 2, 1500, "paid", at.Add(-time.Hour), nil)
	order(1015, b, 1, 9000, "paid", at.Add(-time.Hour), nil)
	var actual map[int]map[uint64]membershipcontract.PurchaseStats
	err := rls.InProjectScope(t.Context(), db, a, func(tx *gorm.DB) error {
		var err error
		actual, err = orders.PurchaseStatsByUserTx(t.Context(), tx, a, membershipcontract.PurchaseStatsQuery{WindowDays: []int{0, 7, 30, 7}, AsOf: at})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(actual) != 3 {
		t.Fatalf("重复窗口应合并：%+v", actual)
	}
	for days, want := range map[int]membershipcontract.PurchaseStats{0: {Amount: 5750, Orders: 7}, 7: {Amount: 3950, Orders: 5}, 30: {Amount: 4650, Orders: 6}} {
		if got := actual[days][1]; got != want {
			t.Fatalf("窗口 %d：实际 %+v，期望 %+v", days, got, want)
		}
		if got := actual[days][2]; got != (membershipcontract.PurchaseStats{Amount: 1500, Orders: 1}) {
			t.Fatalf("账号隔离：窗口 %d 实际 %+v", days, got)
		}
		if got, ok := actual[days][3]; !ok || got != (membershipcontract.PurchaseStats{}) {
			t.Fatalf("合法零消费不能变成缺失：窗口 %d 实际 %+v 存在=%t", days, got, ok)
		}
	}
	err = rls.InProjectScope(t.Context(), db, a, func(tx *gorm.DB) error {
		var err error
		actual, err = orders.PurchaseStatsByUserTx(t.Context(), tx, a, membershipcontract.PurchaseStatsQuery{WindowDays: []int{0, 7}, AsOf: at, UserIDs: []uint64{2, 999}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, days := range []int{0, 7} {
		if len(actual[days]) != 1 || actual[days][2].Amount != 1500 {
			t.Fatalf("限定账号不能包含其他客户：%+v", actual)
		}
	}
}

func TestMembershipPurchaseStatsRejectUnverifiableOrders(t *testing.T) {
	db, _, orders := newRangeFixture(t)
	if db == nil {
		return
	}
	at := time.Now().UTC()
	for _, tc := range []struct {
		name string
		data map[string]any
	}{
		{"缺失支付时间", map[string]any{"currency": "CNY"}},
		{"缺失外币汇率", map[string]any{"currency": "USD", "paid_at": at.Add(-time.Hour), "base_total": 1000}},
		{"主币快照不符", map[string]any{"currency": "USD", "paid_at": at.Add(-time.Hour), "fx_base_code": "EUR", "fx_rate": "0.9", "base_total": 900}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := uuid.NewString()
			support.SeedProjectRow(t, db, project, tc.name)
			row := map[string]any{"project_id": project, "user_id": 1, "order_no": uuid.NewString(), "status": "paid", "total": 1000}
			for key, value := range tc.data {
				row[key] = value
			}
			if err := db.Table("orders").Create(row).Error; err != nil {
				t.Fatal(err)
			}
			err := rls.InProjectScope(t.Context(), db, project, func(tx *gorm.DB) error {
				stats, err := orders.PurchaseStatsByUserTx(t.Context(), tx, project, membershipcontract.PurchaseStatsQuery{WindowDays: []int{0, 7}, AsOf: at})
				if err == nil || stats != nil {
					t.Fatalf("不可验证的订单不能返回零消费：%+v %v", stats, err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
