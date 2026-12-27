package cartservice

import (
	"context"
	"strings"
	"testing"
	"time"

	cartdto "go_wp/internal/module/cart/dto"
	cartmodel "go_wp/internal/module/cart/model"
)

func TestParseMonitorDayWindow(t *testing.T) {
	from, to, err := parseMonitorDayWindow("", "")
	if err != nil || from != nil || to != nil {
		t.Fatalf("空区间应通过且返回 nil，实际 from=%v to=%v err=%v", from, to, err)
	}
	from, to, err = parseMonitorDayWindow("2026-05-01", "2026-05-10")
	if err != nil || from == nil || to == nil {
		t.Fatalf("合法 UTC 日期应通过，实际 err=%v", err)
	}
	if from.Format("2006-01-02") != "2026-05-01" || to.Format("2006-01-02") != "2026-05-11" {
		t.Fatalf("右端应转为次日 00:00 UTC，实际 from=%v to=%v", from, to)
	}
	if _, _, err := parseMonitorDayWindow("2026-05-10", "2026-05-01"); err == nil {
		t.Fatal("开始日期晚于结束日期应报错")
	}
	if _, _, err := parseMonitorDayWindow("bad-date", "2026-05-01"); err == nil {
		t.Fatal("非法日期格式应报错")
	}
}

func TestMonitorAbandonedCartsValidationAndEmptyStore(t *testing.T) {
	svc := &Service{}
	if _, err := svc.MonitorAbandonedCarts(context.Background(), &cartdto.AbandonedMonitorReq{}); err == nil {
		t.Fatal("缺少 projectId 应报错")
	}
	res, err := svc.MonitorAbandonedCarts(context.Background(), &cartdto.AbandonedMonitorReq{
		ProjectID: "p1", Status: "abandoned",
	})
	if err != nil {
		t.Fatalf("无仓储时应优雅返回空列表，实际 err=%v", err)
	}
	if len(res.Rows) != 0 || res.Total != 0 {
		t.Fatalf("期望空结果，实际 %+v", res)
	}
	custRes, err := svc.CustomerAbandonedCarts(context.Background(), &cartdto.CustomerAbandonedCartsReq{
		ProjectID: "p1", UserID: 42, Email: "alice@example.com",
	})
	if err != nil || len(custRes.Rows) != 0 {
		t.Fatalf("单客户无仓储应返回空列表，实际 res=%+v err=%v", custRes, err)
	}
}

func TestAddRecoveryNoteValidation(t *testing.T) {
	svc := &Service{}
	if err := svc.AddRecoveryNote(context.Background(), &cartdto.CartRecoveryNoteReq{
		ProjectID: "p1", SnapshotID: "s1", ActionType: "invalid", Note: "hi",
	}, 1, "admin"); err == nil {
		t.Fatal("非法 actionType 应报错")
	}
	if err := svc.AddRecoveryNote(context.Background(), &cartdto.CartRecoveryNoteReq{
		ProjectID: "p1", SnapshotID: "s1", ActionType: "note", Note: strings.Repeat("a", 501),
	}, 1, "admin"); err == nil {
		t.Fatal("超长备注应报错")
	}
}

func TestMonitorItemFromSnapshotMapsCustomerAndOrder(t *testing.T) {
	uid := uint64(42)
	oid := uint64(900)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	snap := &cartmodel.SnapshotEntity{
		ID: "s1", SiteID: "site1", VisitorKey: "vis-1", Email: "alice@example.com",
		UserID: &uid, LastOrderID: &oid, Status: "active", Total: 19900, Currency: "USD",
		LastActiveAt: now.Add(-2 * time.Hour), RecoveryAttempts: 2,
	}
	settings := &cartdto.CartSettingsResp{RecoveryEnabled: true, RecoveryCouponEnabled: true, RecoveryEmailEnabled: true}
	item := monitorItemFromSnapshot(snap, settings, now.Add(-time.Hour), 3)
	if !item.HasCustomer || item.UserID == nil || *item.UserID != 42 {
		t.Fatalf("应识别已建档客户，实际 %+v", item)
	}
	if item.LastOrderID == nil || *item.LastOrderID != 900 || item.RecoveryLogCount != 3 {
		t.Fatalf("应带出关联订单与流水计数，实际 %+v", item)
	}
	if item.Status != "abandoned" {
		t.Fatalf("超过判定时长应展示 abandoned，实际 %q", item.Status)
	}
}
