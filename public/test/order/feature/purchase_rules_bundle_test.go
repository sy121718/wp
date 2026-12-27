package feature

import (
	orderdto "go_wp/internal/module/order/dto"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	json "go_wp/pkg/jsonx"
	"testing"
)

func TestPurchaseTierAndSelectedBundleQuoteOrderCancelPG(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	childID, childVar := f.addProduct(t, "套餐口味", 10, 30)
	if err := f.products.SavePurchaseRule(ctx, &productdto.PurchaseRuleSaveReq{ProjectID: f.projectID, ProductID: childID, MinimumQuantity: 1, Kind: "fixed", Tiers: []productdto.PurchaseTierReq{{MinimumQuantity: 6, Price: "9.00"}}}); err != nil {
		t.Fatal(err)
	}
	price := 100.0
	parent, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "自选套餐", ProductType: "bundle", DefaultPrice: &price})
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	current, err := f.products.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: parent.ID})
	if err != nil || len(current.Variants) != 1 {
		t.Fatalf("套餐默认规格: %+v %v", current, err)
	}
	code := "SELECTED-BUNDLE"
	variant, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: current.Variants[0].ID, SKUCode: &code, Price: &price, Enabled: &enabled, SKULines: []productdto.SKULineReq{{SKUCode: "SKU-套餐口味", Qty: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	max := 6
	if err = f.products.SaveBundleItems(ctx, &productdto.SaveBundleReq{ProjectID: f.projectID, ProductID: parent.ID, Items: []productdto.BundleItemReq{{ItemProductID: childID, MinQty: 1, MaxQty: &max, DefaultQty: 3, ExtraPriceCents: 50, AllowedVariantIDs: []string{childVar}, DefaultVariantID: childVar}}}); err != nil {
		t.Fatal(err)
	}
	if err = f.products.SaveBundleConfig(ctx, &productdto.BundleConfigFormReq{ProjectID: f.projectID, ProductID: parent.ID, PricingMode: "discount", DiscountPct: "10", MinTotalQty: "3", MaxTotalQty: "6", Layout: "list"}); err != nil {
		t.Fatal(err)
	}
	if err = f.products.SavePurchaseRule(ctx, &productdto.PurchaseRuleSaveReq{ProjectID: f.projectID, ProductID: parent.ID, MinimumQuantity: 2, Kind: "percent", Tiers: []productdto.PurchaseTierReq{{MinimumQuantity: 2, PercentOff: 20}}}); err != nil {
		t.Fatal(err)
	}
	if err = f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: parent.ID, Status: "published"}); err != nil {
		t.Fatal(err)
	}
	items, err := f.products.BundleItems(ctx, f.projectID, parent.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	selected := []productcontract.PurchaseSelectionReq{{ItemID: items[0].ID, VariantID: childVar, Quantity: 3}}
	lines := []productcontract.PurchaseLineReq{{VariantID: variant.ID, Quantity: 2, Selections: selected}}
	quote, err := f.products.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: f.projectID, PublishedOnly: true}, lines)
	if err != nil {
		t.Fatal(err)
	}
	if quote.Subtotal != 4188 || quote.Lines[0].Variant.SKULines[0].Qty != 3 {
		t.Fatalf("统一报价应为4188且每套需求3: %+v", quote)
	}
	req := f.createBaseReq(variant.ID, 2)
	req.Items[0].Selections = selected
	order, err := f.orders.CreateOrder(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: order.ID})
	if err != nil {
		t.Fatal(err)
	}
	var frozen productcontract.PurchaseSnapshot
	if len(detail.Items) != 1 || json.Unmarshal(detail.Items[0].PurchaseSnapshot, &frozen) != nil || frozen.UnitPrice != 2094 || len(frozen.Selections) != 1 || order.Total != 4188 || f.reservedOf(t, childVar) != 6 {
		t.Fatalf("建单/快照/预占不一致: order=%+v detail=%+v snapshot=%+v", order, detail, frozen)
	}
	// 运营修改配置后取消订单，仍应释放成交时的6件，不能读取新的每套数量或加价。
	if err = f.products.SaveBundleItems(ctx, &productdto.SaveBundleReq{ProjectID: f.projectID, ProductID: parent.ID, Items: []productdto.BundleItemReq{{ItemProductID: childID, MinQty: 1, DefaultQty: 1, ExtraPriceCents: 9900}}}); err != nil {
		t.Fatal(err)
	}
	after, _ := f.products.BundleItems(ctx, f.projectID, parent.ID)
	if after[0].ID != items[0].ID {
		t.Fatal("重存同一组件改变了稳定选项身份")
	}
	if _, err = f.orders.CancelOrder(ctx, &orderdto.CancelOrderReq{ProjectID: f.projectID, OrderID: order.ID, Reason: "测试冻结释放"}); err != nil {
		t.Fatal(err)
	}
	if f.reservedOf(t, childVar) != 0 {
		t.Fatal("取消未按冻结SKU需求释放")
	}
	lines[0].Quantity = 1
	if _, err = f.products.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: f.projectID}, lines); err == nil {
		t.Fatal("起订量未强制执行")
	}
}
