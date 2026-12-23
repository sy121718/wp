package feature

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderhttp "go_wp/internal/module/order/inbound/http"
)

func TestOrderStatusCannotBypassFreezeOrRelease(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()
	_, variant := f.addProduct(t, "状态保护", 100, 15)
	coupon := f.addCoupon(t, &orderdto.CouponSaveReq{Code: "reserved", DiscountType: "fixed", DiscountValue: 100})
	req := f.createBaseReq(variant, 2)
	req.CouponCode = "RESERVED"
	pending, err := f.orders.CreateOrder(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	paid := f.workbenchOrder(t, variant, false)
	shipped := f.workbenchOrder(t, variant, true)
	engine := orderBulkFormEngine(orderhttp.NewHandle(f.orders))
	for _, tc := range []struct {
		id             uint64
		status, target string
	}{
		{pending.ID, "pending", "failed"}, {paid.ID, "paid", "failed"}, {shipped.ID, "shipped", "completed"},
	} {
		for _, key := range []string{"orderId", "ids"} {
			form := url.Values{key: {strconv.FormatUint(tc.id, 10)}, "toStatus": {tc.target}}
			rec := orderBulkPost(engine, "/api/order/status", form)
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "data-ui-error") || !strings.Contains(rec.Body.String(), "状态") {
				t.Fatalf("%s %s 状态拒绝应返回明确冲突 %d %s", key, tc.target, rec.Code, rec.Body.String())
			}
			row, err := f.orderModel.GetByID(ctx, tc.id, f.projectID)
			if err != nil || row.Status != tc.status || row.FrozenAt != nil || row.CompletedAt != nil {
				t.Fatalf("被拒绝的订单被改变 %v %+v", err, row)
			}
		}
	}
	err = f.orders.ChangeStatusBatch(ctx, []*orderdto.ChangeStatusReq{{OrderID: pending.ID, ToStatus: "paid"}, {OrderID: shipped.ID, ToStatus: " completed "}})
	if err == nil {
		t.Fatal("混合流转必须整批回滚")
	}
	row, err := f.orderModel.GetByID(ctx, pending.ID, f.projectID)
	if err != nil || row.Status != "pending" || f.reservedOf(t, variant) != 3 || f.couponUsedCount(t, coupon.ID) != 1 || f.redemptionCount(t, coupon.ID) != 1 {
		t.Fatal("拒绝后必须保留待支付订单、库存和优惠码")
	}
	for _, id := range []uint64{pending.ID, paid.ID} {
		if _, err := f.orders.CancelOrder(ctx, &orderdto.CancelOrderReq{OrderID: id, Reason: "取消履约"}); err != nil {
			t.Fatal(err)
		}
	}
	if f.reservedOf(t, variant) != 0 || f.couponUsedCount(t, coupon.ID) != 0 || f.redemptionCount(t, coupon.ID) != 0 {
		t.Fatal("正常取消后应释放全部库存与优惠码")
	}
	f.finishWorkbenchOrder(t, shipped.ID)
	frozen, err := f.orderModel.GetByID(ctx, shipped.ID, f.projectID)
	if err != nil || frozen.Status != "completed" || frozen.FrozenAt == nil || frozen.CompletedAt == nil {
		t.Fatalf("正常完结应冻结 %v %+v", err, frozen)
	}
}

func TestPostFeeAdjustmentsRespectPostingDateAndFilters(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()
	_, variant := f.addProduct(t, "通道费结算", 100, 5)
	order := f.workbenchOrder(t, variant, true)
	if err := f.orderModel.UpdateFields(ctx, f.projectID, order.ID, map[string]any{"fx_rate": "1.25", "attribution": `{"utm":{"source":"partner"}}`}); err != nil {
		t.Fatal(err)
	}
	f.finishWorkbenchOrder(t, order.ID)
	before, err := f.orderModel.GetByID(ctx, order.ID, f.projectID)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().UTC().AddDate(0, 0, -3).Format(time.DateOnly)
	user := int64(1)
	engine := workbenchEngine(t, f, &user)
	workbenchPost(t, engine, "/admin/orders/post-adjustment", url.Values{"projectId": {f.projectID}, "orderId": {strconv.FormatUint(order.ID, 10)}, "kind": {"fee"}, "amount": {"4.00"}, "reason": {"通道费补记"}, "adjustDay": {day}})
	for _, bad := range []float64{-1, 0, math.NaN(), math.Inf(1), math.MaxFloat64} {
		if err := f.orders.CreatePostAdjustment(ctx, &orderdto.PostAdjustmentReq{ProjectID: f.projectID, OrderID: order.ID, Kind: "fee", Amount: bad, Reason: "错误金额", AdjustDay: day}); err == nil {
			t.Errorf("接受了错误费用 %v", bad)
		}
	}
	if err := f.orders.CreatePostAdjustment(ctx, &orderdto.PostAdjustmentReq{ProjectID: f.projectID, OrderID: order.ID, Kind: "fee", Amount: 1, Reason: "错误币种", AdjustDay: day, Currency: "XXX"}); err == nil {
		t.Fatal("不应套用原单汇率到其他币种")
	}
	if err := f.orders.CreatePostAdjustment(ctx, &orderdto.PostAdjustmentReq{ProjectID: f.projectID, OrderID: order.ID, Kind: "other", Amount: 2, Reason: "其他费用", AdjustDay: day}); err != nil {
		t.Fatal(err)
	}
	rows, err := f.orderModel.ListPostAdjustments(ctx, f.projectID, order.ID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("明细不符 %v %+v", err, rows)
	}
	entries := map[string]int64{}
	for _, row := range rows {
		entries[row.Kind] += row.BaseAmount
		if row.Currency != before.Currency {
			t.Fatal("币种发生改变")
		}
	}
	if entries["fee"] != 500 || entries["other"] != 250 {
		t.Fatalf("冻结汇率换算不符 %v", entries)
	}
	for _, grain := range []string{"day", "week", "month"} {
		report, err := f.orders.SettlementSummary(ctx, f.projectID, day, day, grain)
		if err != nil || len(report.Periods) != 1 || report.Total.Orders != 0 || report.Total.Adjustments != 750 || report.Total.NetProfit != -750 || report.Periods[0].NetProfit != -750 {
			t.Fatalf("%s 调整日口径错误 %v %+v", grain, err, report)
		}
	}
	for _, tc := range []struct {
		method, source string
		want           int64
	}{{"manual", "partner", 750}, {"other", "partner", 0}, {"manual", "other", 0}} {
		overview, err := f.orders.OrderOverview(ctx, f.projectID, day, day, "day", tc.method, tc.source)
		if err != nil || overview.Settlement.Total.Adjustments != tc.want {
			t.Fatalf("付款/来源筛选不符 %+v %v %+v", tc, err, overview)
		}
	}
	after, err := f.orderModel.GetByID(ctx, order.ID, f.projectID)
	if err != nil || before.ProfitAmount != after.ProfitAmount || after.FrozenAt == nil || !after.FrozenAt.Equal(*before.FrozenAt) {
		t.Fatalf("原单冻结快照被修改 %v", err)
	}
	summary, err := f.orders.SettlementSummary(ctx, f.projectID, before.CompletedAt.UTC().Format(time.DateOnly), before.CompletedAt.UTC().Format(time.DateOnly), "day")
	if err != nil || summary.Total.NetProfit != before.ProfitAmount || summary.Total.Adjustments != 0 {
		t.Fatalf("原记账日不应重复扣除 %v %+v", err, summary)
	}
}
