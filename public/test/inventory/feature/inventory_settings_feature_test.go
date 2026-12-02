package feature

import (
	"context"
	"testing"

	inventorycontract "go_wp/internal/module/inventory/contract"
)

// 阶段 C：仓库设置四字段（统计窗口 / 最少历史天数 / 在途计入 / 兜底阈值）落库并可读回。
func TestInventorySettingsNewFieldsRoundTrip(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	if err := f.inventory.SaveInventorySettings(ctx, f.projectID, &inventorycontract.InventorySettings{
		AlertEnabled: true, DefaultLeadDays: 7, DefaultSafetyDays: 7,
		ReplenishCycleDays: 30, OverstockDays: 60,
		StatWindowDays: 14, MinHistoryDays: 5, InTransitIncluded: false, FallbackThreshold: 8,
		RequireShipVoucher: true,
	}, "1", "tester"); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}

	got, err := f.inventory.GetInventorySettings(ctx, f.projectID)
	if err != nil {
		t.Fatalf("读设置失败: %v", err)
	}
	if got.StatWindowDays != 14 || got.MinHistoryDays != 5 || got.InTransitIncluded != false || got.FallbackThreshold != 8 {
		t.Fatalf("四字段应原样读回，实际 %+v", got)
	}

	// 统计窗口 0 视为默认 30（不硬拒调用方缺省值）。
	if err := f.inventory.SaveInventorySettings(ctx, f.projectID, &inventorycontract.InventorySettings{
		AlertEnabled: true, DefaultLeadDays: 7, DefaultSafetyDays: 7,
		ReplenishCycleDays: 30, OverstockDays: 60, StatWindowDays: 0,
	}, "1", "tester"); err != nil {
		t.Fatalf("统计窗口缺省应正常保存: %v", err)
	}
	got2, _ := f.inventory.GetInventorySettings(ctx, f.projectID)
	if got2.StatWindowDays != 30 {
		t.Fatalf("统计窗口缺省应归一为 30，实际 %d", got2.StatWindowDays)
	}
}
