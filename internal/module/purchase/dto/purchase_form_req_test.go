package purchasedto

import "testing"

func TestReceiptFormRejectsBrokenColumns(t *testing.T) {
	for _, form := range []PurchaseReceiptFormReq{
		{LineID: []string{"1", "2"}, Quantity: []string{"1"}, UnitPrice: []string{"", ""}},
		{LineID: []string{"1", "2"}, Quantity: []string{"1", "2"}, UnitPrice: []string{"5"}},
		{LineID: []string{"1"}, Quantity: []string{"1"}, UnitPrice: []string{"NaN"}},
		{LineID: []string{"1"}, Quantity: []string{"-1"}, UnitPrice: []string{""}},
	} {
		if err := form.Validate(); err == nil {
			t.Errorf("应拒绝 %+v", form)
		}
	}
}

func TestPurchaseCreateFormReqAsDraft(t *testing.T) {
	base := PurchaseCreateFormReq{
		ProjectID: "P1", Code: "PO-1", SourceID: "S1",
		LineSku: []string{"V1|P|TEE1"}, LineQuantity: []string{"2"}, LineUnitPrice: []string{"1.5"},
	}
	if got := base.CreateReq("op"); got.AsDraft {
		t.Fatalf("未勾选草稿时 AsDraft 应为 false")
	}
	base.AsDraft = true
	got := base.CreateReq("op")
	if !got.AsDraft {
		t.Fatalf("勾选草稿后 AsDraft 应为 true")
	}
	if len(got.Lines) != 1 || got.Lines[0].VariantID != "V1" || got.Lines[0].Quantity != 2 {
		t.Fatalf("采购行解析错位：%+v", got.Lines)
	}
}
