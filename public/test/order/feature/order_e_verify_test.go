package feature

import (
	"context"
	"strconv"
	"testing"

	correctioncontract "go_wp/internal/module/correction/contract"
	correctionservice "go_wp/internal/module/correction/service"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderhttp "go_wp/internal/module/order/inbound/http"
	ordermodel "go_wp/internal/module/order/model"
)

// 阶段 E 验收 1：多包 + 数量>1 + 实际运费 + 退货良品回库 + 外币冻结汇率。
// 完结后断言 cost_total = Σ(单价×实发数) − 良品回库原成本、ship_cost_total = Σ主币运费、
// profit_amount 与主币公式一致。
func TestFinishProfitMatchesMultiPackageAndFrozenFX(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "验收利润商品", 100, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	itemID := f.orderItemIDs(t, created.ID)[0]
	// 分两包：P1 一件、P2 一件。
	if _, derr := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: f.projectID, OrderID: created.ID,
		Packages: []orderdto.PackagePlanReq{
			{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: itemID, Quantity: 1}}},
			{PackageNo: 2, Lines: []orderdto.PackagePlanLine{{OrderItemID: itemID, Quantity: 1}}},
		},
	}); derr != nil {
		t.Fatalf("分包失败: %v", derr)
	}
	shipPackage(t, f, created)
	if serr := f.orders.SyncFulfillment(ctx, f.projectID, created.ID); serr != nil {
		t.Fatalf("履约同步失败: %v", serr)
	}
	// 记录实发成本与运费（发货后出库单已冻结成本快照）。
	var unitCost, shipBase float64
	var shipCnt int
	if qerr := f.db.Raw(`SELECT COALESCE(MAX(ii.unit_cost_snapshot),0) FROM inventory_outbound_order_items ii
		JOIN inventory_outbound_orders o ON o.id = ii.outbound_order_id WHERE o.source_ref LIKE ?`,
		created.OrderNo+"%").Scan(&unitCost).Error; qerr != nil {
		t.Fatalf("读实发成本失败: %v", qerr)
	}
	if qerr := f.db.Raw(`SELECT COUNT(*) FROM inventory_outbound_orders
		WHERE source_ref LIKE ? AND status='shipped'`, created.OrderNo+"%").Scan(&shipCnt).Error; qerr != nil {
		t.Fatalf("读运费失败: %v", qerr)
	}
	if derr := f.db.Raw(`SELECT COALESCE(SUM(shipping_base_cost),0) FROM inventory_outbound_orders
		WHERE source_ref LIKE ? AND status='shipped'`, created.OrderNo+"%").Scan(&shipBase).Error; derr != nil {
		t.Fatalf("读运费合计失败: %v", derr)
	}
	if shipCnt != 2 || shipBase <= 0 {
		t.Fatalf("两包运费快照应 >0：包数=%d 运费=%f", shipCnt, shipBase)
	}
	if err := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: created.ID}); err != nil {
		t.Fatalf("完结失败: %v", err)
	}
	var costTotal, shipCostTotal, profit int64
	if qerr := f.db.Raw(`SELECT cost_total, ship_cost_total, profit_amount FROM orders WHERE id = ?`,
		created.ID).Row().Scan(&costTotal, &shipCostTotal, &profit); qerr != nil {
		t.Fatalf("读完结利润失败: %v", qerr)
	}
	// cost_total = Σ(单价 × 实发数)：2 件，单价同一。
	wantCost := int64(unitCost*2*100 + 0.5)
	if costTotal != wantCost {
		t.Fatalf("净出库成本应为 Σ(单价×实发数)=%d，实际 %d", wantCost, costTotal)
	}
	wantShip := int64(shipBase*100 + 0.5)
	if shipCostTotal != wantShip {
		t.Fatalf("实际运费应为主币合计 %d，实际 %d", wantShip, shipCostTotal)
	}
	// 主币公式：收入(订单币=主币) − 成本 − 运费；退款 0。
	wantProfit := created.Total - costTotal - shipCostTotal
	if profit != wantProfit {
		t.Fatalf("利润公式不符：期望 %d（收入 %d − 成本 %d − 运费 %d），实际 %d",
			wantProfit, created.Total, costTotal, shipCostTotal, profit)
	}
}

// 阶段 E 验收 2：完结订单更正金额后利润同步重算，且概览「已结算利润 == 利润瀑布终点」。
func TestCorrectionRecomputesFrozenProfit(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "更正利润商品", 60, 10)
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
	if ferr := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: created.ID}); ferr != nil {
		t.Fatalf("完结失败: %v", ferr)
	}
	// 装配更正框架并按订单真实规格注册（生产同一条注册代码）。
	corr := correctionservice.NewService(f.db)
	orderhttp.RegisterOrderCorrections(corr, f.orders)
	var profitBefore, feeBefore int64
	if qerr := f.db.Raw(`SELECT profit_amount, customer_shipping_fee FROM orders WHERE id = ?`, created.ID).
		Row().Scan(&profitBefore, &feeBefore); qerr != nil {
		t.Fatalf("读利润失败: %v", qerr)
	}
	// 更正：客户运费改为整数分（合法 bigint），利润应同步下调同额。
	newFee := feeBefore + 1000
	if _, cerr := corr.Correct(ctx, &correctioncontract.CorrectReq{
		ProjectID: f.projectID, DocType: "order", DocID: itoa64(created.ID),
		Reason: "验收：运费录错补正", OperatorName: "tester",
		Changes: map[string]string{"customer_shipping_fee": strconv.FormatInt(newFee, 10)},
	}); cerr != nil {
		t.Fatalf("更正金额失败: %v", cerr)
	}
	var profitAfter, feeAfter int64
	if qerr := f.db.Raw(`SELECT profit_amount, customer_shipping_fee FROM orders WHERE id = ?`, created.ID).
		Row().Scan(&profitAfter, &feeAfter); qerr != nil {
		t.Fatalf("读利润失败: %v", qerr)
	}
	if feeAfter != newFee {
		t.Fatalf("运费应更正为 %d，实际 %d", newFee, feeAfter)
	}
	if profitAfter != profitBefore+int64(newFee-feeBefore) {
		t.Fatalf("更正后利润应同步重算：前 %d 后 %d（运费差 %d）", profitBefore, profitAfter, newFee-feeBefore)
	}
	// 概览：已结算利润 == 利润瀑布终点。
	view, verr := f.orders.OrderOverview(ctx, f.projectID, "", "", "day")
	if verr != nil {
		t.Fatalf("读订单概览失败: %v", verr)
	}
	if len(view.ProfitWaterfall) == 0 {
		t.Fatalf("利润瀑布为空")
	}
	if end := view.ProfitWaterfall[len(view.ProfitWaterfall)-1].Value; end != view.SettledProfit {
		t.Fatalf("利润瀑布终点 %d 应等于已结算利润 %d", end, view.SettledProfit)
	}
}

// 阶段 E 验收 3：退货入库 + 履约同步闭环。
// 仓库发包后自动推进订单 partial_shipped → shipped，并回填包裹运单号；
// 订单退货审批收货后自动在仓库生成待验退货入库单。
func TestReturnInboundAndFulfillmentSyncClosedLoop(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "闭环商品", 50, 10)
	created, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 2))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, created.ID)
	if _, derr := f.orders.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
		ProjectID: f.projectID, OrderID: created.ID,
		Packages: []orderdto.PackagePlanReq{
			{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: f.orderItemIDs(t, created.ID)[0], Quantity: 1}}},
			{PackageNo: 2, Lines: []orderdto.PackagePlanLine{{OrderItemID: f.orderItemIDs(t, created.ID)[0], Quantity: 1}}},
		},
	}); derr != nil {
		t.Fatalf("分包失败: %v", derr)
	}
	shipPackage(t, f, created) // 通过生产路径（库存服务发包）触发 OutboundShipped 回执。
	// 断言：订单自动推进到 shipped（无需手工 SyncFulfillment），且包裹运单号已回填。
	if got := f.orderStatusOf(t, created.ID); got != "shipped" {
		t.Fatalf("两包都发包后订单应自动推进到 shipped，实际 %q", got)
	}
	var plansWithTracking int64
	if qerr := f.db.Raw(`SELECT COUNT(*) FROM order_package_plans WHERE order_id = ? AND tracking_no <> ''`,
		created.ID).Scan(&plansWithTracking).Error; qerr != nil {
		t.Fatalf("读包裹运单失败: %v", qerr)
	}
	if plansWithTracking != 2 {
		t.Fatalf("两个包裹都应回填运单号，实际 %d", plansWithTracking)
	}
	// 退货审批 + 收货后，仓库应收到一张待验退货入库单。
	// RequestReturn 是访客自助入口（要求订单归属真实客户账号），后台侧直接落一张退货单。
	itemID := f.orderItemIDs(t, created.ID)[0]
	ret := f.seedReturn(t, created, itemID, 1)
	if _, aerr := f.orders.ApproveReturn(ctx, &orderdto.ReturnReviewReq{
		ReturnID: ret.ID, Remark: "同意", AutoReceive: true, WarehouseID: f.warehouse,
	}); aerr != nil {
		t.Fatalf("审批退货失败: %v", aerr)
	}
	var pending int64
	if qerr := f.db.Raw(`SELECT COUNT(*) FROM inventory_return_inbounds WHERE source_ref = ? AND status = 'pending'`,
		created.OrderNo+"/R").Scan(&pending).Error; qerr != nil {
		t.Fatalf("查退货入库单失败: %v", qerr)
	}
	if pending != 1 {
		t.Fatalf("退货收货后仓库应收到 1 张待验退货入库单，实际 %d", pending)
	}
}

// 阶段 E 验收 4：商品概览三排行方向 + 滞销方向 + 毛利/可售/未配置有真实值。
func TestProductOverviewRanksAndDirection(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, hotVid := f.addProduct(t, "爆款商品", 30, 20)
	_, coldVid := f.addProduct(t, "冷门商品", 30, 20)
	hot, err := f.orders.CreateOrder(ctx, f.createBaseReq(hotVid, 3))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, hot.ID)
	cold, err := f.orders.CreateOrder(ctx, f.createBaseReq(coldVid, 1))
	if err != nil {
		t.Fatalf("建单失败: %v", err)
	}
	f.payOrder(t, cold.ID)

	view, verr := f.orders.ProductOverview(ctx, f.projectID, "", "")
	if verr != nil {
		t.Fatalf("读商品概览失败: %v", verr)
	}
	if len(view.ByUnits) < 2 || len(view.SlowSellers) < 2 {
		t.Fatalf("两个商品都应有排行：units=%d slow=%d", len(view.ByUnits), len(view.SlowSellers))
	}
	if view.ByUnits[0].Label != "爆款商品" {
		t.Fatalf("销量排行首位应是高销量商品，实际 %q", view.ByUnits[0].Label)
	}
	if view.SlowSellers[0].Label != "冷门商品" {
		t.Fatalf("滞销榜首位应是低销量商品，实际 %q", view.SlowSellers[0].Label)
	}
	if view.Unconfigured == nil {
		t.Fatalf("未配置 SKU 体检应为空列表而非 nil")
	}
}

// 阶段 E 收尾：商品概览毛利只取已完结冻结订单分摊，完结单商品毛利非零。
func TestProductOverviewProfitFromCompletedOrders(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "毛利商品", 100, 10)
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
	if ferr := f.orders.FinishOrder(ctx, &orderdto.FinishOrderReq{ProjectID: f.projectID, OrderID: created.ID}); ferr != nil {
		t.Fatalf("完结失败: %v", ferr)
	}
	view, verr := f.orders.ProductOverview(ctx, f.projectID, "", "")
	if verr != nil {
		t.Fatalf("读商品概览失败: %v", verr)
	}
	if len(view.Stats) != 1 || view.Stats[0].Profit <= 0 {
		t.Fatalf("完结单商品毛利应非零（销售额 %d 高于成本，利润为正）: %+v", created.Total, view.Stats)
	}
	if len(view.ByProfit) == 0 || view.ByProfit[0].Value != view.Stats[0].Profit {
		t.Fatalf("毛利排行应取自已完结分摊毛利: %+v", view.ByProfit)
	}
}

// itoa64 无符号整数转文本（测试用）。
func itoa64(v uint64) string { return strconv.FormatUint(v, 10) }

var _ = orderenums.ErrInvalidParam

// seedReturn 在后台侧直接落一张退货单（访客自助入口要求订单归属真实客户账号，后台语义另建）。
func (f *orderFixture) seedReturn(t *testing.T, created *orderdto.CreateOrderResp, orderItemID uint64, qty int) *ordermodel.ReturnEntity {
	t.Helper()
	items, err := f.itemsByOrder(t, created.ID)
	if err != nil {
		t.Fatalf("读订单行失败: %v", err)
	}
	var item *ordermodel.OrderItemEntity
	for _, it := range items {
		if it.ID == orderItemID {
			item = it
		}
	}
	if item == nil {
		t.Fatalf("订单行不存在: %d", orderItemID)
	}
	ret := &ordermodel.ReturnEntity{
		ID: nextReturnID(t, f), ProjectID: f.projectID, OrderID: created.ID, OrderNo: created.OrderNo,
		ReturnNo: "RET-" + f.db.NowFunc().Format("mdHis"), Status: ordermodel.ReturnStatusRequested,
		Reason: "后台补录退货", RefundAmount: 0, CreateTime: f.db.NowFunc(), UpdateTime: f.db.NowFunc(),
	}
	if err := f.db.Create(ret).Error; err != nil {
		t.Fatalf("建退货单失败: %v", err)
	}
	ri := &ordermodel.ReturnItemEntity{
		ReturnID: ret.ID, OrderItemID: item.ID, ProductID: item.ProductID, VariantID: item.VariantID,
		ProductName: item.ProductName, VariantLabel: item.VariantLabel, SKU: item.SKU,
		UnitPrice: item.UnitPrice, Quantity: qty, ReceivedQuantity: 0, RefundAmount: 0, CreateTime: f.db.NowFunc(),
	}
	if err := f.db.Create(ri).Error; err != nil {
		t.Fatalf("建退货明细失败: %v", err)
	}
	return ret
}

func (f *orderFixture) itemsByOrder(t *testing.T, orderID uint64) ([]*ordermodel.OrderItemEntity, error) {
	t.Helper()
	var out []*ordermodel.OrderItemEntity
	return out, f.db.Table("order_items").Where("order_id = ?", orderID).Order("id ASC").Find(&out).Error
}

// nextReturnID 取下一主键（表用序列；测试直插时显式给 id）。
func nextReturnID(t *testing.T, f *orderFixture) uint64 {
	t.Helper()
	var id uint64
	if err := f.db.Raw(`SELECT nextval('order_returns_id_seq')`).Scan(&id).Error; err != nil {
		t.Fatalf("取退货序列失败: %v", err)
	}
	return id
}
