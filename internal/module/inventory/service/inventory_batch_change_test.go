package inventoryservice

import (
	"context"
	"errors"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/facing"
)

func TestNormalizeBatchChangeItems(t *testing.T) {
	idA := "22222222-2222-4222-8222-222222222222"
	idB := "11111111-1111-4111-8111-111111111111"

	t.Run("正常归一化并按 ID 排序", func(t *testing.T) {
		items, sortedIDs, err := normalizeBatchChangeItems(inventoryenums.DirectionIn, []inventorydto.BatchChangeStockItemReq{
			{StockID: " " + idA + " ", Quantity: 5},
			{StockID: idB, Quantity: 3},
		})
		if err != nil {
			t.Fatalf("期望成功，实际错误: %v", err)
		}
		if len(items) != 2 || sortedIDs[0] != idB || sortedIDs[1] != idA {
			t.Fatalf("排序结果异常: sortedIDs=%v items=%+v", sortedIDs, items)
		}
	})

	t.Run("非法 UUID、重复 ID 与非正数量返回明细", func(t *testing.T) {
		_, _, err := normalizeBatchChangeItems(inventoryenums.DirectionOut, []inventorydto.BatchChangeStockItemReq{
			{StockID: "not-a-uuid", Quantity: 1},
			{StockID: idA, Quantity: 0},
			{StockID: idA, Quantity: 2},
		})
		if err == nil {
			t.Fatal("期望返回错误")
		}
		var be facing.BlockedError
		if !errors.As(err, &be) {
			t.Fatalf("期望 BlockedError，实际 %v", err)
		}
		blocked := be.BlockedItems()
		if len(blocked) != 3 {
			t.Fatalf("期望 3 条错误明细，实际 %+v", blocked)
		}
		if blocked[0].ReasonKey != inventoryenums.ErrInvalidParam ||
			blocked[1].ReasonKey != inventoryenums.ErrStockQuantityInvalid ||
			blocked[2].ReasonKey != inventoryenums.ErrInvalidParam {
			t.Fatalf("明细错误码不符合预期: %+v", blocked)
		}
	})

	t.Run("盘点方向允许 0 但拒绝负数", func(t *testing.T) {
		if _, _, err := normalizeBatchChangeItems(inventoryenums.DirectionAdjust, []inventorydto.BatchChangeStockItemReq{
			{StockID: idA, Quantity: 0},
		}); err != nil {
			t.Fatalf("盘点目标 0 应合法，实际: %v", err)
		}
		if _, _, err := normalizeBatchChangeItems(inventoryenums.DirectionAdjust, []inventorydto.BatchChangeStockItemReq{
			{StockID: idA, Quantity: -1},
		}); err == nil {
			t.Fatal("盘点负数应拒绝")
		}
	})
}

func TestPlanBatchStockChanges(t *testing.T) {
	projectID := "proj-1"
	whActive := &inventorymodel.WarehouseEntity{ID: "wh-1", ProjectID: projectID, Code: "SZ", Name: "深圳仓", Status: inventoryenums.StatusActive}
	whOff := &inventorymodel.WarehouseEntity{ID: "wh-off", ProjectID: projectID, Code: "OFF", Name: "停用仓", Status: inventoryenums.StatusDisabled}
	whByID := map[string]*inventorymodel.WarehouseEntity{whActive.ID: whActive, whOff.ID: whOff}

	stock1 := &inventorymodel.StockEntity{
		ID: "11111111-1111-4111-8111-111111111111", ProjectID: projectID, WarehouseID: whActive.ID,
		SKUCode: "SKU-A", TrackQuantity: true, Quantity: 10, ReservedQuantity: 6,
	}
	stock2 := &inventorymodel.StockEntity{
		ID: "22222222-2222-4222-8222-222222222222", ProjectID: projectID, WarehouseID: whActive.ID,
		SKUCode: "SKU-B", TrackQuantity: true, Quantity: 8, ReservedQuantity: 2,
	}
	stockUntracked := &inventorymodel.StockEntity{
		ID: "33333333-3333-4333-8333-333333333333", ProjectID: projectID, WarehouseID: whActive.ID,
		SKUCode: "SKU-INF", TrackQuantity: false, Quantity: 0, ReservedQuantity: 0,
	}
	stockOtherProject := &inventorymodel.StockEntity{
		ID: "44444444-4444-4444-8444-444444444444", ProjectID: "proj-other", WarehouseID: whActive.ID,
		SKUCode: "SKU-OTHER", TrackQuantity: true, Quantity: 20, ReservedQuantity: 0,
	}
	stockOffWh := &inventorymodel.StockEntity{
		ID: "55555555-5555-4555-8555-555555555555", ProjectID: projectID, WarehouseID: whOff.ID,
		SKUCode: "SKU-OFF", TrackQuantity: true, Quantity: 20, ReservedQuantity: 0,
	}

	t.Run("出库严格校验未预占可用库存，刚好扣完可用量允许", func(t *testing.T) {
		plans, err := planBatchStockChanges(projectID, inventoryenums.DirectionOut, []inventorydto.BatchChangeStockItemReq{
			{StockID: stock1.ID, Quantity: 4}, // 10 - 6 = 4
			{StockID: stock2.ID, Quantity: 6}, // 8 - 2 = 6
		}, []*inventorymodel.StockEntity{stock1, stock2}, whByID)
		if err != nil {
			t.Fatalf("期望通过，实际失败: %v", err)
		}
		if len(plans) != 2 || plans[0].after != 6 || plans[0].delta != -4 || plans[1].after != 2 || plans[1].delta != -6 {
			t.Fatalf("计划结果异常: %+v", plans)
		}
	})

	t.Run("出库任一行超可用库存整批失败并返回可定位明细", func(t *testing.T) {
		plans, err := planBatchStockChanges(projectID, inventoryenums.DirectionOut, []inventorydto.BatchChangeStockItemReq{
			{StockID: stock2.ID, Quantity: 3}, // 合法
			{StockID: stock1.ID, Quantity: 5}, // 10 - 6 = 4 < 5，应拦截
		}, []*inventorymodel.StockEntity{stock1, stock2}, whByID)
		if err == nil || plans != nil {
			t.Fatalf("期望整批失败，实际 plans=%+v err=%v", plans, err)
		}
		if facing.KeyOf(err) != inventoryenums.ErrStockInsufficient {
			t.Fatalf("期望错误键 %s，实际 %v", inventoryenums.ErrStockInsufficient, err)
		}
		var be facing.BlockedError
		if !errors.As(err, &be) {
			t.Fatalf("期望 BlockedError，实际 %v", err)
		}
		blocked := be.BlockedItems()
		if len(blocked) != 1 || blocked[0].ID != stock1.ID || blocked[0].Name != "SKU-A" {
			t.Fatalf("错误明细应精确定位到 SKU-A: %+v", blocked)
		}
	})

	t.Run("出库拒绝未启用数量跟踪的行", func(t *testing.T) {
		_, err := planBatchStockChanges(projectID, inventoryenums.DirectionOut, []inventorydto.BatchChangeStockItemReq{
			{StockID: stockUntracked.ID, Quantity: 1},
		}, []*inventorymodel.StockEntity{stockUntracked}, whByID)
		if err == nil || facing.KeyOf(err) != inventoryenums.ErrStockInsufficient {
			t.Fatalf("未跟踪库存行出库应拒绝，实际: %v", err)
		}
	})

	t.Run("盘点调整低于预占量时拒绝并返回明细", func(t *testing.T) {
		_, err := planBatchStockChanges(projectID, inventoryenums.DirectionAdjust, []inventorydto.BatchChangeStockItemReq{
			{StockID: stock1.ID, Quantity: 5}, // reserved=6
		}, []*inventorymodel.StockEntity{stock1}, whByID)
		if err == nil || facing.KeyOf(err) != inventoryenums.ErrStockInsufficient {
			t.Fatalf("目标在库低于预占量应拒绝，实际: %v", err)
		}
		plans, err := planBatchStockChanges(projectID, inventoryenums.DirectionAdjust, []inventorydto.BatchChangeStockItemReq{
			{StockID: stock1.ID, Quantity: 6},
		}, []*inventorymodel.StockEntity{stock1}, whByID)
		if err != nil || len(plans) != 1 || plans[0].delta != -4 || plans[0].after != 6 {
			t.Fatalf("目标等于预占量应允许，实际 plans=%+v err=%v", plans, err)
		}
	})

	t.Run("跨工程归属或缺失库存行与停用仓全部拦截", func(t *testing.T) {
		_, err := planBatchStockChanges(projectID, inventoryenums.DirectionIn, []inventorydto.BatchChangeStockItemReq{
			{StockID: stockOtherProject.ID, Quantity: 1},
			{StockID: stockOffWh.ID, Quantity: 1},
		}, []*inventorymodel.StockEntity{stockOtherProject, stockOffWh}, whByID)
		if err == nil {
			t.Fatal("期望拦截跨工程行与停用仓行")
		}
		var be facing.BlockedError
		if !errors.As(err, &be) {
			t.Fatalf("期望 BlockedError，实际 %v", err)
		}
		blocked := be.BlockedItems()
		if len(blocked) != 2 || blocked[0].ReasonKey != inventoryenums.ErrStockNotFound || blocked[1].ReasonKey != inventoryenums.ErrWarehouseDisabled {
			t.Fatalf("错误明细不匹配: %+v", blocked)
		}
	})
}

func TestBatchChangeStockGuardrails(t *testing.T) {
	svc := &Service{}
	if _, err := svc.BatchChangeStock(context.Background(), nil); err == nil {
		t.Fatal("nil 请求应报错")
	}
	if _, err := svc.BatchChangeStock(context.Background(), &inventorydto.BatchChangeStockReq{
		Direction: "unknown", Items: []inventorydto.BatchChangeStockItemReq{{StockID: "11111111-1111-4111-8111-111111111111", Quantity: 1}},
	}); err == nil || facing.KeyOf(err) != inventoryenums.ErrStockDirectionInvalid {
		t.Fatalf("非法方向应返回 ErrStockDirectionInvalid，实际 %v", err)
	}
	if _, err := svc.BatchChangeStock(context.Background(), &inventorydto.BatchChangeStockReq{
		Direction: inventoryenums.DirectionIn,
	}); err == nil || facing.KeyOf(err) != inventoryenums.ErrStockLinesRequired {
		t.Fatalf("空明细应返回 ErrStockLinesRequired，实际 %v", err)
	}
	if _, err := svc.BatchChangeStock(context.Background(), &inventorydto.BatchChangeStockReq{
		Direction: inventoryenums.DirectionIn,
		Remark:    strings.Repeat("备", maxStockRemarkLen+1),
		Items:     []inventorydto.BatchChangeStockItemReq{{StockID: "11111111-1111-4111-8111-111111111111", Quantity: 1}},
	}); err == nil || facing.KeyOf(err) != inventoryenums.ErrStockRemarkTooLong {
		t.Fatalf("超长备注应返回 ErrStockRemarkTooLong，实际 %v", err)
	}
}

func TestSplitProductVariantName(t *testing.T) {
	cases := []struct {
		name      string
		skuName   string
		specValue string
		skuCode   string
		wantProd  string
		wantVar   string
	}{
		{
			name: "规格值存在且名称含斜杠后缀",
			skuName: "高山红茶 / 500g", specValue: "500g", skuCode: "TEA-500",
			wantProd: "高山红茶", wantVar: "500g",
		},
		{
			name: "规格值存在且名称含中文括号后缀",
			skuName: "龙井绿茶（特级250g）", specValue: "特级250g", skuCode: "LJ-250",
			wantProd: "龙井绿茶", wantVar: "特级250g",
		},
		{
			name: "规格值存在且名称不含后缀",
			skuName: "高山红茶", specValue: "礼盒装", skuCode: "TEA-GIFT",
			wantProd: "高山红茶", wantVar: "礼盒装",
		},
		{
			name: "无规格值时按分隔符拆商品名和口味",
			skuName: "气泡水 · 白桃味", specValue: "", skuCode: "SODA-PEACH",
			wantProd: "气泡水", wantVar: "白桃味",
		},
		{
			name: "纯商品名无分隔符时规格退回编码",
			skuName: "原味坚果", specValue: "", skuCode: "NUT-01",
			wantProd: "原味坚果", wantVar: "NUT-01",
		},
		{
			name: "空名称和空规格退回编码",
			skuName: "", specValue: "", skuCode: "SKU-RAW",
			wantProd: "SKU-RAW", wantVar: "SKU-RAW",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotProd, gotVar := splitProductVariantName(tc.skuName, tc.specValue, tc.skuCode)
			if gotProd != tc.wantProd || gotVar != tc.wantVar {
				t.Fatalf("splitProductVariantName(%q, %q, %q) = (%q, %q), want (%q, %q)",
					tc.skuName, tc.specValue, tc.skuCode, gotProd, gotVar, tc.wantProd, tc.wantVar)
			}
		})
	}
}
