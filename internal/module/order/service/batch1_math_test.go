package orderservice

import (
	"math"
	"math/big"
	"testing"

	ordermodel "go_wp/internal/module/order/model"
)

func TestBatch1LargeOrderDiscountAndRateMath(t *testing.T) {
	// 超过 3000 万分 (3e9) 时 int64 直接相乘会溢出；big.Int 实现必须精确无回绕。
	items := []*ordermodel.OrderItemEntity{
		{LineSubtotal: 4_000_000_000},
		{LineSubtotal: 4_000_000_000},
	}
	allocateLineDiscounts(items, 8_000_000_000, 4_000_000_000)
	if items[0].LineDiscount != 2_000_000_000 || items[1].LineDiscount != 2_000_000_000 {
		t.Fatalf("大额折扣分摊失真: %+v %+v", items[0], items[1])
	}

	if got := mulDivInt64(math.MaxInt64, 2, 2); got != math.MaxInt64 {
		t.Fatalf("mulDivInt64 精确乘除错误: %d", got)
	}
	if got := convertCents(math.MaxInt64, big.NewRat(10, 1)); got != math.MaxInt64 {
		t.Fatalf("convertCents 溢出应夹取 MaxInt64，实际 %d", got)
	}
	if got := formatRate(big.NewRat(1, 8)); got != "0.125" {
		t.Fatalf("formatRate 期望 0.125，实际 %q", got)
	}
}
