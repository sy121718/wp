package inventoryservice

import (
	"context"
	"errors"
	"testing"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
)

func TestAllSKUsNormal(t *testing.T) {
	// 编译期与运行期均确保 *Service 满足窄只读契约 WarehouseSKUNormalChecker。
	var _ inventorycontract.WarehouseSKUNormalChecker = (*Service)(nil)

	svc := &Service{}
	ctx := context.Background()

	t.Run("全部 SKU 在启用可售仓存在启用库存行且主档正常时返回 true", func(t *testing.T) {
		ok, err := svc.allSKUsNormalWithLoader(ctx, "proj-1", []string{"sku-a", " SKU-B ", "SKU-A"},
			func(_ context.Context, _ string, codes []string) ([]*inventorymodel.StockCandidatesRow, map[string]*inventorymodel.SKUEntity, error) {
				if len(codes) != 2 || codes[0] != "SKU-A" || codes[1] != "SKU-B" {
					t.Fatalf("应去重并规范化为大写: %+v", codes)
				}
				return []*inventorymodel.StockCandidatesRow{
						{ID: "s1", WarehouseID: "wh-1", SKUCode: "SKU-A"},
						{ID: "s2", WarehouseID: "wh-2", SKUCode: "sku-b"},
					}, map[string]*inventorymodel.SKUEntity{
						"SKU-A": {SKUCode: "SKU-A", Status: inventoryenums.StatusActive},
					}, nil
			})
		if err != nil || !ok {
			t.Fatalf("期望 (true, nil)，实际 (%v, %v)", ok, err)
		}
	})

	t.Run("任一 SKU 缺少启用可售仓的启用库存行（如停用仓/不可售/已删/货行停用）返回 false", func(t *testing.T) {
		ok, err := svc.allSKUsNormalWithLoader(ctx, "proj-1", []string{"SKU-A", "SKU-MISSING"},
			func(_ context.Context, _ string, _ []string) ([]*inventorymodel.StockCandidatesRow, map[string]*inventorymodel.SKUEntity, error) {
				return []*inventorymodel.StockCandidatesRow{
					{ID: "s1", WarehouseID: "wh-1", SKUCode: "SKU-A"},
				}, nil, nil
			})
		if err != nil || ok {
			t.Fatalf("期望 (false, nil)，实际 (%v, %v)", ok, err)
		}
	})

	t.Run("SKU 主档已停用时即使存在库存行也返回 false", func(t *testing.T) {
		ok, err := svc.allSKUsNormalWithLoader(ctx, "proj-1", []string{"SKU-A"},
			func(_ context.Context, _ string, _ []string) ([]*inventorymodel.StockCandidatesRow, map[string]*inventorymodel.SKUEntity, error) {
				return []*inventorymodel.StockCandidatesRow{
						{ID: "s1", WarehouseID: "wh-1", SKUCode: "SKU-A"},
					}, map[string]*inventorymodel.SKUEntity{
						"SKU-A": {SKUCode: "SKU-A", Status: inventoryenums.StatusDisabled},
					}, nil
			})
		if err != nil || ok {
			t.Fatalf("期望 (false, nil)，实际 (%v, %v)", ok, err)
		}
	})

	t.Run("空列表或包含空白 SKU 直接返回 false 且不触发查库", func(t *testing.T) {
		called := false
		loader := func(_ context.Context, _ string, _ []string) ([]*inventorymodel.StockCandidatesRow, map[string]*inventorymodel.SKUEntity, error) {
			called = true
			return nil, nil, nil
		}
		for _, input := range [][]string{nil, {}, {"SKU-A", "   "}} {
			ok, err := svc.allSKUsNormalWithLoader(ctx, "proj-1", input, loader)
			if err != nil || ok || called {
				t.Fatalf("输入 %v 期望 (false, nil) 且不查库，实际 ok=%v err=%v called=%v", input, ok, err, called)
			}
		}
	})

	t.Run("查询失败透传错误", func(t *testing.T) {
		wantErr := errors.New("db failure")
		ok, err := svc.allSKUsNormalWithLoader(ctx, "proj-1", []string{"SKU-A"},
			func(_ context.Context, _ string, _ []string) ([]*inventorymodel.StockCandidatesRow, map[string]*inventorymodel.SKUEntity, error) {
				return nil, nil, wantErr
			})
		if ok || !errors.Is(err, wantErr) {
			t.Fatalf("期望透传错误，实际 (%v, %v)", ok, err)
		}
	})

	t.Run("缺少工程作用域时拒绝", func(t *testing.T) {
		ok, err := svc.AllSKUsNormal(ctx, "", []string{"SKU-A"})
		if ok || err == nil {
			t.Fatalf("空工程应返回错误，实际 (%v, %v)", ok, err)
		}
	})
}
