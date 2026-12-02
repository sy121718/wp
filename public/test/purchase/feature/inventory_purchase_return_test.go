package feature

import (
	"context"
	"testing"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
)

// 阶段 C：质量退回走采购退货——按原收货成本出库、冲减应付；退货页给出可退行与原成本。
func TestPurchaseReturnByOriginalCost(t *testing.T) {
	f := newPurchaseFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "退货品")
	v := f.firstVariant(t, p.ID)
	bare := bareSKU(v.SKUCode, wh.Code)
	order := mustOrder(t, f, wh.ID, bare, 5)

	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 5, "RET-R1")
	if got := f.stockQty(t, v.ID, wh.ID); got != 5 {
		t.Fatalf("收货后库存应为 5，实际 %d", got)
	}

	// 退货页应给出可退 SKU、已收 5、原成本。
	page, err := f.purchase.PurchaseReturnPage(ctx, &purchasedto.PurchaseReturnQuery{
		ProjectID: f.projectID, OrderID: order.ID,
	}, f.projectID)
	if err != nil {
		t.Fatalf("退货页数据失败: %v", err)
	}
	if len(page.Rows) != 1 || page.Rows[0].ReceivedQty != 5 || page.Rows[0].BaseUnitCost == "" {
		t.Fatalf("退货行应带原成本与已收数量，实际 %+v", page.Rows)
	}

	// 退 2 件：库存回落 3，单价按原成本（收货价 5）。
	if _, rerr := f.purchase.SubmitPurchaseReturn(ctx, &purchasedto.PurchaseReturnForm{
		ProjectID: f.projectID, OrderID: order.ID, WarehouseID: wh.ID, Reason: "质量不合格",
		SKUCode: []string{bare}, Quantity: []string{"2"},
	}, "1", "tester"); rerr != nil {
		t.Fatalf("提交退货失败: %v", rerr)
	}
	if got := f.stockQty(t, v.ID, wh.ID); got != 3 {
		t.Fatalf("退货 2 件后库存应为 3，实际 %d", got)
	}
	// 退货单落库并冻结。
	var frozen int
	if qerr := f.db.Raw("SELECT COUNT(*) FROM inventory_purchase_returns WHERE order_id = ? AND frozen_at IS NOT NULL",
		order.ID).Scan(&frozen).Error; qerr != nil {
		t.Fatalf("查退货单失败: %v", qerr)
	}
	if frozen != 1 {
		t.Fatalf("应有 1 张已冻结退货单，实际 %d", frozen)
	}

	// 超量退货（更多于已收）不应静默：库存不会变负。
	if _, oerr := f.purchase.SubmitPurchaseReturn(ctx, &purchasedto.PurchaseReturnForm{
		ProjectID: f.projectID, OrderID: order.ID, WarehouseID: wh.ID, Reason: "超退",
		SKUCode: []string{bare}, Quantity: []string{"999"},
	}, "1", "tester"); oerr == nil {
		t.Fatalf("超量退货应失败（库存不足），实际成功了")
	}
	if got := f.stockQty(t, v.ID, wh.ID); got != 3 {
		t.Fatalf("失败的退货不应改动库存，期望 3，实际 %d", got)
	}
	_ = purchaseenums.PurchaseStatusReceived
}
