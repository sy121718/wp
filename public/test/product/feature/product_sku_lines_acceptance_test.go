package feature

import (
	"context"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
)

// 阶段 D：简单商品按 sku_lines 构成上架；缺构成/引用停用 SKU 一律拒绝。
func TestSimpleProductPublishRequiresSKUComposition(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	price := 12.0
	p, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "简单帆布包", Slug: "simple-bag",
		ProductType: productenums.ProductTypeSimple, DefaultPrice: &price,
		SimpleSKULines: []productdto.SKULineReq{{SKUCode: "BAG-001", Qty: 2}},
	})
	if err != nil {
		t.Fatalf("建简单商品失败: %v", err)
	}
	seedSkuCostRow(t, f.db, f.projectID, "BAG-001", 3.5)

	published := productenums.StatusPublished
	if _, err = f.svc.Update(ctx, &productdto.UpdateReq{ID: p.ID, ProjectID: f.projectID, Status: &published}); err != nil {
		t.Fatalf("有构成且 SKU 启用时应可上架: %v", err)
	}

	// 清空构成 → 上架被拒。
	if _, err = f.svc.UpdateVariant(ctx, &productdto.UpdateVariantReq{ID: p.Variants[0].ID, SKULines: []productdto.SKULineReq{}}); err != nil {
		t.Fatalf("清空构成失败: %v", err)
	}
	draft := productenums.StatusDraft
	if _, err = f.svc.Update(ctx, &productdto.UpdateReq{ID: p.ID, ProjectID: f.projectID, Status: &draft}); err != nil {
		t.Fatalf("改回草稿失败: %v", err)
	}
	if _, err = f.svc.Update(ctx, &productdto.UpdateReq{ID: p.ID, ProjectID: f.projectID, Status: &published}); err == nil ||
		err.Error() != productenums.ErrPublishSKUMissing {
		t.Fatalf("清空构成后上架应报缺构成，实际 %v", err)
	}

	// 引用停用 SKU → 上架被拒。
	if _, err = f.svc.UpdateVariant(ctx, &productdto.UpdateVariantReq{
		ID: p.Variants[0].ID, SKULines: []productdto.SKULineReq{{SKUCode: "OFF-001", Qty: 1}},
	}); err != nil {
		t.Fatalf("写构成失败: %v", err)
	}
	if _, err = f.svc.Update(ctx, &productdto.UpdateReq{ID: p.ID, ProjectID: f.projectID, Status: &published}); err == nil ||
		err.Error() != productenums.ErrPublishSKUOff {
		t.Fatalf("引用未建档/停用 SKU 应报拒绝，实际 %v", err)
	}
}

// 阶段 D：套装禁自引/禁嵌套、数量校验与合法保存读回。
func TestBundleValidationAndSave(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	price := 9.0
	bundle, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "组合装", Slug: "bundle-a", ProductType: productenums.ProductTypeBundle, DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("建套装失败: %v", err)
	}
	simple, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "单件", Slug: "piece-a", ProductType: productenums.ProductTypeSimple, DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("建单件失败: %v", err)
	}
	other, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "另一套装", Slug: "bundle-b", ProductType: productenums.ProductTypeBundle, DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("建另一套装失败: %v", err)
	}

	// 自引
	if err := f.svc.SaveBundleItems(ctx, &productdto.SaveBundleReq{
		ProjectID: f.projectID, ProductID: bundle.ID,
		Items: []productdto.BundleItemReq{{ItemProductID: bundle.ID, MinQty: 1, DefaultQty: 1}},
	}); err == nil || err.Error() != productenums.ErrBundleSelf {
		t.Fatalf("自引应被拒，实际 %v", err)
	}
	// 嵌套套装
	if err := f.svc.SaveBundleItems(ctx, &productdto.SaveBundleReq{
		ProjectID: f.projectID, ProductID: bundle.ID,
		Items: []productdto.BundleItemReq{{ItemProductID: other.ID, MinQty: 1, DefaultQty: 1}},
	}); err == nil || err.Error() != productenums.ErrBundleNested {
		t.Fatalf("嵌套套装应被拒，实际 %v", err)
	}
	// 数量非法
	if err := f.svc.SaveBundleItems(ctx, &productdto.SaveBundleReq{
		ProjectID: f.projectID, ProductID: bundle.ID,
		Items: []productdto.BundleItemReq{{ItemProductID: simple.ID, MinQty: 3, DefaultQty: 1}},
	}); err == nil || err.Error() != productenums.ErrBundleQtyBad {
		t.Fatalf("默认数量小于最少应被拒，实际 %v", err)
	}
	// 合法保存并可读回
	if err := f.svc.SaveBundleItems(ctx, &productdto.SaveBundleReq{
		ProjectID: f.projectID, ProductID: bundle.ID,
		Items: []productdto.BundleItemReq{
			{ItemProductID: simple.ID, Sort: 0, MinQty: 1, DefaultQty: 2, MaxQty: intPtr(5)},
		},
	}); err != nil {
		t.Fatalf("合法套装保存失败: %v", err)
	}
	items, err := f.svc.BundleItems(ctx, f.projectID, bundle.ID)
	if err != nil || len(items) != 1 || items[0].ItemProductID != simple.ID || items[0].DefaultQty != 2 || !items[0].HasMaxQty {
		t.Fatalf("套装明细读回不对: %v / %+v", err, items)
	}
}

// 阶段 D：商品设置写审计；低于成本提醒只提示不拦截。
func TestProductSettingsAuditAndBelowCostWarning(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if err := f.svc.SaveProductSettings(ctx, f.projectID, &productdto.ProductSettingsResp{
		WarnBelowCost: true, DefaultBundleLayout: "grid",
	}, "1", "tester"); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	var n int64
	if err := f.db.Raw("SELECT COUNT(*) FROM setting_audit_logs WHERE project_id = ? AND module = 'product'", f.projectID).Scan(&n).Error; err != nil {
		t.Fatalf("查审计失败: %v", err)
	}
	if n != 1 {
		t.Fatalf("保存设置应写 1 条审计，实际 %d", n)
	}
	price := 5.0
	p, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "低价品", Slug: "low-price",
		ProductType: productenums.ProductTypeSimple, DefaultPrice: &price,
		SimpleSKULines: []productdto.SKULineReq{{SKUCode: "LOW-001", Qty: 1}},
	})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	seedSkuCostRow(t, f.db, f.projectID, "LOW-001", 20)
	detail, err := f.svc.Get(ctx, &productdto.GetReq{ID: p.ID, ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("读商品失败: %v", err)
	}
	warn := f.svc.BelowCostWarning(ctx, f.projectID, detail.Variants)
	if len(warn) != 1 || warn[0] != p.Variants[0].SKUCode {
		t.Fatalf("应提示低于成本的 SKU，实际 %v", warn)
	}
}

// 阶段 D：从 SKU 目录多选合成变量（10 个 SKU → 10 个变量，构成自引用）。
func TestSynthesizeVariantsFromSKUs(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	price := 1.0
	p, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "十色T恤", Slug: "ten-colors", ProductType: productenums.ProductTypeVariable, DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	codes := make([]string, 0, 10)
	for _, c := range []string{"C1", "C2", "C3", "C4", "C5", "C6", "C7", "C8", "C9", "C10"} {
		codes = append(codes, c)
	}
	res, err := f.svc.SynthesizeVariantsFromSKUs(ctx, &productdto.SynthesizeVariantsReq{
		ProjectID: f.projectID, ProductID: p.ID, AttributeName: "颜色", SKUCodes: codes,
	})
	if err != nil {
		t.Fatalf("合成变量失败: %v", err)
	}
	if res.Created != 10 {
		t.Fatalf("应合成 10 个变量，实际 %d", res.Created)
	}
	seen := 0
	for _, v := range res.Variants {
		if !strings.HasPrefix(v.SKUCode, "C") {
			continue
		}
		seen++
		if len(v.SKULines) != 1 || v.SKULines[0].Qty != 1 {
			t.Fatalf("变量应自引用构成: %+v", v)
		}
	}
	if seen != 10 {
		t.Fatalf("SKU 构成的变量应为 10 个，实际 %d", seen)
	}
}

func intPtr(v int) *int { return &v }

// 阶段 D：被套装引用的商品删除应返回明确业务错误，而不是裸 PG 外键报错。
func TestProductInBundleCannotBeDeleted(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	price := 3.0
	bundle, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "禁删套装", Slug: "bundle-del", ProductType: productenums.ProductTypeBundle, DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("建套装失败: %v", err)
	}
	piece, err := f.svc.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "被引用单件", Slug: "piece-del", ProductType: productenums.ProductTypeSimple, DefaultPrice: &price,
	})
	if err != nil {
		t.Fatalf("建单件失败: %v", err)
	}
	if err := f.svc.SaveBundleItems(ctx, &productdto.SaveBundleReq{
		ProjectID: f.projectID, ProductID: bundle.ID,
		Items: []productdto.BundleItemReq{{ItemProductID: piece.ID, MinQty: 1, DefaultQty: 1}},
	}); err != nil {
		t.Fatalf("套装保存失败: %v", err)
	}
	err = f.svc.Delete(ctx, &productdto.DeleteReq{ID: piece.ID, ProjectID: f.projectID})
	if err == nil || err.Error() != productenums.ErrProductInBundle {
		t.Fatalf("被套装引用的商品删除应报 pInBundle，实际 %v", err)
	}
}

func TestQuickVariantPreservesCompositeStock(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	price := 12.0
	p, err := f.svc.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "组合库存", Slug: "composite-stock", ProductType: productenums.ProductTypeSimple, DefaultPrice: &price, SimpleSKULines: []productdto.SKULineReq{{SKUCode: "SKU-A", Qty: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	v := p.Variants[0]
	if b := v.StockBinding; !b.Managed || b.Composite || b.SKUCode != "SKU-A" || b.Qty != 2 {
		t.Fatalf("单 SKU 初始化错误 %+v", b)
	}
	if err = f.svc.QuickUpdateVariant(ctx, &productdto.VariantQuickEditFormReq{ID: v.ID, ProjectID: f.projectID, ManageStock: "1"}, "test"); err == nil || err.Error() != productenums.ErrInvalidParam {
		t.Fatalf("非组合变体开启库存时不得遗漏仓库 SKU，实际 %v", err)
	}
	v, err = f.svc.UpdateVariant(ctx, &productdto.UpdateVariantReq{ID: v.ID, ProjectID: f.projectID, SKULines: []productdto.SKULineReq{{SKUCode: "SKU-A", Qty: 2}, {SKUCode: "SKU-B", Qty: 3}}})
	if err != nil {
		t.Fatal(err)
	}
	if !v.StockBinding.Composite || !v.StockBinding.Managed || v.StockBinding.SKUCode != "" {
		t.Fatalf("组合构成不应投影为单项 %+v", v.StockBinding)
	}
	price = 18
	for _, mode := range []string{"0", "1"} {
		if err = f.svc.QuickUpdateVariant(ctx, &productdto.VariantQuickEditFormReq{ID: v.ID, ProjectID: f.projectID, ManageStock: mode, WarehouseSKU: "SKU-A", Price: &price}, "test"); err == nil || err.Error() != productenums.ErrInvalidParam {
			t.Fatalf("过期快捷表单应拒绝覆盖组合，实际 %v", err)
		}
	}
	if err = f.svc.QuickUpdateVariant(ctx, &productdto.VariantQuickEditFormReq{ID: v.ID, ProjectID: f.projectID, ManageStock: "1", Price: &price}, "test"); err != nil {
		t.Fatal(err)
	}
	detail, err := f.svc.Get(ctx, &productdto.GetReq{ID: p.ID, ProjectID: f.projectID})
	if err != nil {
		t.Fatal(err)
	}
	got := detail.Variants[0]
	if got.Price != price || len(got.SKULines) != 2 || got.SKULines[0] != v.SKULines[0] || got.SKULines[1] != v.SKULines[1] {
		t.Fatalf("编辑价格不应损坏组合 %+v", got)
	}
}
