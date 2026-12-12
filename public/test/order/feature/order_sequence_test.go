package feature

import (
	"fmt"
	"math/rand/v2"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
)

// TestPaidReturnPartitions 同样的未发货订单，分次退货再取消的总归还量必须相同。
func TestPaidReturnPartitions(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	for i, seed := range []uint64{0, 0, 0, 0, 317, 8743, 19213, 77237} {
		quantity := 4
		var parts []int
		if seed == 0 {
			parts = [][]int{{3}, {1, 2}, {2, 1}, {1, 1, 1}}[i]
		} else {
			// 正数表示审核收货，负数表示拒绝。拒绝不能消耗下一次可退额度。
			quantity = 9
			rng := rand.New(rand.NewPCG(seed, 3))
			for left := quantity - 1; left > 0; {
				parts = append(parts, -(1 + rng.IntN(left)))
				n := 1 + rng.IntN(min(3, left))
				parts = append(parts, n)
				left -= n
			}
		}
		t.Run(fmt.Sprintf("seed=%d_%v", seed, parts), func(t *testing.T) {
			_, vid := f.addProduct(t, fmt.Sprintf("分次退货%d", i), 30, 10)
			id, user, items := f.paidOrderWithLines(t, fmt.Sprintf("partition%d@example.invalid", i), []orderLine{{variantID: vid, quantity: quantity}})
			remaining := quantity
			check := func(status string) {
				t.Helper()
				d, err := f.orders.GetOrder(t.Context(), &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: id})
				if err != nil {
					t.Fatal(err)
				}
				if d.Head.Status != status || countLogs(d, ordermodel.OrderStatusPaid) != 1 {
					t.Fatalf("订单状态 %s，支付落账记录 %d", d.Head.Status, countLogs(d, ordermodel.OrderStatusPaid))
				}
				if qty, reserved := f.stockOf(t, vid), f.reservedOf(t, vid); qty != 10 || reserved != remaining {
					t.Fatalf("在库/预占=%d/%d，期望 10/%d", qty, reserved, remaining)
				}
			}
			check(ordermodel.OrderStatusPaid)
			for _, qty := range parts {
				paid, err := f.orders.PayOrder(t.Context(), &orderdto.PayOrderReq{OrderID: id, PaymentMethod: "paypal", TransactionID: fmt.Sprintf("retry-%d-%d", id, remaining)})
				if err != nil || !paid.AlreadyPaid {
					t.Fatalf("重复支付应命中原订单：%+v %v", paid, err)
				}
				check(ordermodel.OrderStatusPaid)
				if qty < 0 {
					r := f.requestReturn(t, id, user, items[vid], -qty)
					check(ordermodel.OrderStatusPaid)
					if _, err := f.orders.RejectReturn(t.Context(), &orderdto.ReturnReviewReq{ReturnID: r.ID, Remark: "拒绝本次申请"}); err != nil {
						t.Fatal(err)
					}
					check(ordermodel.OrderStatusPaid)
					continue
				}
				r := f.requestReturn(t, id, user, items[vid], qty)
				check(ordermodel.OrderStatusPaid)
				if _, err = f.orders.ApproveReturn(t.Context(), &orderdto.ReturnReviewReq{ReturnID: r.ID, AutoReceive: true, Remark: "同意"}); err != nil {
					t.Fatal(err)
				}
				remaining -= qty
				check(ordermodel.OrderStatusPaid)
			}
			if _, err := f.orders.CancelOrder(t.Context(), &orderdto.CancelOrderReq{OrderID: id, Reason: "取消剩余部分"}); err != nil {
				t.Fatal(err)
			}
			remaining = 0
			check(ordermodel.OrderStatusCancelled)
		})
	}
}
