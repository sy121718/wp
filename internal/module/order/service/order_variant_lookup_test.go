package orderservice

import (
	"context"
	"testing"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/facing"
)

type stubLookupProduct struct {
	options []*productcontract.VariantOptionResp
	snaps   map[string]*productcontract.VariantSnapshot
	avail   map[string]int
}

func (p *stubLookupProduct) ListVariantOptions(_ context.Context, _ *productcontract.ListVariantOptionReq) ([]*productcontract.VariantOptionResp, error) {
	return p.options, nil
}

func (p *stubLookupProduct) VariantSnapshots(_ context.Context, variantIDs []string, _ string) ([]*productcontract.VariantSnapshot, error) {
	out := make([]*productcontract.VariantSnapshot, 0, len(variantIDs))
	for _, id := range variantIDs {
		if sn := p.snaps[id]; sn != nil {
			out = append(out, sn)
		}
	}
	return out, nil
}

func (p *stubLookupProduct) VariantSKUCodes(_ context.Context, _ string, variantIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(variantIDs))
	for _, id := range variantIDs {
		if sn := p.snaps[id]; sn != nil {
			out[id] = sn.SKU
		}
	}
	return out, nil
}

func (p *stubLookupProduct) CheckoutSnapshotsTx(_ context.Context, _ *gorm.DB, _ string, ids []string) (map[string]*productcontract.VariantSnapshot, error) {
	out := make(map[string]*productcontract.VariantSnapshot, len(ids))
	for _, id := range ids {
		if sn := p.snaps[id]; sn != nil {
			out[id] = sn
		}
	}
	return out, nil
}

func (p *stubLookupProduct) VariantAvailabilities(_ context.Context, _ string, variantIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(variantIDs))
	for _, id := range variantIDs {
		if n, ok := p.avail[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

type stubLookupProductNoAvail struct {
	*stubLookupProduct
}

func (p *stubLookupProductNoAvail) VariantAvailabilities(_ context.Context, _ string, _ []string) (map[string]int, error) {
	return nil, nil
}

type stubLookupInventory struct {
	inventorycontract.InventoryService
	bySKU map[string]int
}

func (s *stubLookupInventory) AvailableBySKU(_ context.Context, _ string, skuCodes []string) ([]*inventorycontract.SKUAvailability, error) {
	out := make([]*inventorycontract.SKUAvailability, 0, len(skuCodes))
	for _, code := range skuCodes {
		out = append(out, &inventorycontract.SKUAvailability{SKUCode: code, Known: true, Available: s.bySKU[code]})
	}
	return out, nil
}

func (s *stubLookupInventory) Reserve(context.Context, inventorycontract.Ref, []inventorycontract.SKULine) ([]*inventorycontract.ReserveResult, error) {
	return nil, nil
}

func (s *stubLookupInventory) Release(context.Context, inventorycontract.Ref) error { return nil }

func (s *stubLookupInventory) CostBySKU(context.Context, string, []string) (map[string]float64, error) {
	return nil, nil
}

func TestLookupOrderVariantsSearchAndBundleAvailability(t *testing.T) {
	prod := &stubLookupProduct{
		options: []*productcontract.VariantOptionResp{
			{VariantID: "v-1", ProductID: "p-1", ProductName: "经典T恤", SKUCode: "TEE-BLK-M", Price: 4900, Enabled: true},
			{VariantID: "v-2", ProductID: "p-2", ProductName: "旅行套装", SKUCode: "KIT-PRO", Price: 19900, Enabled: true},
			{VariantID: "v-3", ProductID: "p-3", ProductName: "停用商品", SKUCode: "KIT-OFF", Price: 9900, Enabled: false},
			{VariantID: "v-4", ProductID: "p-1", ProductName: "经典T恤", SKUCode: "TEE-BLK-L", Price: 4900, Enabled: true},
		},
		snaps: map[string]*productcontract.VariantSnapshot{
			"v-1": {VariantID: "v-1", ProductID: "p-1", ProductName: "经典T恤", VariantLabel: "黑色 / M", SKU: "TEE-BLK-M", Price: 4900, Enabled: true},
			"v-2": {
				VariantID: "v-2", ProductID: "p-2", ProductName: "旅行套装", VariantLabel: "豪华版", SKU: "KIT-PRO", Price: 19900, Enabled: true, IsBundle: true,
				SKULines: []productcontract.SKUVariantLine{{SKUCode: "COMP-A", Qty: 2}, {SKUCode: "COMP-B", Qty: 1}},
			},
			"v-3": {VariantID: "v-3", ProductID: "p-3", ProductName: "停用商品", SKU: "KIT-OFF", Price: 9900, Enabled: false},
			"v-4": {VariantID: "v-4", ProductID: "p-1", ProductName: "经典T恤", VariantLabel: "黑色 / L", SKU: "TEE-BLK-L", Price: 4900, Enabled: true},
		},
		avail: map[string]int{"v-1": 12, "v-2": 5, "v-4": 8},
	}
	svc := &Service{product: prod}

	t.Run("缺工程报错", func(t *testing.T) {
		if _, err := svc.LookupOrderVariants(context.Background(), &orderdto.OrderVariantLookupQuery{Project: "", Keyword: "tee", Limit: 10}); facing.KeyOf(err) != orderenums.ErrProjectRequired {
			t.Fatalf("期望 %s，实际 %v", orderenums.ErrProjectRequired, err)
		}
	})

	t.Run("精确 SKU 排序优先且过滤停用项", func(t *testing.T) {
		items, err := svc.LookupOrderVariants(context.Background(), &orderdto.OrderVariantLookupQuery{Project: "proj-1", Keyword: "tee-blk-l", Limit: 10})
		if err != nil {
			t.Fatalf("检索失败: %v", err)
		}
		if len(items) != 1 || items[0].VariantID != "v-4" || items[0].PriceText != "49.00" || !items[0].HasAvailable || items[0].Available != 8 {
			t.Fatalf("精确匹配结果异常: %+v", items)
		}
	})

	t.Run("按套餐组件 SKU 命中并带出 sku_lines 与可售库存", func(t *testing.T) {
		items, err := svc.LookupOrderVariants(context.Background(), &orderdto.OrderVariantLookupQuery{Project: "proj-1", Keyword: "comp-a", Limit: 10})
		if err != nil {
			t.Fatalf("检索失败: %v", err)
		}
		if len(items) != 1 || items[0].VariantID != "v-2" || !items[0].IsBundle || len(items[0].SKULines) != 2 || items[0].Available != 5 {
			t.Fatalf("套餐检索结果异常: %+v", items)
		}
	})

	t.Run("商品端口未返回可售时回退按组件 SKU 计算套餐最大可售套数", func(t *testing.T) {
		fallbackSvc := &Service{
			product:   &stubLookupProductNoAvail{stubLookupProduct: prod},
			inventory: &stubLookupInventory{bySKU: map[string]int{"COMP-A": 7, "COMP-B": 10}}, // floor(7/2)=3, floor(10/1)=10 => 3
		}
		items, err := fallbackSvc.LookupOrderVariants(context.Background(), &orderdto.OrderVariantLookupQuery{Project: "proj-1", Keyword: "KIT-PRO", Limit: 10})
		if err != nil {
			t.Fatalf("检索失败: %v", err)
		}
		if len(items) != 1 || !items[0].HasAvailable || items[0].Available != 3 {
			t.Fatalf("套餐可售兜底计算异常: %+v", items)
		}
	})
}
