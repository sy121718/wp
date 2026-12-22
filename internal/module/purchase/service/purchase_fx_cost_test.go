package purchaseservice

import (
	"math"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	purchasemodel "go_wp/internal/module/purchase/model"
)

func TestBUS002ApplyLandedCostsMatchesFXBaseUnitCost(t *testing.T) {
	unitPrice := 10.0
	costPrice := unitPrice
	fxRate := 7.2
	po := &purchasemodel.PurchaseOrderEntity{ShippingFee: 20.0, TaxFee: 0, OtherFee: 0}
	lines := []*purchasemodel.PurchaseLineEntity{{Quantity: 10}}
	stockLines := []inventorydto.StockChangeLineReq{{CostPrice: &costPrice}}
	items := []*purchasemodel.ReceiptItemEntity{{UnitPrice: unitPrice, Quantity: 5}}

	applyLandedCosts(po, lines, stockLines, items, &fxRate)

	want := (10.0 + 2.0) * 7.2 // 86.4
	if stockLines[0].CostPrice == nil || math.Abs(*stockLines[0].CostPrice-want) > 1e-9 {
		t.Fatalf("stockLines CostPrice 期望 %.4f，实际 %v", want, stockLines[0].CostPrice)
	}
	if items[0].BaseUnitCost == nil || math.Abs(*items[0].BaseUnitCost-want) > 1e-9 {
		t.Fatalf("items BaseUnitCost 期望 %.4f，实际 %v", want, items[0].BaseUnitCost)
	}
}
