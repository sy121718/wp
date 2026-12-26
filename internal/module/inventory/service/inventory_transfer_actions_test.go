package inventoryservice

import (
	inventorydto "go_wp/internal/module/inventory/dto"
	inventorymodel "go_wp/internal/module/inventory/model"
	"testing"
)

func TestTransferActionsByStatus(t *testing.T) {
	for status, want := range map[string]inventorydto.TransferActions{
		"requested": {CanReview: true, CanCancel: true}, "pending": {CanShip: true, CanCancel: true},
		"in_transit": {CanReceive: true}, "completed": {}, "cancelled": {}, "rejected": {}, "unexpected": {},
	} {
		got := toTransferRowResp(&inventorymodel.TransferListRow{Status: status})
		if got.Actions != want {
			t.Errorf("%s 动作 %+v，应为 %+v", status, got.Actions, want)
		}
	}
}
