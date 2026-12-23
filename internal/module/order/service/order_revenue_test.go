package orderservice

import (
	"math/big"
	"testing"

	ordermodel "go_wp/internal/module/order/model"
)

func TestOrderBaseRevenueShippingCorrections(t *testing.T) {
	order := &ordermodel.OrderEntity{Total: 5001, BaseTotal: 8123, ShippingTotal: 100}
	for shipping, want := range map[int64]int64{98: 8120, 99: 8121, 100: 8123, 101: 8125} {
		order.CustomerShippingFee = shipping
		if got := orderBaseRevenue(order, big.NewRat(3, 2)); got != want {
			t.Errorf("运费 %d 主币收入应为 %d，实际 %d", shipping, want, got)
		}
	}
}
