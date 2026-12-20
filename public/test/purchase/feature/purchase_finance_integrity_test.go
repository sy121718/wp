package feature

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchasemodel "go_wp/internal/module/purchase/model"
)

// TestPurchaseFinanceExactJSONBAndOverCap 验证 Round 5 P0 采购财务查询数据完整性：
//   - 超过旧 500 条明细上限、超过旧 2000/5000 条账龄/三单匹配/汇兑差异上限后，目标单记录仍 100% 精确返回；
//   - 精确 JSONB 成员匹配：po-1 绝不误命中 po-10；
//   - 一张账单挂多单（["po-1","po-2"]）两单都能命中；
//   - 跨工程严格隔离；
//   - 冲销账单不计入应付/三单匹配/财务明细；
//   - 同时间戳稳定按 id DESC 排序；
//   - PurchaseDetailPage 首屏不再预取 Bills/Payments/Returns，但顶部 ThreeWayCompare 仍精确计算。
func TestPurchaseFinanceExactJSONBAndOverCap(t *testing.T) {
	f := newPurchaseFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	srcID := mustSourceID(t, f)

	wh := f.createWarehouse(t, "FIN", "财务测试仓", true)
	p := mustProduct(t, f, "财务完整性测试品")
	v := f.firstVariant(t, p.ID)

	// 创建两张真实采购单：目标单 targetID 与相邻单 otherID（单价由 mustOrder 决定）。
	targetOrder, err := f.purchase.CreatePurchaseOrder(ctx, &purchasedto.CreatePurchaseOrderReq{
		ProjectID: f.projectID, Code: "PO-FIN-1", SourceID: srcID, WarehouseID: wh.ID,
		Lines: []purchasedto.PurchaseLineReq{{SKUCode: v.SKUCode, Quantity: 10, UnitPrice: 100}},
	})
	if err != nil {
		t.Fatalf("创建目标采购单失败: %v", err)
	}
	otherOrder, err := f.purchase.CreatePurchaseOrder(ctx, &purchasedto.CreatePurchaseOrderReq{
		ProjectID: f.projectID, Code: "PO-FIN-2", SourceID: srcID, WarehouseID: wh.ID,
		Lines: []purchasedto.PurchaseLineReq{{SKUCode: v.SKUCode, Quantity: 5, UnitPrice: 20}},
	})
	if err != nil {
		t.Fatalf("创建第二张采购单失败: %v", err)
	}

	// 另建一个工程，插入相同 order_ids 的账单/付款，验证严格工程隔离。
	otherProj := uuid.NewString()
	if err := f.db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, 'other-fin-proj', '{}'::jsonb, now(), now())`,
		otherProj).Error; err != nil {
		t.Fatalf("创建第二工程失败: %v", err)
	}
	otherSrc := uuid.NewString()
	if err := f.db.Exec(`INSERT INTO inventory_sources (id, project_id, code, name, type, status, create_time, update_time) VALUES (?, ?, 'OSRC', 'Other Src', 'external', 'active', now(), now())`,
		otherSrc, otherProj).Error; err != nil {
		t.Fatalf("创建第二工程货源失败: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	oldTime := now.Add(-100 * 24 * time.Hour)

	// 目标单最老的 2 张同时间账单（一张多单共享，一张单单）+ 1 张冲销账单 + 1 张后缀碰撞账单（targetID + "0"）。
	b1 := &purchasemodel.BillEntity{
		ID: "00000000-0000-4000-8000-000000000001", ProjectID: f.projectID, BillNo: "B-OLD-A", SourceID: srcID,
		Currency: "CNY", Amount: 400, BaseAmount: 400, BookedAt: oldTime,
		OrderIDs:      fmt.Sprintf(`["%s","%s"]`, targetOrder.ID, otherOrder.ID),
		AttachmentIDs: "[]", CreateTime: oldTime,
	}
	b2 := &purchasemodel.BillEntity{
		ID: "00000000-0000-4000-8000-000000000002", ProjectID: f.projectID, BillNo: "B-OLD-Z", SourceID: srcID,
		Currency: "CNY", Amount: 200, BaseAmount: 200, BookedAt: oldTime,
		OrderIDs:      fmt.Sprintf(`["%s"]`, targetOrder.ID),
		AttachmentIDs: "[]", CreateTime: oldTime,
	}
	bRev := &purchasemodel.BillEntity{
		ID: "00000000-0000-4000-8000-000000000003", ProjectID: f.projectID, BillNo: "B-REV", SourceID: srcID,
		Currency: "CNY", Amount: 100, BaseAmount: 100, BookedAt: oldTime,
		OrderIDs: fmt.Sprintf(`["%s"]`, targetOrder.ID), IsReversal: true,
		AttachmentIDs: "[]", CreateTime: oldTime,
	}
	bCollide := &purchasemodel.BillEntity{
		ID: "00000000-0000-4000-8000-000000000004", ProjectID: f.projectID, BillNo: "B-COLLIDE", SourceID: srcID,
		Currency: "CNY", Amount: 9999, BaseAmount: 9999, BookedAt: now,
		OrderIDs:      fmt.Sprintf(`["%s0"]`, targetOrder.ID),
		AttachmentIDs: "[]", CreateTime: now,
	}
	bOtherProj := &purchasemodel.BillEntity{
		ID: "00000000-0000-4000-8000-000000000005", ProjectID: otherProj, BillNo: "B-OTHER-PROJ", SourceID: otherSrc,
		Currency: "CNY", Amount: 8888, BaseAmount: 8888, BookedAt: now,
		OrderIDs:      fmt.Sprintf(`["%s"]`, targetOrder.ID),
		AttachmentIDs: "[]", CreateTime: now,
	}
	if err := f.db.Create([]*purchasemodel.BillEntity{b1, b2, bRev, bCollide, bOtherProj}).Error; err != nil {
		t.Fatalf("插入关键账单失败: %v", err)
	}

	// 目标单最老的 1 笔付款 + 1 笔冲销付款 + 1 笔碰撞付款 + 1 笔跨工程付款。
	pTarget := &purchasemodel.PaymentEntity{
		ID: "00000000-0000-4000-8000-000000000101", ProjectID: f.projectID, PaymentNo: "P-OLD-TARGET", SourceID: srcID,
		BillID: &b1.ID, OrderIDs: fmt.Sprintf(`["%s"]`, targetOrder.ID),
		Currency: "CNY", Amount: 100, BaseAmount: 100, FXDiffBase: 5, Method: "bank",
		PaidAt: oldTime, AttachmentIDs: "[]", CreateTime: oldTime,
	}
	pRev := &purchasemodel.PaymentEntity{
		ID: "00000000-0000-4000-8000-000000000102", ProjectID: f.projectID, PaymentNo: "P-REV", SourceID: srcID,
		BillID: &b1.ID, OrderIDs: fmt.Sprintf(`["%s"]`, targetOrder.ID),
		Currency: "CNY", Amount: 20, BaseAmount: 20, FXDiffBase: -1, Method: "bank",
		PaidAt: oldTime, IsReversal: true, AttachmentIDs: "[]", CreateTime: oldTime,
	}
	pCollide := &purchasemodel.PaymentEntity{
		ID: "00000000-0000-4000-8000-000000000103", ProjectID: f.projectID, PaymentNo: "P-COLLIDE", SourceID: srcID,
		OrderIDs: fmt.Sprintf(`["%s0"]`, targetOrder.ID),
		Currency: "CNY", Amount: 777, BaseAmount: 777, FXDiffBase: 0, Method: "bank",
		PaidAt: now, AttachmentIDs: "[]", CreateTime: now,
	}
	pOtherProj := &purchasemodel.PaymentEntity{
		ID: "00000000-0000-4000-8000-000000000104", ProjectID: otherProj, PaymentNo: "P-OTHER-PROJ", SourceID: otherSrc,
		OrderIDs: fmt.Sprintf(`["%s"]`, targetOrder.ID),
		Currency: "CNY", Amount: 666, BaseAmount: 666, FXDiffBase: 99, Method: "bank",
		PaidAt: now, AttachmentIDs: "[]", CreateTime: now,
	}
	if err := f.db.Create([]*purchasemodel.PaymentEntity{pTarget, pRev, pCollide, pOtherProj}).Error; err != nil {
		t.Fatalf("插入关键付款失败: %v", err)
	}

	// 灌入 5050 条更新的噪音账单（每张 1 元）与 550 条更新的噪音付款（每笔 FXDiff=1），彻底淹没旧 500/2000/5000 上限！
	const noiseBills = 5050
	const noisePays = 550
	if err := f.db.Exec(`
		INSERT INTO inventory_purchase_bills
			(id, project_id, bill_no, source_id, currency, amount, base_amount, booked_at, order_ids, attachment_ids, is_reversal, remark, operator_id, operator_name, create_time)
		SELECT
			gen_random_uuid(), ?, 'NB-' || gs, ?, 'CNY', 1, 1, ?, '["noise-order"]'::jsonb, '[]'::jsonb, FALSE, '', '', '', ?
		FROM generate_series(1, ?) AS gs`,
		f.projectID, srcID, now, now, noiseBills).Error; err != nil {
		t.Fatalf("批量插入噪音账单失败: %v", err)
	}
	if err := f.db.Exec(`
		INSERT INTO inventory_purchase_payments
			(id, project_id, payment_no, source_id, order_ids, currency, amount, base_amount, fx_diff_base, method, paid_at, attachment_ids, is_reversal, remark, operator_id, operator_name, create_time)
		SELECT
			gen_random_uuid(), ?, 'NP-' || gs, ?, '["noise-order"]'::jsonb, 'CNY', 1, 1, 1, 'bank', ?, '[]'::jsonb, FALSE, '', '', '', ?
		FROM generate_series(1, ?) AS gs`,
		f.projectID, srcID, now, now, noisePays).Error; err != nil {
		t.Fatalf("批量插入噪音付款失败: %v", err)
	}

	// 1. 验证 OrderFinanceRecords（超过旧 500 上限 + 精确成员匹配 + 跨工程隔离 + 冲销排除 + 稳定排序）
	bills, pays, err := f.purchase.OrderFinanceRecords(ctx, f.projectID, targetOrder.ID)
	if err != nil {
		t.Fatalf("OrderFinanceRecords 失败: %v", err)
	}
	if len(bills) != 2 || bills[0].BillNo != "B-OLD-Z" || bills[1].BillNo != "B-OLD-A" {
		t.Fatalf("目标单账单结果/稳定排序不符（期望 [B-OLD-Z, B-OLD-A]）: %+v", bills)
	}
	if len(pays) != 1 || pays[0].PaymentNo != "P-OLD-TARGET" {
		t.Fatalf("目标单付款结果不符（期望 [P-OLD-TARGET]）: %+v", pays)
	}
	// 多单关联：第二张单也能查到 B-OLD-A。
	otherBills, otherPays, err := f.purchase.OrderFinanceRecords(ctx, f.projectID, otherOrder.ID)
	if err != nil || len(otherBills) != 1 || otherBills[0].BillNo != "B-OLD-A" || len(otherPays) != 0 {
		t.Fatalf("多单关联账单查询不符: bills=%+v pays=%+v err=%v", otherBills, otherPays, err)
	}

	// 2. 验证 ThreeWayCompare（超过旧 5000 上限，billedBase 必须正好 400+200=600，订单额 10*100=1000 → BilledQty=6）
	match, err := f.purchase.ThreeWayCompare(ctx, f.projectID, targetOrder.ID)
	if err != nil {
		t.Fatalf("ThreeWayCompare 失败: %v", err)
	}
	if match.OrderedQty != 10 || match.BilledQty != 6 || !match.OverTolerance {
		t.Fatalf("三单匹配超过 5000 行后计算不符（期望 ordered=10 billed=6 overTol=true）: %+v", match)
	}

	// 3. 验证 PayableAging（超过旧 5000 上限）：
	// 未结 = (400 - (100-20)) + 200 + 9999 + 5050*1 = 320 + 200 + 9999 + 5050 = 15569
	aging, err := f.purchase.PayableAging(ctx, f.projectID)
	if err != nil {
		t.Fatalf("PayableAging 失败: %v", err)
	}
	if aging.Total != 15569 {
		t.Fatalf("应付账龄合计不符（期望 15569，无 5000 行截断）: got=%v", aging.Total)
	}

	// 4. 验证 PurchaseOverview（共享 SQL 聚合 + FXDiffBase 无截断）：
	// FXDiff = 5 + (-1) + 0 + 550*1 = 554
	ov, err := f.purchase.PurchaseOverview(ctx, f.projectID, oldTime.Format("2006-01-02"), now.AddDate(0, 0, 1).Format("2006-01-02"))
	if err != nil {
		t.Fatalf("PurchaseOverview 失败: %v", err)
	}
	if ov.PayableTotal != 15569 || ov.FXDiffTotal != 554 || len(ov.UnpaidBills) != 3+noiseBills {
		t.Fatalf("采购概览聚合不符: payable=%v (want 15569) fx=%v (want 554) unpaidCount=%d (want %d)",
			ov.PayableTotal, ov.FXDiffTotal, len(ov.UnpaidBills), 3+noiseBills)
	}

	// 5. 验证 PurchaseDetailPage 首屏不再预取 Bills/Payments/Returns，且顶部三单匹配仍准确。
	detail, err := f.purchase.PurchaseDetailPage(ctx, &purchasedto.GetPurchaseOrderReq{ProjectID: f.projectID, ID: targetOrder.ID}, f.projectID, nil, "")
	if err != nil {
		t.Fatalf("PurchaseDetailPage 失败: %v", err)
	}
	if len(detail.Bills) != 0 || len(detail.Payments) != 0 || len(detail.Returns) != 0 {
		t.Fatalf("PurchaseDetailPage 不应再同步预取财务/退货明细: bills=%d pays=%d returns=%d",
			len(detail.Bills), len(detail.Payments), len(detail.Returns))
	}
	if detail.Match == nil || detail.Match.BilledQty != 6 {
		t.Fatalf("PurchaseDetailPage 顶部三单匹配不准确: %+v", detail.Match)
	}

	// 6. 验证跨工程访问目标单被明确拒绝（不能返回空结果冒充无记录）。
	if _, _, err := f.purchase.OrderFinanceRecords(ctx, otherProj, targetOrder.ID); err == nil {
		t.Fatal("跨工程查询 OrderFinanceRecords 应返回错误")
	}
	if _, err := f.purchase.OrderReturnViews(ctx, otherProj, targetOrder.ID); err == nil {
		t.Fatal("跨工程查询 OrderReturnViews 应返回错误")
	}
}
