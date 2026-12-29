package membershipservice

import (
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	"testing"
)

func TestTierRespFreeShippingZero(t *testing.T) {
	row := toTierResp(&membershipmodel.TierEntity{
		ID:           1,
		Name:         "普通",
		FreeShipping: new(false),
	})
	if len(row.Entitlements) != 1 || row.Entitlements[0].Kind != membershipenums.KindFreeShipping || row.Entitlements[0].ValueInt != 0 {
		t.Fatalf("显式关闭应保留 0 值权益 %+v", row.Entitlements)
	}
	if row.FreeShipping || row.HasEntitlement {
		t.Fatalf("free_shipping=0 时 FreeShipping 与 HasEntitlement 都应为 false，实际 %+v", row)
	}

	rowOn := toTierResp(&membershipmodel.TierEntity{
		ID:           2,
		Name:         "黄金",
		FreeShipping: new(true),
	})
	if !rowOn.FreeShipping || !rowOn.HasEntitlement {
		t.Fatalf("free_shipping=1 时 FreeShipping 与 HasEntitlement 都应为 true，实际 %+v", rowOn)
	}
}
func TestTierRespKeepsFacts(t *testing.T) {
	row := toTierResp(&membershipmodel.TierEntity{
		ID: 7, Name: "黄金会员", ThresholdAmount: 100005, AutoUpgrade: true,
		FreeShipping: new(true), DiscountPercent: new(int16(20)),
	})
	if row.ThresholdAmount != 100005 {
		t.Errorf("门槛应保持分（100005），实际 %d", row.ThresholdAmount)
	}
	if !row.FreeShipping || !row.HasDiscount || row.DiscountPercent != 20 {
		t.Errorf("权益视图 = %+v", row)
	}
	if !row.HasEntitlement {
		t.Errorf("有权益时 HasEntitlement 应为真")
	}
}

func TestTierRespNoEntitlement(t *testing.T) {
	row := toTierResp(&membershipmodel.TierEntity{ID: 1, Name: "普通会员"})
	if row.Entitlements == nil || len(row.Entitlements) != 0 || row.HasEntitlement || row.FreeShipping || row.HasDiscount || row.DiscountPercent != 0 {
		t.Errorf("无权益视图 = %+v", row)
	}
}
