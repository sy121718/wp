package feature

import (
	orderdto "go_wp/internal/module/order/dto"
	json "go_wp/pkg/jsonx"
	"testing"
)

func TestOrderImportFreezesTaxAndDefaultSnapshotPG(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "默认无税"
		if enabled {
			name = "配置税则"
		}
		t.Run(name, func(t *testing.T) {
			f := newOrderFixture(t)
			ctx := t.Context()
			_, variant := f.addProduct(t, "导入税快照商品", 10, 10)
			if enabled {
				if err := f.orders.SaveTaxRule(ctx, &orderdto.TaxRuleSaveReq{TaxScopeReq: orderdto.TaxScopeReq{ProjectID: f.projectID}, Name: "导入税则", Country: "CN", Rate: "10", TaxShipping: true, Enabled: true}); err != nil {
					t.Fatal(err)
				}
			}
			res, err := f.orders.CommitOrderImport(ctx, &orderdto.OrderImportCommitReq{ProjectID: f.projectID, OrderMode: orderdto.OrderImportModeSelf, Orders: []orderdto.OrderImportCommitOrder{{CustomerEmail: "import-tax@example.invalid", CustomerName: "导入客户", ShipCountry: "CN", ShipProvince: "广东", ShipAddress: "隔离地址", ShippingFee: "1.01", Items: []orderdto.OrderImportCommitItem{{VariantID: variant, Quantity: 3, UnitPrice: "1.01"}}}}})
			if err != nil || res == nil || len(res.CreatedOrders) != 1 {
				t.Fatalf("导入失败:%+v %v", res, err)
			}
			detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: res.CreatedOrders[0].ID})
			if err != nil {
				t.Fatal(err)
			}
			wantTotal, wantTax := int64(404), int64(0)
			if enabled {
				wantTotal, wantTax = 444, 40
			}
			var tax orderdto.TaxSnapshot
			if json.Unmarshal(detail.Head.TaxSnapshot, &tax) != nil || detail.Head.Total != wantTotal || detail.Head.TaxTotal != wantTax || detail.Head.NetSubtotal != 303 || tax.NetSubtotal != 303 || len(detail.Items) != 1 || len(detail.Items[0].TaxSnapshot) == 0 {
				t.Fatalf("导入须保留覆盖价并冻结税事实:head=%+v items=%+v tax=%+v", detail.Head, detail.Items, tax)
			}
			if enabled && (tax.RuleID == "" || detail.Items[0].LineTax != 30 || detail.Items[0].LineTotal != 333) {
				t.Fatalf("税规则未被导入消费: %+v %+v", tax, detail.Items[0])
			}
		})
	}
}
