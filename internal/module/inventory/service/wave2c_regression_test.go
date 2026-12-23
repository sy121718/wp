package inventoryservice

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
)

func TestWeightedInboundCostMultiPrice(t *testing.T) {
	k := stockKey{warehouseID: "wh-1", skuCode: "SKU-1"}
	c1, c2 := 10.0, 20.0
	items := []changeItem{
		{key: k, direction: inventoryenums.DirectionIn, quantity: 5, cost: &c1},
		{key: k, direction: inventoryenums.DirectionIn, quantity: 15, cost: &c2},
		// 未带成本的入库行不拉低加权均价
		{key: k, direction: inventoryenums.DirectionIn, quantity: 10, cost: nil},
	}
	qty, unit, ok := weightedInboundCost(items, k)
	if !ok || qty != 20 || math.Abs(unit-17.5) > 1e-9 {
		t.Fatalf("期望 (20, 17.5, true)，实际 (%d, %v, %v)", qty, unit, ok)
	}
	// 与现有在库 10 件 @ 10 元合并：(10*10 + 20*17.5)/30 = 15
	prev := 10.0
	avg := movingAverageUnitCost(10, &prev, qty, unit)
	if math.Abs(avg-15.0) > 1e-9 {
		t.Fatalf("移动加权平均期望 15，实际 %v", avg)
	}
}

func TestOutboundShipLinesRequiresValidWarehouseUUID(t *testing.T) {
	byID := map[string]*inventorymodel.OutboundItemEntity{
		"item-1": {ID: "item-1", SKUCode: "SKU-1", Quantity: 2},
	}
	for _, wh := range []string{"", "   ", "not-a-uuid"} {
		_, err := outboundShipLines(&inventorydto.ShipOutboundReq{
			ItemID:        []string{"item-1"},
			ItemShipQty:   []string{"2"},
			ItemWarehouse: []string{wh},
		}, byID)
		if err == nil || !strings.Contains(err.Error(), inventoryenums.ErrInvalidParam) {
			t.Fatalf("实发仓 %q 应返回 ErrInvalidParam，实际 %v", wh, err)
		}
	}
	validWH := "11111111-1111-4111-8111-111111111111"
	lines, err := outboundShipLines(&inventorydto.ShipOutboundReq{
		ItemID:        []string{"item-1"},
		ItemShipQty:   []string{"2"},
		ItemWarehouse: []string{validWH},
	}, byID)
	if err != nil || len(lines) != 1 || lines[0].WarehouseID != validWH {
		t.Fatalf("合法实发仓应通过，实际 (%+v, %v)", lines, err)
	}
}

func TestRevalueCostAndFreightRejectNaNInf(t *testing.T) {
	s := &Service{}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1} {
		if _, err := s.RevalueCost(context.Background(), &inventorycontract.CostRevaluationReq{
			Reason:    "reval",
			AfterCost: bad,
		}); err == nil {
			t.Fatalf("RevalueCost 应拒绝 %v", bad)
		}
		v := bad
		if _, err := normalizeFreight(&v); err == nil {
			t.Fatalf("normalizeFreight 应拒绝 %v", bad)
		}
	}
}

func TestPlanCrossWarehouseReserveDuplicateSKU(t *testing.T) {
	rows := []*inventorymodel.WarehouseSKURow{
		{ID: "s1", WarehouseID: "w1", SKUCode: "SKU-A", Quantity: 5, ReservedQuantity: 0, DeductPriority: 1},
	}
	_, err := planCrossWarehouseReserve(rows, []inventorycontract.SKULine{
		{SKUCode: "SKU-A", Quantity: 3},
		{SKUCode: "SKU-A", Quantity: 3},
	})
	if err == nil || !strings.Contains(err.Error(), inventoryenums.ErrStockInsufficient) {
		t.Fatalf("重复 SKU 超量预占应拒绝，实际 %v", err)
	}
	allocs, err := planCrossWarehouseReserve(rows[:0], nil)
	if err != nil || len(allocs) != 0 {
		t.Fatalf("空行应返回空结果，实际 (%+v, %v)", allocs, err)
	}
}

func TestStockFactRowColumnTagsMatchQueryAliases(t *testing.T) {
	typ := reflect.TypeOf(inventorymodel.StockFactRow{})
	for field, want := range map[string]string{
		"Name":     "column:sku_name",
		"ImageURL": "column:sku_image_url",
	} {
		f, ok := typ.FieldByName(field)
		if !ok {
			t.Fatalf("StockFactRow 缺少字段 %s", field)
		}
		if got := f.Tag.Get("gorm"); got != want {
			t.Fatalf("StockFactRow.%s gorm tag 期望 %q，实际 %q", field, want, got)
		}
	}
}
