package feature

import (
	"github.com/google/uuid"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	cartservice "go_wp/internal/module/cart/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	orderdto "go_wp/internal/module/order/dto"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"testing"
)

func TestCartInvalidLinesRemainVisibleRemovableAndPrivatePG(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	aid, av := f.addProduct(t, "起订后变更", 10, 10)
	bid, bv := f.addProduct(t, "仍然可售", 20, 10)
	snap := f.addToCart(t, av, 1, "")
	snap = f.addToCart(t, bv, 1, snap.Cookie)
	lineID := snap.Items[0].LineID
	if err := f.products.SavePurchaseRule(ctx, &productdto.PurchaseRuleSaveReq{ProjectID: f.projectID, ProductID: aid, MinimumQuantity: 3, Kind: "fixed"}); err != nil {
		t.Fatal(err)
	}
	read, err := f.cart.View(ctx, &cartdto.CartViewReq{ProjectID: f.projectID, Cookie: snap.Cookie})
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Items) != 2 || read.Items[0].State != "needs_adjustment" || read.Items[0].PriceValid || !read.Items[0].CanChangeQuantity || !read.Items[0].CanDelete || read.Items[0].MinimumQuantity != 3 || read.Items[1].State != "purchasable" || read.Total != 2000 || read.CanCheckout {
		t.Fatalf("起订变更不能使整车不可读: %+v", read)
	}
	if _, err = f.cart.Checkout(ctx, f.checkoutReq(snap.Cookie)); err == nil {
		t.Fatal("未解决行不能建单")
	}
	quantity := 3
	updated, err := f.cart.SetQuantity(ctx, &cartdto.CartSetQuantityReq{ProjectID: f.projectID, LineID: lineID, Quantity: &quantity, Cookie: snap.Cookie})
	if err != nil || !updated.CanCheckout || updated.Total != 5000 {
		t.Fatalf("改数量必须恢复有效: %+v %v", updated, err)
	}
	if err = f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: aid, Status: "archived"}); err != nil {
		t.Fatal(err)
	}
	read, err = f.cart.View(ctx, &cartdto.CartViewReq{ProjectID: f.projectID, Cookie: updated.Cookie})
	if err != nil {
		t.Fatal(err)
	}
	a := read.Items[0]
	if a.LineID != lineID || a.State != "unavailable" || !a.CanDelete || a.CanChangeQuantity || a.PriceValid || a.ProductName != "" || a.VariantLabel != "" || a.SKU != "" || a.ProductID != "" || a.VariantID != "" || len(a.Selections) > 0 || read.Items[1].ProductName == "" {
		t.Fatalf("失效行应安全可删且不遮住其它行: %+v", read)
	}
	zero := 0
	deleted, err := f.cart.SetQuantity(ctx, &cartdto.CartSetQuantityReq{ProjectID: f.projectID, LineID: lineID, Quantity: &zero, Cookie: updated.Cookie})
	if err != nil || len(deleted.Items) != 1 || !deleted.CanCheckout {
		t.Fatalf("删除失效行失败: %+v %v", deleted, err)
	}
	siteID := f.publishCartProducts(t, "cart-state.example.test", bid)
	current := cartservice.WithSiteScope(ctx, siteID, "cart-state.example.test")
	if visible, err := f.cart.View(current, &cartdto.CartViewReq{ProjectID: f.projectID, Cookie: deleted.Cookie}); err != nil || visible.Items[0].State != "purchasable" {
		t.Fatalf("真实本站发布必须可见: %+v %v", visible, err)
	}
	other := cartservice.WithSiteScope(ctx, uuid.NewString(), "other.example.test")
	hidden, err := f.cart.View(other, &cartdto.CartViewReq{ProjectID: f.projectID, Cookie: deleted.Cookie})
	if err != nil || hidden.Items[0].State != "unavailable" || hidden.Items[0].ProductName != "" {
		t.Fatalf("同工程跨站不泄露详情: %+v %v", hidden, err)
	}
	cross, err := f.cart.View(current, &cartdto.CartViewReq{ProjectID: uuid.NewString(), Cookie: deleted.Cookie})
	if err != nil || cross.Items[0].State != "unavailable" || cross.Items[0].ProductName != "" {
		t.Fatalf("跨工程不泄露详情: %+v %v", cross, err)
	}
}

func (f *cartFixture) selectedBundle(t *testing.T, name string, childIDs []string, sku string) (string, string, []*productdto.BundleItemResp) {
	t.Helper()
	ctx := t.Context()
	price := 30.0
	p, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: name, ProductType: "bundle", DefaultPrice: &price})
	if err != nil {
		t.Fatal(err)
	}
	current, err := f.products.Get(ctx, &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if err != nil || len(current.Variants) != 1 {
		t.Fatalf("默认规格: %+v %v", current, err)
	}
	code := "BUNDLE-" + name
	enabled := true
	v, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: current.Variants[0].ID, SKUCode: &code, Enabled: &enabled, SKULines: []productdto.SKULineReq{{SKUCode: sku, Qty: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	var components []productdto.BundleItemReq
	for _, id := range childIDs {
		components = append(components, productdto.BundleItemReq{ItemProductID: id, MinQty: 1, DefaultQty: 1})
	}
	if err = f.products.SaveBundleItems(ctx, &productdto.SaveBundleReq{ProjectID: f.projectID, ProductID: p.ID, Items: components}); err != nil {
		t.Fatal(err)
	}
	if err = f.products.UpdateStatus(ctx, &productdto.ProductStatusReq{ProjectID: f.projectID, ID: p.ID, Status: "published"}); err != nil {
		t.Fatal(err)
	}
	items, err := f.products.BundleItems(ctx, f.projectID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p.ID, v.ID, items
}

func TestCartSharedSKUAndVariantLimitsApplyAcrossSelectionsPG(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	child, cv := f.addProduct(t, "共享库存", 10, 5)
	parent, pv, items := f.selectedBundle(t, "父规格限量", []string{child}, "SKU-共享库存")
	cap := 1
	if _, err := f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: pv, StockLimit: &cap}); err != nil {
		t.Fatal(err)
	}
	first := []productcontract.PurchaseSelectionReq{{ItemID: items[0].ID, VariantID: cv, Quantity: 1}}
	second := []productcontract.PurchaseSelectionReq{{ItemID: items[0].ID, VariantID: cv, Quantity: 2}}
	one, err := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: pv, Quantity: 1, Selections: first})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: pv, Quantity: 1, Selections: second, Cookie: one.Cookie}); err == nil || err.Error() != cartenums.ErrOutOfStock {
		t.Fatalf("同父规格不同配置不能绕过合计限量1: %v", err)
	}
	if _, err = f.products.UpdateVariant(ctx, &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: pv, ClearStockLimit: true}); err != nil {
		t.Fatal(err)
	}
	two, err := f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: pv, Quantity: 1, Selections: second, Cookie: one.Cookie})
	if err != nil || len(two.Items) != 2 || two.Items[0].LineID == two.Items[1].LineID {
		t.Fatalf("不同配置应保持独立: %+v %v", two, err)
	}
	// 第二套餐每套2件，两个套餐的需求应和第一行合并到同一SKU，不可逐行都声称还有5件。
	quantity := 3
	if _, err = f.cart.SetQuantity(ctx, &cartdto.CartSetQuantityReq{ProjectID: f.projectID, LineID: two.Items[0].LineID, Quantity: &quantity, Cookie: two.Cookie}); err != nil {
		t.Fatal(err)
	} // 3+2=5
	if _, err = f.cart.Add(ctx, &cartdto.CartAddReq{ProjectID: f.projectID, VariantID: cv, Quantity: 1, Cookie: two.Cookie}); err != nil {
		t.Fatal(err)
	} // 1+2+1=4
	quantity = 4
	if _, err = f.cart.SetQuantity(ctx, &cartdto.CartSetQuantityReq{ProjectID: f.projectID, LineID: two.Items[0].LineID, Quantity: &quantity, Cookie: two.Cookie}); err == nil || err.Error() != cartenums.ErrOutOfStock {
		t.Fatalf("共享SKU合计6超过5必须失败: %v", err)
	}
	siteID := f.publishCartProducts(t, "cart-bundle.example.test", parent)
	// 显式纳入已发布套餐的组件无需单独Presentation，仍须是同工程已上架且启用的真实规格。
	if _, err = f.products.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: f.projectID, SiteID: siteID, PublishedOnly: true}, []productcontract.PurchaseLineReq{{VariantID: pv, Quantity: 1, Selections: first}}); err != nil {
		t.Fatalf("组件不应被强制独立发布: %v", err)
	}
}

func TestUntrackedInventoryCheckoutPreservesUnknownQuantityPG(t *testing.T) {
	f := newCartFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	product, variant := f.addProduct(t, "未知可售数量", 10, 0)
	if _, err := f.inventory.EnsureStock(ctx, &inventorydto.EnsureStockReq{ProjectID: f.projectID, ProductID: product, VariantID: variant, WarehouseID: f.warehouse, SKUCode: "SKU-未知可售数量"}); err != nil {
		t.Fatal(err)
	}
	snap := f.addToCart(t, variant, 2, "")
	if snap.Items[0].Available != nil || snap.Items[0].AvailabilityKnown {
		t.Fatal("未跟踪数量不能宣称真实0或无限数值")
	}
	req := f.checkoutReq(snap.Cookie)
	if _, err := f.cart.Checkout(ctx, req); err == nil {
		t.Fatal("未跟踪库存不能默认虚构预占成交")
	}
	settings, err := f.orders.GetOrderSettings(ctx, f.projectID)
	if err != nil {
		t.Fatal(err)
	}
	settings.AllowUnreservedOrder = true
	if err = f.orders.SaveOrderSettings(ctx, f.projectID, settings, "1", "测试"); err != nil {
		t.Fatal(err)
	}
	created, err := f.cart.Checkout(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.OrderID})
	if err != nil || detail.Head.ReserveStatus != "failed" || detail.Head.FulfillError == "" {
		t.Fatalf("显式模式应保存待补占订单: %+v %v", detail, err)
	}
	stock, err := f.inventory.GetStock(ctx, &inventorydto.GetStockReq{ProjectID: f.projectID, VariantID: variant, WarehouseID: f.warehouse})
	if err != nil || stock.TrackQuantity || stock.Quantity != 0 || stock.ReservedQuantity != 0 {
		t.Fatalf("未跟踪库存沿原业务成交，不虚构数量预占: %+v %v", stock, err)
	}
	if _, err = f.orders.CancelOrder(ctx, &orderdto.CancelOrderReq{ProjectID: f.projectID, OrderID: created.OrderID, Reason: "未知库存取消"}); err != nil {
		t.Fatal(err)
	}
}
