package feature

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
)

// 阶段 C：质量退回走采购退货——按原收货成本出库、冲减应付；退货页给出可退行与原成本。
func TestPurchaseReturnByOriginalCost(t *testing.T) {
	f := newVoucherOptionalFixture(t)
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
		SKUCode: []string{strings.ToLower(bare)}, Quantity: []string{"2"},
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

func TestPurchaseReturnTracksReceivingWarehouse(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()
	a := f.createWarehouse(t, "SZ", "苏州仓", true)
	b := f.createWarehouse(t, "SH", "上海仓", false)
	v := f.firstVariant(t, mustProduct(t, f, "退货换仓").ID)
	sku := bareSKU(v.SKUCode, a.Code)
	order := mustOrder(t, f, a.ID, sku, 6)
	receive := func(wh, id string, qty int, price float64) {
		t.Helper()
		_, err := f.purchase.RegisterReceipt(ctx, &purchasedto.RegisterReceiptReq{
			ProjectID: f.projectID, OrderID: order.ID, WarehouseID: wh, RequestID: id,
			Lines: []purchasedto.ReceiptLineReq{{LineID: order.Lines[0].ID, Quantity: qty, UnitPrice: &price}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	page := func(wh string) *purchasedto.PurchaseReturnPageResp {
		t.Helper()
		out, err := f.purchase.PurchaseReturnPage(ctx, &purchasedto.PurchaseReturnQuery{OrderID: order.ID, WarehouseID: wh}, f.projectID)
		if err != nil || len(out.Rows) != 1 {
			t.Fatalf("退货行错误 %+v %v", out, err)
		}
		return out
	}
	submit := func(wh string, qty ...string) error {
		t.Helper()
		var skus []string
		for range qty {
			skus = append(skus, sku)
		}
		_, err := f.purchase.SubmitPurchaseReturn(ctx, &purchasedto.PurchaseReturnForm{ProjectID: f.projectID, OrderID: order.ID, WarehouseID: wh, SKUCode: skus, Quantity: qty, Reason: "测试"}, "1", "tester")
		return err
	}
	receive(b.ID, "WH-B", 2, 7)
	if got := page(""); got.WarehouseID != b.ID || got.Rows[0].ReturnableQty != 2 {
		t.Fatalf("未使用实际入库仓 %+v", got)
	}
	if err := submit(a.ID, "1"); err == nil {
		t.Fatal("未收货仓不能退货")
	}
	receive(a.ID, "WH-A", 4, 5)
	if err := submit(b.ID, "2", "1"); err == nil {
		t.Fatal("同仓重复 SKU 不可借用另一仓额度")
	}
	if err := submit(b.ID, "1"); err != nil {
		t.Fatal(err)
	}
	got := page(b.ID)
	if len(got.Warehouses) != 2 || got.Rows[0].ReturnableQty != 1 || got.Rows[0].ReceivedQty != 2 || got.Rows[0].BaseUnitCost != "7.00" {
		t.Fatalf("退货后的 B 仓状态错误 %+v", got)
	}
	if got := page(a.ID); got.Rows[0].ReturnableQty != 4 || got.Rows[0].BaseUnitCost != "5.00" {
		t.Fatalf("A 仓被污染 %+v", got)
	}
	if err := submit(b.ID, "2"); err == nil {
		t.Fatal("已退部分不能重复退")
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/inventory/purchases/return-form?projectId="+f.projectID+"&orderId="+order.ID+"&warehouseId="+b.ID, nil))
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `name="warehouseId" value="`+b.ID+`"`) || !strings.Contains(body, `warehouseId=`+a.ID) || !strings.Contains(body, `max="1"`) {
		t.Fatalf("退货抽屉错误 %d %s", rec.Code, body)
	}
	var total float64
	if err := f.db.Raw("SELECT SUM(base_total) FROM inventory_purchase_returns WHERE order_id = ?", order.ID).Scan(&total).Error; err != nil || total != 7 {
		t.Fatalf("冻结成本错误 %v %v", total, err)
	}
}

func TestPurchaseReturnRollsBackUntrackedStock(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	v := f.firstVariant(t, mustProduct(t, f, "停跟踪").ID)
	sku := bareSKU(v.SKUCode, wh.Code)
	order := mustOrder(t, f, wh.ID, sku, 2)
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 2, "RETURN-STOCK")
	result := f.db.Exec("UPDATE inventory_stocks SET quantity=0, track_quantity=false WHERE warehouse_id=? AND upper(sku_code)=upper(?)", wh.ID, sku)
	if result.Error != nil || result.RowsAffected != 1 {
		t.Fatalf("库存预置失败 %v %d", result.Error, result.RowsAffected)
	}
	_, err := f.purchase.SubmitPurchaseReturn(context.Background(), &purchasedto.PurchaseReturnForm{
		ProjectID: f.projectID, OrderID: order.ID, WarehouseID: wh.ID, Reason: "质量问题",
		SKUCode: []string{sku}, Quantity: []string{"1"},
	}, "1", "tester")
	if err == nil {
		t.Fatal("不跟踪库存不能直接生成已冻结退货单")
	}
	var count int
	if err := f.db.Raw("SELECT COUNT(*) FROM inventory_purchase_returns WHERE order_id=?", order.ID).Scan(&count).Error; err != nil || count != 0 {
		t.Fatalf("退货未整单回滚 %d %v", count, err)
	}
}
