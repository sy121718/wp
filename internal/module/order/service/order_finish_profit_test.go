package orderservice

import (
	"context"
	"math"
	"math/big"
	"testing"

	ordermodel "go_wp/internal/module/order/model"
)

func TestOrderProfitDoesNotDoubleCountShippingAndHonorsCorrections(t *testing.T) {
	svc := &Service{}
	rate := big.NewRat(1, 1)

	// 场景 1：Total 已包含初始运费（商品 10000 + ShippingTotal 1500 = 11500），CustomerShippingFee 初始等于 1500。
	e := &ordermodel.OrderEntity{
		ID:                  1,
		ProjectID:           "p1",
		Total:               11500,
		BaseTotal:           11500,
		ShippingTotal:       1500,
		CustomerShippingFee: 1500,
		CostTotal:           4000,
		ShipCostTotal:       1200,
		FeeTotal:            300,
		RefundTotal:         0,
	}
	profit, costTotal, shipCost, feeTotal, refundTotal := svc.computeOrderProfitTx(context.Background(), nil, "p1", e)
	if costTotal != 4000 || shipCost != 1200 || feeTotal != 300 || refundTotal != 0 {
		t.Fatalf("unexpected frozen cost/fee components: %d %d %d %d", costTotal, shipCost, feeTotal, refundTotal)
	}
	wantProfit := int64(11500 - 4000 - 1200 - 300)
	if profit != wantProfit {
		t.Fatalf("profit = %d, want %d (must not add CustomerShippingFee twice)", profit, wantProfit)
	}

	// 场景 2：更正框架修改了 base_total 后重算，应使用新的 BaseTotal。
	e.BaseTotal = 12000
	profitCorrectedBase, _, _, _, _ := svc.computeOrderProfitTx(context.Background(), nil, "p1", e)
	if profitCorrectedBase != 12000-4000-1200-300 {
		t.Fatalf("corrected base_total profit = %d, want %d", profitCorrectedBase, 12000-4000-1200-300)
	}

	// 场景 3：更正框架单独调整了 customer_shipping_fee（1500 -> 2500，差额 +1000），利润应同步反映差额。
	e.BaseTotal = 11500
	e.CustomerShippingFee = 2500
	profitCorrectedShip, _, _, _, _ := svc.computeOrderProfitTx(context.Background(), nil, "p1", e)
	if profitCorrectedShip != wantProfit+1000 {
		t.Fatalf("corrected shipping profit = %d, want %d", profitCorrectedShip, wantProfit+1000)
	}

	// 场景 4：无 BaseTotal 时回退到 Total * rate，同样不能双算初始运费。
	e.BaseTotal = 0
	e.CustomerShippingFee = 1500
	if got := orderBaseRevenue(e, rate); got != 11500 {
		t.Fatalf("orderBaseRevenue fallback = %d, want 11500", got)
	}

	// 场景 5：验证元到分四舍五入不会因浮点误差截断少 1 分。
	if cents := int64(math.Round(19.99 * 100)); cents != 1999 {
		t.Fatalf("rounded cents = %d, want 1999", cents)
	}
}
