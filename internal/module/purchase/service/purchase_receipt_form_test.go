package purchaseservice

import (
	"testing"

	purchasedto "go_wp/internal/module/purchase/dto"
)

func TestReceiptRequest(t *testing.T) {
	cases := []struct {
		name    string
		form    purchasedto.PurchaseReceiptFormReq
		invalid bool
		want    []purchasedto.ReceiptLineReq
	}{
		{
			name: "整单多行各自数量",
			form: purchasedto.PurchaseReceiptFormReq{
				ProjectID: " P1 ", OrderID: " O1 ", RequestID: " R1 ",
				LineID:   []string{"L1", "L2"},
				Quantity: []string{"3", "4"}, UnitPrice: []string{"", ""},
			},
			want: []purchasedto.ReceiptLineReq{{LineID: "L1", Quantity: 3}, {LineID: "L2", Quantity: 4}},
		},
		{
			name: "数量为 0 的行整行跳过（不错位）",
			form: purchasedto.PurchaseReceiptFormReq{
				OrderID:   "O1",
				LineID:    []string{"L1", "L2", "L3"},
				Quantity:  []string{"0", "5", ""},
				UnitPrice: []string{"", "2.5", ""},
			},
			want: func() []purchasedto.ReceiptLineReq {
				price := 2.5
				return []purchasedto.ReceiptLineReq{{LineID: "L2", Quantity: 5, UnitPrice: &price}}
			}(),
		},
		{
			name: "空行号拒绝整单",
			form: purchasedto.PurchaseReceiptFormReq{
				OrderID:  "O1",
				LineID:   []string{"", "L2"},
				Quantity: []string{"7", "1"}, UnitPrice: []string{"", ""},
			},
			invalid: true,
		},
		{
			name: "一格没填 → 空行集（由服务层报没有可收货的行）",
			form: purchasedto.PurchaseReceiptFormReq{
				OrderID:  "O1",
				LineID:   []string{"L1"},
				Quantity: []string{"0"}, UnitPrice: []string{""},
			},
			want: nil,
		},
		{
			name: "数量列缺失拒绝整单",
			form: purchasedto.PurchaseReceiptFormReq{
				OrderID:  "O1",
				LineID:   []string{"L1", "L2"},
				Quantity: []string{"2"},
			},
			invalid: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := receiptRequest(&tc.form, "op")
			if tc.invalid {
				if err == nil {
					t.Fatal("应拒绝不完整的收货行")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Lines) != len(tc.want) {
				t.Fatalf("行数 = %d，want %d：%+v", len(got.Lines), len(tc.want), got.Lines)
			}
			for i := range tc.want {
				if got.Lines[i].LineID != tc.want[i].LineID || got.Lines[i].Quantity != tc.want[i].Quantity {
					t.Fatalf("第 %d 行 = %+v，want %+v", i, got.Lines[i], tc.want[i])
				}
				switch {
				case tc.want[i].UnitPrice == nil && got.Lines[i].UnitPrice != nil:
					t.Fatalf("第 %d 行不该有到货价，实际 %v", i, *got.Lines[i].UnitPrice)
				case tc.want[i].UnitPrice != nil && got.Lines[i].UnitPrice == nil:
					t.Fatalf("第 %d 行缺少到货价 %v", i, *tc.want[i].UnitPrice)
				case tc.want[i].UnitPrice != nil && *got.Lines[i].UnitPrice != *tc.want[i].UnitPrice:
					t.Fatalf("第 %d 行到货价 = %v，want %v", i, *got.Lines[i].UnitPrice, *tc.want[i].UnitPrice)
				}
			}
			if got.OrderID != "O1" {
				t.Fatalf("单号应去掉首尾空白，实际 %q", got.OrderID)
			}
			if got.OperatorID != "op" {
				t.Fatalf("操作人应透传，实际 %q", got.OperatorID)
			}
		})
	}
}
