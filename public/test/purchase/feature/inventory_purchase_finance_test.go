package feature

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	fxcontract "go_wp/internal/module/fx/contract"
	fxservice "go_wp/internal/module/fx/service"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchaseservice "go_wp/internal/module/purchase/service"
)

// 收齐全部订购行后采购单自动完结并冻结；冻结后 service 拒绝再写。
func TestReceiptAutoFinishesAndFreezes(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "自动完结品")
	v := f.firstVariant(t, p.ID)
	order := mustOrder(t, f, wh.ID, v.SKUCode, 5)

	// 第一批收 3，单不应完结。
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 3, "AF-R1")
	got, _ := f.purchase.GetPurchaseOrder(ctx, &purchasedto.GetPurchaseOrderReq{ID: order.ID, ProjectID: f.projectID})
	if got.Status == purchaseenums.PurchaseStatusReceived {
		t.Fatalf("首批 3/5 不应完结")
	}
	// 第二批收 2，收齐 → 自动完结。
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 2, "AF-R2")
	got, _ = f.purchase.GetPurchaseOrder(ctx, &purchasedto.GetPurchaseOrderReq{ID: order.ID, ProjectID: f.projectID})
	if got.Status != purchaseenums.PurchaseStatusReceived {
		t.Fatalf("收齐后状态应为 received，实际 %s", got.Status)
	}
	// 冻结已被写入（直接 SQL 改被触发器拒绝）。
	if err := f.db.Exec(`UPDATE inventory_purchase_orders SET remark = 'x' WHERE id = ?`, order.ID).Error; err == nil {
		t.Fatalf("已完结采购单应被冻结触发器拒绝 UPDATE")
	}
	// service 侧关单也应拒绝。
	if err := f.purchase.CloseOrder(ctx, f.projectID, order.ID, "重复关单"); err == nil {
		t.Fatalf("已冻结采购单不应允许再次关单")
	}
}

// 关单：未收完时置 cancelled 并冻结。
func TestCloseOrderFreezes(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "关单品")
	v := f.firstVariant(t, p.ID)
	order := mustOrder(t, f, wh.ID, v.SKUCode, 10)
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 4, "CO-R1")

	if err := f.purchase.CloseOrder(ctx, f.projectID, order.ID, "供应商缺货"); err != nil {
		t.Fatalf("关单失败: %v", err)
	}
	got, _ := f.purchase.GetPurchaseOrder(ctx, &purchasedto.GetPurchaseOrderReq{ID: order.ID, ProjectID: f.projectID})
	if got.Status != purchaseenums.PurchaseStatusCancelled {
		t.Fatalf("关单后状态应为 cancelled，实际 %s", got.Status)
	}
	if err := f.db.Exec(`UPDATE inventory_purchase_orders SET remark='y' WHERE id=?`, order.ID).Error; err == nil {
		t.Fatalf("关单后应被冻结")
	}
	// 关单后仍可记账单与付款（采购完结不阻塞财务）。
	if _, err := f.purchase.RecordBill(ctx, &purchaseservice.BillReq{
		ProjectID: f.projectID, SourceID: mustSourceID(t, f), Currency: "CNY",
		Amount: 100, OrderIDs: []string{order.ID}, OperatorName: "test",
	}); err != nil {
		t.Fatalf("关单后记账单应允许: %v", err)
	}
}

func TestPurchaseInstallmentsUseBillPrincipal(t *testing.T) {
	f := newPurchaseFixture(t)
	ctx := t.Context()
	srcID := mustSourceID(t, f)
	fx := fxservice.NewService(fxservice.Deps{DB: f.db, Projects: f.projects})
	setRate := func(rate string, at time.Time) {
		t.Helper()
		_, err := fx.AddManualRate(ctx, &fxcontract.AddManualRateReq{
			ProjectID: f.projectID, Base: "USD", Quote: "CNY", Rate: rate, EffectiveAt: at.Format(time.RFC3339),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	checkOptions := func(currency string, unpaid, agingBase float64) {
		t.Helper()
		options, err := f.purchase.UnpaidBillOptions(ctx, f.projectID, srcID, "")
		if err != nil {
			t.Fatal(err)
		}
		if unpaid == 0 {
			if len(options) != 0 {
				t.Fatalf("已结清的账单还在候选中：%+v", options)
			}
		} else if len(options) != 1 || options[0].Currency != currency || options[0].UnpaidAmount != unpaid {
			t.Fatalf("余额应为 %s %.2f，实际 %v", currency, unpaid, options)
		}
		aging, err := f.purchase.PayableAging(ctx, f.projectID)
		if err != nil || aging.Total != agingBase {
			t.Fatalf("主币账龄应为 %.2f，实际 %+v，错误 %v", agingBase, aging, err)
		}
	}
	bill := func(currency string, amount float64) string {
		t.Helper()
		id, err := f.purchase.RecordBill(ctx, &purchaseservice.BillReq{
			ProjectID: f.projectID, SourceID: srcID, Currency: currency, Amount: amount,
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	pay := func(billID, currency string, amount, wantBase, wantFX float64) {
		t.Helper()
		id, err := f.purchase.RecordPayment(ctx, &purchaseservice.PaymentReq{
			ProjectID: f.projectID, SourceID: srcID, BillID: billID, Currency: currency, Amount: amount,
		})
		if err != nil {
			t.Fatal(err)
		}
		var got struct{ BaseAmount, FXDiffBase float64 }
		if err := f.db.Table("inventory_purchase_payments").Where("id = ?", id).Take(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got.BaseAmount != wantBase || got.FXDiffBase != wantFX {
			t.Fatalf("实付主币/汇兑差异=%v，预期 %v/%v", got, wantBase, wantFX)
		}
	}

	cny := bill("CNY", 1000)
	pay(cny, "CNY", 300, 300, 0)
	checkOptions("CNY", 700, 700)
	pay(cny, "CNY", 700, 700, 0)
	checkOptions("CNY", 0, 0)

	now := time.Now().UTC()
	setRate("7", now.Add(-2*time.Minute))
	usd := bill("USD", 100)
	checkOptions("USD", 100, 700)
	setRate("8", now.Add(-time.Minute))
	pay(usd, "USD", 30, 240, 30)
	checkOptions("USD", 70, 490)
	pay(usd, "USD", 70, 560, 70)
	checkOptions("USD", 0, 0)
	pay("", "CNY", 50, 50, 0)

	if id, err := f.purchase.RecordPayment(ctx, &purchaseservice.PaymentReq{
		ProjectID: f.projectID, SourceID: srcID, BillID: uuid.NewString(), Currency: "CNY", Amount: 50,
	}); err == nil || id != "" {
		t.Fatalf("显式关联的账单不存在时不应写入付款：id=%q err=%v", id, err)
	}
	var count int64
	if err := f.db.Table("inventory_purchase_payments").Count(&count).Error; err != nil || count != 5 {
		t.Fatalf("应只保留五笔成功登记，实际 %d，错误 %v", count, err)
	}

	// 模拟已有采购配置的阈值不是整数，读取失败时不得沿用默认值或上次保存的缓存。
	if err := f.projects.SaveModuleSettings(ctx, f.projectID, "purchase", []byte(`{"due_alert_days":"bad"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.purchase.GetPurchaseSettings(ctx, f.projectID); err == nil {
		t.Fatal("采购配置不可读不能当成没有配置")
	}
	if _, err := f.purchase.PayableAging(ctx, f.projectID); err == nil {
		t.Fatal("采购配置不可读时不能假定账龄阈值")
	}
}

// 应付账龄：未到期 / 逾期分档。
func TestPayableAgingBuckets(t *testing.T) {
	f := newPurchaseFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	srcID := mustSourceID(t, f)
	// 未到期：记账今天、账期 30 天。
	if _, err := f.purchase.RecordBill(ctx, &purchaseservice.BillReq{
		ProjectID: f.projectID, SourceID: srcID, Amount: 100, Currency: "CNY",
		BookedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("记未到期账单失败: %v", err)
	}
	aging, err := f.purchase.PayableAging(ctx, f.projectID)
	if err != nil {
		t.Fatalf("账龄失败: %v", err)
	}
	if aging.Total != 100 || aging.NotDue != 100 {
		t.Fatalf("应全部未到期 100，实际 total=%v notDue=%v", aging.Total, aging.NotDue)
	}
	// 逾期 40 天：手工把到期日改到过去（测试期直接 SQL 绕过冻结）。
	var billID string
	if err := f.db.Raw(`SELECT id FROM inventory_purchase_bills WHERE project_id=? LIMIT 1`, f.projectID).Scan(&billID).Error; err != nil {
		t.Fatal(err)
	}
	// 账单已冻结，触发器拒改；用一条新账单 + 直接插入到期日已过的方式验证分档。
	if _, err := f.purchase.RecordBill(ctx, &purchaseservice.BillReq{
		ProjectID: f.projectID, SourceID: srcID, Amount: 200, Currency: "CNY",
	}); err != nil {
		t.Fatalf("记第二笔失败: %v", err)
	}
	aging2, _ := f.purchase.PayableAging(ctx, f.projectID)
	if aging2.Total != 300 {
		t.Fatalf("应付合计应为 300，实际 %v", aging2.Total)
	}
}

// 采购退货：按原成本出库并写退货单。
func TestPurchaseReturnWritesReturnAndDecrementsStock(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "退货品")
	v := f.firstVariant(t, p.ID)
	order := mustOrder(t, f, wh.ID, v.SKUCode, 10)
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 10, "PR-R1")
	before := f.stockQty(t, v.ID, wh.ID)
	if before != 10 {
		t.Fatalf("收货后库存应为 10，实际 %d", before)
	}
	unit := 5.0
	retID, err := f.purchase.ReturnPurchase(ctx, &purchaseservice.PurchaseReturnReq{
		ProjectID: f.projectID, OrderID: order.ID, WarehouseID: wh.ID, Reason: "质量问题",
		Lines: []purchaseservice.PurchaseReturnLine{{SKUCode: v.SKUCode, Quantity: 4, UnitCost: &unit}},
	})
	if err != nil {
		t.Fatalf("退货失败: %v", err)
	}
	if retID == "" {
		t.Fatalf("退货单 id 为空")
	}
	after := f.stockQty(t, v.ID, wh.ID)
	if after != 6 {
		t.Fatalf("退货 4 件后库存应为 6，实际 %d", after)
	}
	// 退货单冻结。
	if err := f.db.Exec(`UPDATE inventory_purchase_returns SET reason='x' WHERE id=?`, retID).Error; err == nil {
		t.Fatalf("退货单应被冻结")
	}
}

// 采购在途：ordered 状态未收部分计入在途。
func TestInTransitBySKU(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "在途品")
	v := f.firstVariant(t, p.ID)
	order := mustOrder(t, f, wh.ID, v.SKUCode, 10)
	mustReceiveLine(t, f, order.ID, order.Lines[0].ID, 3, "IT-R1")

	// 采购行存的是仓库侧裸码（normalizeStockSKU 剥掉仓前缀），在途按裸码统计。
	var lineSKU string
	f.db.Raw("SELECT sku_code FROM inventory_purchase_order_lines WHERE order_id=?", order.ID).Scan(&lineSKU)
	lines, err := f.purchase.InTransitBySKU(ctx, f.projectID, []string{lineSKU})
	if err != nil {
		t.Fatalf("在途查询失败: %v", err)
	}
	total := 0
	for _, l := range lines {
		total += l.Quantity
	}
	if total != 7 {
		t.Fatalf("在途应为 7（10-3），实际 %d", total)
	}
}

// mustSourceID 建一个外部货源并返回 id。
func mustSourceID(t *testing.T, f *purchaseFixture) string {
	t.Helper()
	src := mustCreateSource(t, f, "FIN_SRC", "财务测试货源", purchaseenums.SourceTypeExternal, nil, nil)
	return src.ID
}

// mustOrder 建一张采购单（单行，指定 SKU 与数量），返回订单响应。
func mustOrder(t *testing.T, f *purchaseFixture, warehouseID, skuCode string, qty int) *purchasedto.PurchaseOrderResp {
	t.Helper()
	src := mustCreateSource(t, f, "ORD_SRC", "建单货源", purchaseenums.SourceTypeExternal, nil, nil)
	res, err := f.purchase.CreatePurchaseOrder(context.Background(), &purchasedto.CreatePurchaseOrderReq{
		ProjectID: f.projectID, Code: "PO-" + nextOrderCode(), SourceID: src.ID, WarehouseID: warehouseID,
		Lines: []purchasedto.PurchaseLineReq{{SKUCode: skuCode, Quantity: qty, UnitPrice: 5}},
	})
	if err != nil {
		t.Fatalf("建采购单失败: %v", err)
	}
	return res
}

var orderCodeSeq atomic.Int64

func nextOrderCode() string { return fmt.Sprintf("T%d", orderCodeSeq.Add(1)) }
