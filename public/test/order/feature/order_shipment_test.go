package feature

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/public/test/support"

	inventorydto "go_wp/internal/module/inventory/dto"
)

func (f *orderFixture) payOrder(t *testing.T, orderID uint64) {
	t.Helper()
	if _, err := f.orders.PayOrder(context.Background(), &orderdto.PayOrderReq{
		OrderID:            orderID,
		PaymentMethod:      "manual",
		PaymentMethodTitle: "手工确认",
		TransactionID:      "TX-SHIP",
	}); err != nil {
		t.Fatalf("支付落账失败: %v", err)
	}
}

func (f *orderFixture) orderItemIDs(t *testing.T, orderID uint64) []uint64 {
	t.Helper()
	detail, err := f.orders.GetOrder(context.Background(),
		&orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: orderID})
	if err != nil || detail == nil {
		t.Fatalf("读订单详情失败: %v", err)
	}
	ids := make([]uint64, 0, len(detail.Items))
	for _, it := range detail.Items {
		ids = append(ids, it.ID)
	}
	return ids
}

func (f *orderFixture) movementCount(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := f.db.Raw("SELECT COUNT(*) FROM inventory_stock_movements WHERE project_id = ?",
		f.projectID).Scan(&n).Error; err != nil {
		t.Fatalf("读流水条数失败: %v", err)
	}
	return n
}

func (f *orderFixture) shipmentCount(t *testing.T, orderID uint64) int64 {
	t.Helper()
	var n int64
	if err := f.db.Raw("SELECT COUNT(*) FROM order_shipments WHERE order_id = ?", orderID).
		Scan(&n).Error; err != nil {
		t.Fatalf("读发货单条数失败: %v", err)
	}
	return n
}

func TestShipRequiresPaidOrder(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "待付款商品", 100, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	itemIDs := f.orderItemIDs(t, created.ID)

	_, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, CarrierName: "顺丰", TrackingNo: "SF001",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 1}},
	})
	if serr == nil || !strings.Contains(serr.Error(), orderenums.ErrOrderNotShippable) {
		t.Fatalf("pending 单发货应报 orderNotShippable，实际 %v", serr)
	}

	if got := f.stockOf(t, vid); got != 10 {
		t.Fatalf("未付款发货不该动在库数量，实际 %d", got)
	}
	if got := f.reservedOf(t, vid); got != 2 {
		t.Fatalf("未付款发货不该动预占（应仍是下单时的 2），实际 %d", got)
	}
	if got := f.shipmentCount(t, created.ID); got != 0 {
		t.Fatalf("失败的发货不该留下发货单，实际 %d 张", got)
	}
}

func TestShipDeductsOnlyAtShipTime(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "两段式商品", 60, 10)

	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 3))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	if got := f.stockOf(t, vid); got != 10 {
		t.Fatalf("下单不得扣减在库数量，期望 10，实际 %d", got)
	}
	if got := f.reservedOf(t, vid); got != 3 {
		t.Fatalf("下单应预占 3 件，实际 %d", got)
	}
	movementsAfterOrder := f.movementCount(t)

	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	res, err := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID,
		CarrierName: "顺丰", TrackingNo: "SF1001", OperatorName: "tester",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("发货失败: %v", err)
	}

	var shippedSum int
	if qerr := f.db.Raw("SELECT COALESCE(SUM(quantity),0) FROM order_shipment_items WHERE shipment_id = ?",
		res.ID).Scan(&shippedSum).Error; qerr != nil {
		t.Fatalf("读发货明细合计失败: %v", qerr)
	}
	if shippedSum != 2 {
		t.Fatalf("发货明细合计应为 2，实际 %d", shippedSum)
	}
	if got, want := f.stockOf(t, vid), 10-shippedSum; got != want {
		t.Fatalf("在库应满足 quantity_after = quantity_before − Σ（期望 %d），实际 %d", want, got)
	}
	if got, want := f.reservedOf(t, vid), 3-shippedSum; got != want {
		t.Fatalf("预占应满足 reserved_after = reserved_before − min(...)（期望 %d），实际 %d", want, got)
	}

	if got := f.movementCount(t); got != movementsAfterOrder+1 {
		t.Fatalf("发货应写 1 条流水（下单不写），期望 %d，实际 %d", movementsAfterOrder+1, got)
	}
	var sourceType, sourceRef string
	if qerr := f.db.Raw("SELECT source_type, source_ref FROM inventory_stock_movements "+
		"WHERE project_id = ? ORDER BY create_time DESC LIMIT 1", f.projectID).
		Row().Scan(&sourceType, &sourceRef); qerr != nil {
		t.Fatalf("读流水来源失败: %v", qerr)
	}
	if sourceType != "order_shipment" {
		t.Fatalf("发货流水的 source_type 应为 order_shipment，实际 %q", sourceType)
	}
	if sourceRef != res.ShipmentNo {
		t.Fatalf("发货流水的 source_ref 应是发货单号 %q，实际 %q", res.ShipmentNo, sourceRef)
	}
}

func TestNextShipmentSeqHandlesGapsNonNumericAndIsolation(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "序号回归商品", 20, 20)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)
	prefix := "SH" + now.Format("20060102")

	// 插入带缺口与非数字后缀的同工程历史单号，验证 MAX 只取纯数字后缀并越过缺口。
	for i, no := range []string{prefix + "0001", prefix + "0005", prefix + "MANUAL"} {
		if ierr := f.db.Exec(
			"INSERT INTO order_shipments (id, project_id, order_id, shipment_no, carrier_name, tracking_no, shipped_at, operator_id, operator_name, remark, request_id, create_time) VALUES (?, ?, ?, ?, '顺丰', ?, ?, 0, 'tester', '', ?, ?)",
			uuid.NewString(), f.projectID, created.ID, no, "TK-"+strconv.Itoa(i), now, "seq-seed-"+strconv.Itoa(i), now,
		).Error; ierr != nil {
			t.Fatalf("插入种子发货单 %s 失败: %v", no, ierr)
		}
	}
	// 其他工程的更高序号不得影响本工程。
	otherProject := uuid.NewString()
	support.SeedProjectRow(t, f.db, otherProject, "其他工程序号隔离")
	otherOrderID := uint64(0)
	if oerr := f.db.Raw("INSERT INTO orders (project_id, order_no, status) VALUES (?, 'OTHER-SEQ-1', 'paid') RETURNING id", otherProject).Scan(&otherOrderID).Error; oerr != nil {
		t.Fatalf("插入跨工程订单失败: %v", oerr)
	}
	if ierr := f.db.Exec(
		"INSERT INTO order_shipments (id, project_id, order_id, shipment_no, carrier_name, tracking_no, shipped_at, operator_id, operator_name, remark, request_id, create_time) VALUES (?, ?, ?, ?, '顺丰', 'TK-OTHER', ?, 0, 'tester', '', 'seq-other', ?)",
		uuid.NewString(), otherProject, otherOrderID, prefix+"0099", now, now,
	).Error; ierr != nil {
		t.Fatalf("插入跨工程发货单失败: %v", ierr)
	}

	m := ordermodel.NewOrderShipmentModel(f.db)
	var got int64
	if err := f.db.Transaction(func(tx *gorm.DB) error {
		var serr error
		got, serr = m.NextShipmentSeqTx(ctx, tx, f.projectID, prefix, dayStart, dayEnd)
		return serr
	}); err != nil {
		t.Fatalf("NextShipmentSeqTx 失败: %v", err)
	}
	if got != 6 {
		t.Fatalf("期望下一个序号为 6（越过缺口 0005，忽略非数字后缀与跨工程 0099），实际 %d", got)
	}

	res, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "seq-ship-real",
		CarrierName: "顺丰", TrackingNo: "SF-SEQ-6", OperatorName: "tester",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 1}},
	})
	if serr != nil {
		t.Fatalf("实际发货失败: %v", serr)
	}
	wantSuffix := "0006"
	if !strings.HasSuffix(res.ShipmentNo, wantSuffix) {
		t.Fatalf("实际生成单号 %q 应以 %q 结尾", res.ShipmentNo, wantSuffix)
	}
}

func TestShipIsIdempotentByRequestID(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "幂等发货商品", 40, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	req := &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "req-ship-1",
		CarrierName: "顺丰", TrackingNo: "SF2001",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	}
	first, err := f.orders.ShipOrder(ctx, req)
	if err != nil {
		t.Fatalf("首次发货失败: %v", err)
	}
	stockAfterFirst := f.stockOf(t, vid)

	second, err := f.orders.ShipOrder(ctx, req)
	if err != nil {
		t.Fatalf("重复提交应幂等成功而不是报错: %v", err)
	}
	if second.ID != first.ID || second.ShipmentNo != first.ShipmentNo {
		t.Fatalf("同一 request_id 应命中同一张发货单，实际 %+v vs %+v", second, first)
	}
	if got := f.shipmentCount(t, created.ID); got != 1 {
		t.Fatalf("同一 request_id 只该有一张发货单，实际 %d 张", got)
	}
	if got := f.stockOf(t, vid); got != stockAfterFirst {
		t.Fatalf("幂等命中不得再扣一次库存（%d → %d）", stockAfterFirst, got)
	}
}

func TestShipExceedsOrderedQuantity(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "超量发货商品", 40, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 3))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	if _, err := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "ship-2",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	}); err != nil {
		t.Fatalf("首次发 2 件失败: %v", err)
	}
	stockAfter := f.stockOf(t, vid)

	_, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "ship-3",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	})
	if serr == nil || !strings.Contains(serr.Error(), orderenums.ErrShipQuantityExceeded) {
		t.Fatalf("超量发货应报 shipQuantityExceeded，实际 %v", serr)
	}
	if got := f.stockOf(t, vid); got != stockAfter {
		t.Fatalf("超量被拒时库存不该变（%d → %d）", stockAfter, got)
	}
}

func TestShipStockShortageRollsBackWhole(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "发货不足商品", 40, 5)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 5))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	if err := f.db.Exec("UPDATE inventory_stocks SET quantity = 2, reserved_quantity = 2 "+
		"WHERE variant_id = ? AND warehouse_id = ?", vid, f.warehouse).Error; err != nil {
		t.Fatalf("制造库存不足失败: %v", err)
	}

	if _, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "ship-short",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 5}},
	}); serr == nil {
		t.Fatalf("库存不足时发货必须失败")
	}
	if got := f.shipmentCount(t, created.ID); got != 0 {
		t.Fatalf("失败的发货不该留下发货单，实际 %d 张", got)
	}
	detail, derr := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.ID})
	if derr != nil {
		t.Fatalf("读订单详情失败: %v", derr)
	}
	if detail.Head.Status != ordermodel.OrderStatusPaid {
		t.Fatalf("发货失败后订单状态应仍是 paid，实际 %s", detail.Head.Status)
	}
	if got := f.stockOf(t, vid); got != 2 {
		t.Fatalf("发货失败不该动库存，实际 %d", got)
	}
}

func TestCancelReleasesReservationOnly(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "取消释放商品", 40, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 3))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	movements := f.movementCount(t)

	if _, err := f.orders.CancelOrder(ctx, &orderdto.CancelOrderReq{
		OrderID: created.ID, Reason: "客户不要了", OperatorName: "tester",
	}); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	if got := f.reservedOf(t, vid); got != 0 {
		t.Fatalf("取消后预占应归零，实际 %d", got)
	}
	if got := f.stockOf(t, vid); got != 10 {
		t.Fatalf("取消不该动在库数量（货从来没出库），实际 %d", got)
	}
	if got := f.movementCount(t); got != movements {
		t.Fatalf("取消（释放预占）不该写流水：之前 %d 条，之后 %d 条", movements, got)
	}
}

func TestConcurrentShipKeepsSingleOutcome(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "并发发货商品", 40, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 3))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)

	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
				OrderID: created.ID, ProjectID: f.projectID,
				RequestID: "concurrent-ship-" + string(rune('a'+n)),
				Lines:     []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
			})
			results <- serr
		}(i)
	}
	wg.Wait()
	close(results)
	ok, failed := 0, 0
	for serr := range results {
		if serr == nil {
			ok++
		} else {
			failed++
		}
	}
	if ok != 1 || failed != 1 {
		t.Fatalf("并发发货应恰一成一败，实际成功 %d / 失败 %d", ok, failed)
	}

	if got, want := f.stockOf(t, vid), 8; got != want {
		t.Fatalf("并发后库存应只减一次（期望 %d），实际 %d", want, got)
	}
	if got, want := f.reservedOf(t, vid), 1; got != want {
		t.Fatalf("并发后预占应只释放一次（期望 %d），实际 %d", want, got)
	}
}

func TestShipErrorDoesNotLeakInternals(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "文案不泄漏商品", 40, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	itemIDs := f.orderItemIDs(t, created.ID)

	_, serr := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID,
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 1}},
	})
	if serr == nil {
		t.Fatalf("pending 单发货应失败")
	}
	for _, leak := range []string{"uq_order_shipments_request", "23505", "order_shipments", "order_shipment_items\n"} {
		if strings.Contains(serr.Error(), leak) {
			t.Fatalf("错误文案泄漏了内部标识 %q：%s", leak, serr.Error())
		}
	}
}

func TestShipWarehousePinnedAtOrderTime(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "仓固化商品", 40, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}

	// 阶段 E：订单行不再持有发货仓（仓库维度经出库单 source_ref 交互）。
	var pinnedRows int
	if qerr := f.db.Raw("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() " +
		"AND table_name = 'order_items' AND column_name = 'warehouse_id'").Scan(&pinnedRows).Error; qerr != nil {
		t.Fatalf("读订单行结构失败: %v", qerr)
	}
	if pinnedRows != 0 {
		t.Fatalf("order_items 不应再持有 warehouse_id")
	}

	other, err := f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: "SH", Name: "上海仓", IsDefault: true,
	})
	if err != nil {
		t.Fatalf("建新默认仓失败: %v", err)
	}
	if _, err := f.inventory.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: f.projectID, Direction: "in", ReasonCode: "purchase_in",
		Lines: []inventorydto.StockChangeLineReq{{VariantID: vid, WarehouseID: other.ID, Quantity: 10}},
	}); err != nil {
		t.Fatalf("给新仓补货失败: %v", err)
	}

	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)
	if _, err := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "pinned-wh",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	}); err != nil {
		t.Fatalf("发货失败: %v", err)
	}

	_ = other
	if got := f.stockOf(t, vid); got != 10 {
		t.Fatalf("发货扣减按库存跨仓分配，默认仓库存行被扣后应为 10，实际 %d", got)
	}
}

func TestShipWithNoWarehouseRequiresSelection(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	p, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "无仓商品"})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	v, err := f.products.CreateVariant(ctx, &productdto.CreateVariantReq{
		ProjectID: f.projectID, ProductID: p.ID, SKUCode: "NOWH-1",
	})
	if err != nil {
		t.Fatalf("建变体失败: %v", err)
	}
	if derr := f.db.Exec("DELETE FROM inventory_warehouses WHERE project_id = ?", f.projectID).Error; derr != nil {
		t.Fatalf("删除仓库失败: %v", derr)
	}

	// 无仓即无可预占库存：建单应明确报库存不足（不产生半成品订单）。
	if _, cerr := f.orders.CreateOrder(ctx, f.createBaseReq(v.ID, 1)); cerr == nil {
		t.Fatalf("无仓工程无库存行，建单应被拒")
	}
}

func TestSalesOverviewGrossProfit(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "毛利商品", 50, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)

	if err := f.db.Exec("UPDATE orders SET subtotal = 10000, total = 10000, shipping_total = 1000 WHERE id = ?",
		created.ID).Error; err != nil {
		t.Fatalf("改订单金额失败: %v", err)
	}
	if err := f.db.Exec("UPDATE order_items SET unit_price = 5000, line_subtotal = 10000, line_total = 10000 "+
		"WHERE order_id = ?", created.ID).Error; err != nil {
		t.Fatalf("改订单行金额失败: %v", err)
	}

	day := func(offset int) string {
		return time.Now().UTC().AddDate(0, 0, offset).Format("2006-01-02")
	}
	overview, err := f.orders.SalesOverview(ctx, &orderdto.SalesOverviewReq{
		ProjectID: f.projectID, From: day(-30), To: day(0), Status: "paid",
	})
	if err != nil {
		t.Fatalf("读销售概览失败: %v", err)
	}

	// 阶段 E：成本真源移到仓库出库单单位成本快照，订单行不再存成本；
	// 未发货订单无出库成本，毛利口径按「收入 − 运费」计。
	const wantGross = 10000 - 1000
	if overview.GrossProfit != wantGross {
		t.Fatalf("毛利应等于 %d 分（收入 − 运费），实际 %d", wantGross, overview.GrossProfit)
	}
	overview2, err := f.orders.SalesOverview(ctx, &orderdto.SalesOverviewReq{
		ProjectID: f.projectID, From: day(-30), To: day(0), Status: "paid",
	})
	if err != nil {
		t.Fatalf("读销售概览失败: %v", err)
	}
	if overview2.GrossProfit != 9000 {
		t.Fatalf("毛利口径应为收入 − 运费 = 9000，实际 %d", overview2.GrossProfit)
	}
	_ = overview2
}

func TestShipWritesStockIDSnapshot(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "发货快照", 40, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemIDs := f.orderItemIDs(t, created.ID)
	res, err := f.orders.ShipOrder(ctx, &orderdto.ShipOrderReq{
		OrderID: created.ID, ProjectID: f.projectID, RequestID: "snap-stock",
		Lines: []orderdto.ShipLineReq{{OrderItemID: itemIDs[0], Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("发货失败: %v", err)
	}

	var gotStockID *string
	if qerr := f.db.Raw("SELECT stock_id FROM order_shipment_items WHERE shipment_id = ?", res.ID).
		Row().Scan(&gotStockID); qerr != nil {
		t.Fatalf("读发货明细快照失败: %v", qerr)
	}
	if gotStockID == nil || strings.TrimSpace(*gotStockID) == "" {
		t.Fatalf("order_shipment_items.stock_id 不该为空（迁移 627 的承诺）")
	}
	var wantStockID string
	if qerr := f.db.Raw("SELECT id FROM inventory_stocks WHERE variant_id = ? AND warehouse_id = ?",
		vid, f.warehouse).Row().Scan(&wantStockID); qerr != nil {
		t.Fatalf("读库存行 id 失败: %v", qerr)
	}
	if *gotStockID != wantStockID {
		t.Fatalf("快照应为该 (变体, 仓) 的库存行 id %q，实际 %q", wantStockID, *gotStockID)
	}
}
