package orderservice

import (
	"context"
	"testing"
	"time"

	ordercontract "go_wp/internal/module/order/contract"
	ordermodel "go_wp/internal/module/order/model"
)

func TestChurnMonitorNormalizeWindowUTC(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	// 2026-06-15 02:00+08 == 2026-06-14 18:00 UTC -> UTC today = 2026-06-14
	now := time.Date(2026, 6, 15, 2, 0, 0, 0, shanghai)

	from, to, err := normalizeChurnWindow("", "", 30, now)
	if err != nil {
		t.Fatalf("默认空区间不应报错: %v", err)
	}
	if from.Format("2006-01-02") != "2026-05-16" || to.Format("2006-01-02") != "2026-06-15" {
		t.Fatalf("默认 30 天 UTC 区间不对：from=%s to=%s", from.Format("2006-01-02"), to.Format("2006-01-02"))
	}

	// 仅传 To 且晚于今天时应截断到 UTC 今天
	from, to, err = normalizeChurnWindow("", "2026-12-31", 7, now)
	if err != nil {
		t.Fatalf("未来结束日应自动截断到今天: %v", err)
	}
	if from.Format("2006-01-02") != "2026-06-08" || to.Format("2006-01-02") != "2026-06-15" {
		t.Fatalf("截断后 7 天区间不对：from=%s to=%s", from.Format("2006-01-02"), to.Format("2006-01-02"))
	}

	if _, _, err := normalizeChurnWindow("2026-06-10", "2026-06-01", 30, now); err == nil {
		t.Fatal("开始日期晚于结束日期应报错")
	}
	if _, _, err := normalizeChurnWindow("not-a-day", "2026-06-10", 30, now); err == nil {
		t.Fatal("非法日期应报错")
	}
	if _, _, err := normalizeChurnWindow("2024-01-01", "2026-06-14", 30, now); err == nil {
		t.Fatal("超过 366 天区间应报错")
	}
}

func TestChurnMonitorBuildRowsAndTierFiltering(t *testing.T) {
	obsDay := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	rows := []*ordermodel.OrderCustomerActivityRow{
		{UserID: 1, RangeOrders: 3, FirstAt: obsDay.AddDate(0, -1, 0), LastAt: obsDay.AddDate(0, 0, -10)},  // active (10d)
		{UserID: 2, RangeOrders: 2, FirstAt: obsDay.AddDate(0, -6, 0), LastAt: obsDay.AddDate(0, 0, -75)},  // yellow (75d)
		{UserID: 3, RangeOrders: 1, FirstAt: obsDay.AddDate(0, -8, 0), LastAt: obsDay.AddDate(0, 0, -120)}, // orange (120d)
		{UserID: 4, RangeOrders: 4, FirstAt: obsDay.AddDate(-1, 0, 0), LastAt: obsDay.AddDate(0, 0, -300)}, // black (300d)
	}
	spent := map[uint64]int64{2: 19800, 3: 5500, 4: 88000}
	history := map[uint64]*churnHistoryMeta{
		2: {paidCount: 5, lastOrderID: 201, lastOrderNo: "SO-201", name: "Bob", email: "bob@example.com"},
		4: {paidCount: 9, lastOrderID: 401, lastOrderNo: "SO-401", name: "Dave", email: "dave@example.com"},
	}

	all, tiers := buildChurnDetailRows(rows, obsDay, spent, history, "USD", "", 0)
	if len(all) != 3 {
		t.Fatalf("应返回 3 位非活跃客户，实际 %d", len(all))
	}
	if tiers["yellow"] != 1 || tiers["orange"] != 1 || tiers["red"] != 0 || tiers["black"] != 1 {
		t.Fatalf("档位统计错误：%v", tiers)
	}
	// 排序应按距今天数降序：4(300d) -> 3(120d) -> 2(75d)
	if all[0].UserID != 4 || all[1].UserID != 3 || all[2].UserID != 2 {
		t.Fatalf("流失排序应按距今天数降序，实际 %d, %d, %d", all[0].UserID, all[1].UserID, all[2].UserID)
	}
	if all[0].HistoryOrderCount != 9 || all[0].HistoryAmount != 88000 || all[0].Currency != "USD" || all[0].LastOrderNo != "SO-401" {
		t.Fatalf("历史成交汇总合并异常：%+v", all[0])
	}

	orangeOnly, _ := buildChurnDetailRows(rows, obsDay, spent, history, "USD", "orange", 0)
	if len(orangeOnly) != 1 || orangeOnly[0].UserID != 3 {
		t.Fatalf("按 orange 档筛选异常：%+v", orangeOnly)
	}
}

func TestChurnMonitorFailedOrderMappingAndValidation(t *testing.T) {
	uid := uint64(88)
	now := time.Date(2026, 6, 14, 10, 0, 0, 0, time.UTC)
	item := failedOrderItemFromEntity(&ordermodel.OrderEntity{
		ID: 999, OrderNo: "SO-FAIL-1", UserID: &uid,
		CustomerName: "Alice", CustomerEmail: "alice@example.com",
		CustomerPhone: "", ShipPhone: "+1-555-0100",
		Status: ordermodel.OrderStatusFailed, CancelReason: "card_declined",
		Total: 12900, Currency: "", CreateTime: now,
	}, "CNY")
	if item.CustomerPhone != "+1-555-0100" || item.Currency != "CNY" || item.CancelReason != "card_declined" {
		t.Fatalf("失败单映射异常：%+v", item)
	}

	svc := &Service{}
	if _, err := svc.CustomerChurnDetails(context.Background(), &ordercontract.CustomerChurnDetailsReq{}); err == nil {
		t.Fatal("缺少 ProjectID 应报错")
	}
	if _, err := svc.CustomerChurnDetails(context.Background(), &ordercontract.CustomerChurnDetailsReq{ProjectID: "p1", ChurnTier: "purple"}); err == nil {
		t.Fatal("非法流失档位应报错")
	}
	if _, err := svc.ListFailedOrCancelledOrders(context.Background(), &ordercontract.FailedOrCancelledOrdersReq{ProjectID: "p1", Status: "paid"}); err == nil {
		t.Fatal("非法失败单状态筛选应报错")
	}
	if _, err := svc.ListCustomerFailedOrCancelledOrders(context.Background(), &ordercontract.CustomerFailedOrdersReq{ProjectID: "p1", UserID: 0}); err == nil {
		t.Fatal("非法 userID 应报错")
	}
	// 无 DB 实例时默认日期参数应合法并返回空结果
	res, err := svc.ListFailedOrCancelledOrders(context.Background(), &ordercontract.FailedOrCancelledOrdersReq{ProjectID: "p1"})
	if err != nil || len(res.Rows) != 0 {
		t.Fatalf("默认参数应返回空结果，实际 res=%+v err=%v", res, err)
	}
}
