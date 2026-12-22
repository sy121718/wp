package orderservice

import (
	"testing"

	ordermodel "go_wp/internal/module/order/model"
)

func TestCumulativeLineRefundAmountConservesTotal(t *testing.T) {
	item := &ordermodel.OrderItemEntity{Quantity: 3, LineTotal: 100}

	r1 := cumulativeLineRefundAmount(item, 0, 0, 1)
	r2 := cumulativeLineRefundAmount(item, 1, r1, 1)
	r3 := cumulativeLineRefundAmount(item, 2, r1+r2, 1)

	if r1 != 33 || r2 != 33 || r3 != 34 {
		t.Fatalf("期望 33/33/34，实际 %d/%d/%d", r1, r2, r3)
	}
	if sum := r1 + r2 + r3; sum != item.LineTotal {
		t.Fatalf("累计退款 %d 必须精确等于行总额 %d", sum, item.LineTotal)
	}

	if full := cumulativeLineRefundAmount(item, 0, 0, 3); full != 100 {
		t.Fatalf("一次全退期望 100，实际 %d", full)
	}
}
