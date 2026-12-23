package feature

import (
	"context"
	"testing"

	correctioncontract "go_wp/internal/module/correction/contract"
	correctionservice "go_wp/internal/module/correction/service"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchaseservice "go_wp/internal/module/purchase/service"
)

// 阶段 C：采购单收齐即冻结，录错只能走更正框架白名单；
// 更正运费只生成新版本、不回改库存成本，也不提供解冻入口。
func TestPurchaseOrderCorrectionKeepsStockCost(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	src := mustPurchaseSource(t, f, "SUP_CORR", "供应商更正", purchaseenums.SourceTypeExternal)
	p := mustProduct(t, f, "更正品")
	v := f.firstVariant(t, p.ID)
	order := mustPurchaseOrder(t, f, "PO-CORR-1", src.ID, wh.ID,
		[]purchasedto.PurchaseLineReq{purchaseLine(p, v, 3, 5)})

	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 3, "CORR-R1")
	// 收齐即冻结。
	if err := f.db.Exec("UPDATE inventory_purchase_orders SET remark = 'x' WHERE id = ?", order.ID).Error; err == nil {
		t.Fatalf("已收齐的采购单应被冻结触发器拒绝直接 UPDATE")
	}
	beforeCost := purchaseStockCost(t, f, v.ID, wh.ID)

	corr := correctionservice.NewService(f.db)
	purchaseservice.RegisterPurchaseCorrections(corr)
	for key, invalid := range map[string]string{"shipping_fee": "-9", "tax_fee": "0.123", "other_fee": "99999999999.99", "expected_at": "2026-02-31"} {
		if _, err := corr.Correct(ctx, &correctioncontract.CorrectReq{ProjectID: f.projectID, DocType: "purchase_order", DocID: order.ID, Reason: "更正", Changes: map[string]string{key: invalid}}); err == nil {
			t.Fatalf("无效更正 %s=%s", key, invalid)
		}
	}
	v0, err := corr.Correct(ctx, &correctioncontract.CorrectReq{ProjectID: f.projectID, DocType: "purchase_order", DocID: order.ID,
		Reason: "运费录入有误", Changes: map[string]string{"shipping_fee": "88.00"}})
	if err != nil {
		t.Fatalf("冻结单更正运费应成功: %v", err)
	}
	if v0.Version != 1 {
		t.Fatalf("首个更正版本号应为 1，实际 %d", v0.Version)
	}
	// 版本行落库。
	var n int64
	if qerr := f.db.Raw("SELECT COUNT(*) FROM doc_corrections WHERE doc_type = 'purchase_order' AND doc_id = ?",
		order.ID).Scan(&n).Error; qerr != nil {
		t.Fatalf("查更正版本失败: %v", qerr)
	}
	if n != 1 {
		t.Fatalf("应有 1 条更正版本，实际 %d", n)
	}
	// 本单运费已改。
	var fee float64
	if qerr := f.db.Raw("SELECT shipping_fee FROM inventory_purchase_orders WHERE id = ?", order.ID).Scan(&fee).Error; qerr != nil {
		t.Fatalf("读运费失败: %v", qerr)
	}
	if fee != 88.00 {
		t.Fatalf("更正后运费应为 88，实际 %.2f", fee)
	}
	// 库存成本不因更正运费而变。
	if after := purchaseStockCost(t, f, v.ID, wh.ID); after != beforeCost {
		t.Fatalf("更正运费不应回改库存成本：之前 %.2f，之后 %.2f", beforeCost, after)
	}
	// 白名单外字段必须拒绝。
	if _, berr := corr.Correct(ctx, &correctioncontract.CorrectReq{ProjectID: f.projectID, DocType: "purchase_order", DocID: order.ID,
		Reason: "想反完结", Changes: map[string]string{"status": "cancelled"}}); berr == nil {
		t.Fatalf("白名单外的字段（status）必须被拒绝")
	}
}

// purchaseStockCost 读仓库行成本（阶段 C 成本真源只在库存行）。
func purchaseStockCost(t *testing.T, f *purchaseFixture, variantID, warehouseID string) float64 {
	t.Helper()
	var sku string
	f.db.Raw("SELECT sku_code FROM product_variants WHERE id = ?", variantID).Scan(&sku)
	bare := sku
	for i := 0; i < len(sku); i++ {
		if sku[i] == '_' {
			bare = sku[i+1:]
			break
		}
	}
	var cost float64
	if err := f.db.Raw("SELECT COALESCE(cost_price, 0) FROM inventory_stocks "+
		"WHERE (variant_id = ? OR upper(sku_code) = upper(?)) AND warehouse_id = ? LIMIT 1",
		variantID, bare, warehouseID).Scan(&cost).Error; err != nil {
		t.Fatalf("读仓库成本失败: %v", err)
	}
	return cost
}
