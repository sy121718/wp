package purchaseservice

import (
	"math"
	"testing"
	"time"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
)

func TestAgingBucketsDeductsReturnCredit(t *testing.T) {
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	due := now.AddDate(0, 0, 10)
	rows := []purchasemodel.UnpaidBillRow{
		{
			BillEntity: purchasemodel.BillEntity{
				ID: "b1", Amount: 1000, BaseAmount: 1000, OrderIDs: `["ord-1"]`, DueAt: &due,
			},
		},
		{
			BillEntity: purchasemodel.BillEntity{
				ID: "b2", Amount: 200, BaseAmount: 200, OrderIDs: `["ord-2"]`, DueAt: &due,
			},
		},
	}
	credits := map[string]float64{
		"ord-1": 250,
		"ord-2": 500, // 超过账单余额，不应产生负数
		"ord-3": 999, // 无对应账单，不应冲减其他单
	}
	aging := agingBucketsOf(rows, 7, now, credits)
	if math.Abs(aging.Total-750) > 1e-9 || math.Abs(aging.NotDue-750) > 1e-9 {
		t.Fatalf("退货冲减后应付期望 750，实际 %+v", aging)
	}
}

func TestBuildPurchaseLinesDedupAfterPrefixStrip(t *testing.T) {
	_, err := buildPurchaseLines("proj-1", "ord-1", "SZ", []purchasedto.PurchaseLineReq{
		{SKUCode: "SZ_SKU1", Quantity: 2, UnitPrice: 10},
		{SKUCode: "SKU1", Quantity: 3, UnitPrice: 12},
	})
	if errKey(err) != purchaseenums.ErrPurchaseLineDuplicate {
		t.Fatalf("带仓前缀与裸码重复 SKU 应返回 %s，实际 %v", purchaseenums.ErrPurchaseLineDuplicate, err)
	}
}
