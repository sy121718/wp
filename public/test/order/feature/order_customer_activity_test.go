package feature

import (
	"context"
	orderdto "go_wp/internal/module/order/dto"
	"testing"
)

func TestCustomerActivityAtMonthEnd(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "客户活跃度商品", 50, 20)
	for _, row := range []struct {
		uid int
		day string
	}{
		{11, "2025-02-01"}, {11, "2025-03-15"},
		{12, "2025-03-10"},
		{13, "2025-01-01"}, {13, "2025-04-01"},
	} {
		order, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
		if err != nil {
			t.Fatal(err)
		}
		f.payOrder(t, order.ID)
		r := f.db.Exec("UPDATE orders SET user_id=?, create_time=? WHERE id=? AND project_id=?", row.uid, row.day+" 00:00:00+00", order.ID, f.projectID)
		if r.Error != nil || r.RowsAffected != 1 {
			t.Fatalf("设置历史订单失败 %v (%d)", r.Error, r.RowsAffected)
		}
	}
	req := orderdto.CustomerActivityReq{ProjectID: f.projectID, From: "2025-01-01", To: "2025-03-31"}
	got, err := f.orders.CustomerActivityByRange(ctx, &req)
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalBuyers != 3 || got.Active.Monthly != 1 || got.Active.NonMonthly != 1 || got.Inactive.Customers != 1 || got.ActivePct < 66 || got.ActivePct > 67 {
		t.Fatalf("月底统计错误 %+v", got)
	}
	if len(got.LifeRows) != 4 || got.LifeRows[0].NonMonthly != 1 || got.LifeRows[1].Monthly != 1 || got.Churn[0].SharePct != 100 || len(got.OrderDist) != 1 || got.OrderDist[0].SharePct != 100 {
		t.Fatalf("客户分层错误 %+v", got)
	}
	for activity, want := range map[string]int64{"monthly": 11, "nonmonthly": 12, "inactive": 13} {
		ids, err := f.orders.CustomerActivityIDsByRange(ctx, &orderdto.CustomerActivityIDsReq{ProjectID: req.ProjectID, From: req.From, To: req.To, Activity: activity})
		if err != nil || len(ids.UserIDs) != 1 || ids.UserIDs[0] != want {
			t.Fatalf("筛选 %s 结果 %+v 错误 %v", activity, ids, err)
		}
	}
}
