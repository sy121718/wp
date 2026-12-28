package orderservice

import (
	orderdto "go_wp/internal/module/order/dto"
	"testing"
)

func TestOrderActionsPerState(t *testing.T) {
	for _, tc := range []struct {
		status         string
		frozen, active bool
		want           orderdto.OrderActions
	}{
		{"pending", false, false, orderdto.OrderActions{CanPay: true, CanCancel: true, CanNote: true}},
		{"paid", false, false, orderdto.OrderActions{CanAdjustItems: true, CanCancel: true, CanDispatch: true, CanChangeAddress: true, CanReplace: true, CanStartAftersale: true}},
		{"ready_to_ship", false, false, orderdto.OrderActions{CanAdjustItems: true, CanStartAftersale: true, CanNote: true}},
		{"partial_shipped", false, false, orderdto.OrderActions{CanAdjustItems: true, CanStartAftersale: true, CanNote: true}},
		{"reshipping", false, false, orderdto.OrderActions{CanStartAftersale: true, CanNote: true}},
		{"shipped", false, false, orderdto.OrderActions{CanFinish: true, CanStartAftersale: true, CanNote: true}},
		{"shipped", false, true, orderdto.OrderActions{CanStartAftersale: true, CanNote: true}},
		{"shipped", true, false, orderdto.OrderActions{}},
		{"completed", true, false, orderdto.OrderActions{CanAdjustCompleted: true}},
		{"unknown", false, false, orderdto.OrderActions{}},
	} {
		if got := orderActions(tc.status, tc.frozen, tc.active); got != tc.want {
			t.Errorf("状态 %s 冻结 %v 售后 %v 允许动作 %+v，预期 %+v", tc.status, tc.frozen, tc.active, got, tc.want)
		}
	}
}
