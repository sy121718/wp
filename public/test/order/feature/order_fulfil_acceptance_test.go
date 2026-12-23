package feature

import (
	"context"
	"fmt"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
)

// 阶段 E：分包推单建出库单、不扣库存；订单转 ready_to_ship。
func TestDispatchPackagesCreatesOutboundWithoutDeducting(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "分包商品", 30, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	res, derr := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: f.projectID, OrderID: created.ID,
		Packages: []orderdto.PackagePlanReq{
			{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: itemIDs[0], Quantity: 1}}},
			{PackageNo: 2, Lines: []orderdto.PackagePlanLine{{OrderItemID: itemIDs[0], Quantity: 1}}},
		},
	})
	if derr != nil {
		t.Fatalf("分包推单失败: %v", derr)
	}
	if res.Status != "ready_to_ship" || res.PackageCount != 2 {
		t.Fatalf("分包回执不对: %+v", res)
	}
	if got := f.orderStatusOf(t, created.ID); got != "ready_to_ship" {
		t.Fatalf("推单后订单应为 ready_to_ship，实际 %q", got)
	}
	// 不扣库存（发包时仓库才扣）。
	if got := f.stockOf(t, vid); got != 10 {
		t.Fatalf("分包推单不扣库存，期望 10，实际 %d", got)
	}
	// 建了两张出库单（待发包）。
	var outbound int64
	if qerr := f.db.Raw("SELECT COUNT(*) FROM inventory_outbound_orders WHERE source_ref LIKE ?", created.OrderNo+"%").Scan(&outbound).Error; qerr != nil {
		t.Fatalf("查出库单失败: %v", qerr)
	}
	if outbound != 2 {
		t.Fatalf("应建 2 张出库单，实际 %d", outbound)
	}
}

// 阶段 E：退款不退货必须填原因，记费用且不动库存、不改变订单状态。
func TestRefundNoReturnRequiresReasonAndKeepsStock(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "退款商品", 40, 5)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	before := f.stockOf(t, vid)

	if err := f.orders.RefundNoReturn(ctx, &orderdto.RefundNoReturnReq{
		ProjectID: f.projectID, OrderID: created.ID, Amount: 12, Reason: "",
	}); err == nil || err.Error() != orderenums.ErrCancelReasonRequired && err.Error() != orderenums.ErrInvalidParam {
		t.Fatalf("退款不退货缺原因应被拒，实际 %v", err)
	}
	if err := f.orders.RefundNoReturn(ctx, &orderdto.RefundNoReturnReq{
		ProjectID: f.projectID, OrderID: created.ID, Amount: 12, Reason: "少发一件补偿",
	}); err != nil {
		t.Fatalf("退款不退货失败: %v", err)
	}
	if got := f.stockOf(t, vid); got != before {
		t.Fatalf("退款不退货不动库存，期望 %d，实际 %d", before, got)
	}
	var fees int64
	if qerr := f.db.Raw("SELECT COUNT(*) FROM order_fees WHERE order_id = ? AND kind = 'refund'", created.ID).Scan(&fees).Error; qerr != nil {
		t.Fatalf("查费用失败: %v", qerr)
	}
	if fees != 1 {
		t.Fatalf("应记 1 笔退款费用，实际 %d", fees)
	}
}

// 阶段 E：人工完结前置（未全发拒绝）、完结后冻结（再完结/取消/改设置拒绝）。
func TestFinishOrderFreezesAndRejectsFurtherWrites(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "完结商品", 50, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)

	// 未发货直接完结 → 拒。
	if err := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: created.ID}); err == nil {
		t.Fatalf("未发货订单不得完结")
	}

	// 走正常发货（含分包 + 仓库发包）。
	if _, derr := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: f.projectID, OrderID: created.ID,
		Packages: []orderdto.PackagePlanReq{{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: f.orderItemIDs(t, created.ID)[0], Quantity: 1}}}},
	}); derr != nil {
		t.Fatalf("分包失败: %v", derr)
	}
	shipPackage(t, f, created)
	_ = f.orders.SyncFulfillment(ctx, f.projectID, created.ID)

	if err := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: created.ID}); err != nil {
		t.Fatalf("发货后完结失败: %v", err)
	}
	// 冻结后拒绝：再完结 / 再取消 / 退款不退货。
	if err := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: created.ID}); err == nil {
		t.Fatalf("已完结订单不应允许再次完结")
	}
	if _, cerr := f.orders.CancelOrder(ctx, &orderdto.CancelOrderReq{OrderID: created.ID, Reason: "x"}); cerr == nil {
		t.Fatalf("已完结订单不应允许取消")
	}
	// 冻结行被触发器保护（直接 SQL 改被拒）。
	if derr := f.db.Exec("UPDATE orders SET remark = 'x' WHERE id = ?", created.ID).Error; derr == nil {
		t.Fatalf("已完结订单应被冻结触发器拒绝 UPDATE")
	}
}

// 阶段 E：完结后晚到退款走调整单，不改原订单利润字段。
func TestPostAdjustmentKeepsOriginalProfit(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "调整商品", 60, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	if _, derr := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: f.projectID, OrderID: created.ID,
		Packages: []orderdto.PackagePlanReq{{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: f.orderItemIDs(t, created.ID)[0], Quantity: 1}}}},
	}); derr != nil {
		t.Fatalf("分包失败: %v", derr)
	}
	shipPackage(t, f, created)
	_ = f.orders.SyncFulfillment(ctx, f.projectID, created.ID)
	if err := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: created.ID}); err != nil {
		t.Fatalf("完结失败: %v", err)
	}
	var profitBefore int64
	if qerr := f.db.Raw("SELECT profit_amount FROM orders WHERE id = ?", created.ID).Scan(&profitBefore).Error; qerr != nil {
		t.Fatalf("读利润失败: %v", qerr)
	}
	if err := f.orders.CreatePostAdjustment(ctx, &orderdto.PostAdjustmentReq{
		ProjectID: f.projectID, OrderID: created.ID, Kind: "refund", Amount: 5, Reason: "晚到补偿",
	}); err != nil {
		t.Fatalf("完结后调整单失败: %v", err)
	}
	for _, amount := range []float64{-1, float64(created.Total) / 100} {
		if err := f.orders.CreatePostAdjustment(ctx, &orderdto.PostAdjustmentReq{
			ProjectID: f.projectID, OrderID: created.ID, Kind: "refund", Amount: amount, Reason: "无效调整",
		}); err == nil {
			t.Fatalf("无效退款额 %v 不应写入", amount)
		}
	}
	var profitAfter int64
	if qerr := f.db.Raw("SELECT profit_amount FROM orders WHERE id = ?", created.ID).Scan(&profitAfter).Error; qerr != nil {
		t.Fatalf("读利润失败: %v", qerr)
	}
	if profitAfter != profitBefore {
		t.Fatalf("调整单不改原订单利润字段，期望 %d，实际 %d", profitBefore, profitAfter)
	}
	var adj int64
	if qerr := f.db.Raw("SELECT COUNT(*) FROM order_post_adjustments WHERE order_id = ?", created.ID).Scan(&adj).Error; qerr != nil {
		t.Fatalf("查调整单失败: %v", qerr)
	}
	if adj != 1 {
		t.Fatalf("应落 1 条调整单，实际 %d", adj)
	}
}

// 阶段 E：订单设置落库并写审计。
func TestOrderSettingsRoundTripAndAudit(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	if err := f.orders.SaveOrderSettings(ctx, f.projectID, &orderdto.OrderSettingsReq{AutoFinishDays: 14,
		UnpaidCancelMinutes: 45, PendingRemindDays: 5, ReturnWindowDays: 14, OrderNoPrefix: "SO",
	}, "1", "tester"); err != nil {
		t.Fatalf("保存订单设置失败: %v", err)
	}
	got, err := f.orders.GetOrderSettings(ctx, f.projectID)
	if err != nil {
		t.Fatalf("读订单设置失败: %v", err)
	}
	if got.UnpaidCancelMinutes != 45 || got.ReturnWindowDays != 14 || got.OrderNoPrefix != "SO" {
		t.Fatalf("订单设置读回不对: %+v", got)
	}
	var n int64
	if qerr := f.db.Raw("SELECT COUNT(*) FROM setting_audit_logs WHERE project_id = ? AND module = 'order'", f.projectID).Scan(&n).Error; qerr != nil {
		t.Fatalf("查审计失败: %v", qerr)
	}
	if n != 1 {
		t.Fatalf("保存订单设置应写 1 条审计，实际 %d", n)
	}
}

// 阶段 E：订单与订单行零仓库 ID 字段。
func TestOrderTablesHaveNoWarehouseID(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	var columns int
	if err := f.db.Raw("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() " +
		"AND table_name IN ('orders','order_items') AND column_name IN ('warehouse_id','cost_price')").
		Scan(&columns).Error; err != nil {
		t.Fatalf("读表结构失败: %v", err)
	}
	if columns != 0 {
		t.Fatalf("订单与订单行不得含 warehouse_id / cost_price 列，实际 %d 列", columns)
	}
	var snap int
	if err := f.db.Raw("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() " +
		"AND table_name = 'order_items' AND column_name = 'sku_lines'").Scan(&snap).Error; err != nil {
		t.Fatalf("读表结构失败: %v", err)
	}
	if snap != 1 {
		t.Fatalf("order_items.sku_lines 应存在（冻结 SKU 构成）")
	}
}

// shipPackage 让仓库把该订单的待出库单全部发包（必带凭证），供订单履约推进。
func shipPackage(t *testing.T, f *orderFixture, created *orderdto.CreateOrderResp) {
	t.Helper()
	ctx := context.Background()
	var ids []string
	if err := f.db.Raw("SELECT id FROM inventory_outbound_orders WHERE source_ref LIKE ? AND status = 'pending'",
		created.OrderNo+"%").Scan(&ids).Error; err != nil {
		t.Fatalf("查待发包失败: %v", err)
	}
	if len(ids) == 0 {
		t.Fatalf("没有待发包的出库单")
	}
	for _, id := range ids {
		detail, derr := f.inventory.GetOutboundOrder(ctx, &inventorydto.OutboundOrderIDReq{ProjectID: f.projectID, ID: id})
		if derr != nil {
			t.Fatalf("读出库单失败: %v", derr)
		}
		form := &inventorydto.ShipOutboundReq{
			ProjectID: f.projectID, ID: id, CarrierName: "顺丰", TrackingNo: "SF" + id[:6],
			ShippingCost: "12.00", AttachmentIDs: []int64{stableAttachmentID(t, f)},
		}
		for _, it := range detail.Items {
			form.ItemID = append(form.ItemID, it.ID)
			form.ItemWarehouse = append(form.ItemWarehouse, f.warehouse)
			form.ItemShipQty = append(form.ItemShipQty, fmt.Sprintf("%d", it.Quantity))
		}
		if _, serr := f.inventory.ShipOutbound(ctx, form); serr != nil {
			t.Fatalf("发包失败: %v", serr)
		}
	}
}

// stableAttachmentID 建一个媒体附件占位（凭证存在性校验在 service 侧按 resolver 处理；测试注真实 id）。
func stableAttachmentID(t *testing.T, f *orderFixture) int64 {
	t.Helper()
	var id int64
	if err := f.db.Raw("INSERT INTO sys_attachment (file_name, file_path, file_size, file_type, mime_type) " +
		"VALUES ('v.jpg', '/storage/v.jpg', 1, 'image', 'image/jpeg') RETURNING id").Scan(&id).Error; err != nil {
		t.Fatalf("建凭证失败: %v", err)
	}
	return id
}
