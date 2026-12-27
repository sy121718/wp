package membershipservice

import (
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	"testing"
)

func TestTierRespFreeShippingZero(t *testing.T) {
	row := toTierResp(&membershipmodel.TierEntity{
		ID:   1,
		Name: "普通",
	}, []*membershipmodel.EntitlementEntity{
		{Kind: membershipenums.KindFreeShipping, ValueInt: 0},
	})
	if row.FreeShipping || row.HasEntitlement {
		t.Fatalf("free_shipping=0 时 FreeShipping 与 HasEntitlement 都应为 false，实际 %+v", row)
	}

	rowOn := toTierResp(&membershipmodel.TierEntity{
		ID:   2,
		Name: "黄金",
	}, []*membershipmodel.EntitlementEntity{
		{Kind: membershipenums.KindFreeShipping, ValueInt: 1},
	})
	if !rowOn.FreeShipping || !rowOn.HasEntitlement {
		t.Fatalf("free_shipping=1 时 FreeShipping 与 HasEntitlement 都应为 true，实际 %+v", rowOn)
	}
}
func TestTierRespKeepsFacts(t *testing.T) {
	row := toTierResp(&membershipmodel.TierEntity{
		ID: 7, Name: "黄金会员", ThresholdAmount: 100005, AutoUpgrade: true,
	}, []*membershipmodel.EntitlementEntity{
		{Kind: membershipenums.KindDiscount, ValueInt: 20},
		{Kind: membershipenums.KindFreeShipping, ValueInt: 1},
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
	row := toTierResp(&membershipmodel.TierEntity{ID: 1, Name: "普通会员"}, nil)
	if row.HasEntitlement || row.FreeShipping || row.HasDiscount || row.DiscountPercent != 0 {
		t.Errorf("无权益视图 = %+v", row)
	}
}
