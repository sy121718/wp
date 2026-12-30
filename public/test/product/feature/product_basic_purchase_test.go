package feature

import (
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	json "go_wp/pkg/jsonx"
)

// 默认未启用阶梯价与套餐时，已投放的普通商品仍应提供数量选择、核价和可读的交易快照。
func TestBasicPurchaseWithoutOptionalFeatures(t *testing.T) {
	f := newOutboxFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	attr := func(key, name, value, label string) string {
		t.Helper()
		row, err := f.products.CreateAttribute(ctx, &productdto.CreateAttributeReq{
			ProjectID: f.projectID, Key: key, Name: name,
			Values: []productdto.AttributeValueReq{{Key: value, Label: label}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	weight := attr("weight", "净重", "v2", "250g")
	grind := attr("grind", "研磨", "v3", "法压研磨")
	price := 118.0
	p, err := f.products.Create(ctx, &productdto.CreateReq{
		ProjectID: f.projectID, Name: "山谷拼配", Slug: "basic-beans", DefaultPrice: &price, AttributeIDs: []string{weight, grind},
	})
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.products.CreateVariant(ctx, &productdto.CreateVariantReq{
		ProjectID: f.projectID, ProductID: p.ID, SKUCode: "BEANS-PRESS", Price: &price,
		OptionValues: json.RawMessage(`{"grind":"v3","weight":"v2"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	status := productenums.StatusPublished
	if _, err = f.products.Update(ctx, &productdto.UpdateReq{ID: p.ID, ProjectID: f.projectID, Status: &status}); err != nil {
		t.Fatal(err)
	}
	req := productdto.PurchaseOptionsReq{ProjectID: f.projectID, SiteID: f.siteID, ProductID: p.ID, VariantID: v.ID}
	if _, err := f.products.PurchaseOptions(ctx, &req); err == nil {
		t.Fatal("仅上架而未实际发布也返回了购买选项")
	}
	f.publishCatalogProduct(t, p.ID, "/products/basic-beans")
	inv := inventoryservice.NewService(f.db, f.projects, "", nil)
	wh, err := inv.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{ProjectID: f.projectID, Code: "WH", Name: "自营仓"})
	if err != nil {
		t.Fatal(err)
	}
	// 按 SKU 建仓时没有 variant_id 线索，仍应与后台按 SKU 计算的可售量一致。
	if _, err := inv.CreateStock(ctx, &inventorydto.CreateStockReq{
		ProjectID: f.projectID, WarehouseID: wh.ID, SKUCode: v.SKUCode, TrackQuantity: true, Quantity: 50,
	}); err != nil {
		t.Fatal(err)
	}
	f.products.Link(productservice.ProductLinkDeps{Inventory: inv, Features: f.projects})
	options, err := f.products.PurchaseOptions(ctx, &req)
	if err != nil || options == nil || options.MinimumQuantity != 1 || options.VariantID != v.ID || len(options.Rules)+len(options.Items) != 0 {
		t.Fatalf("基础购买选项错误：%+v，%v", options, err)
	}
	for _, site := range []string{"", uuid.NewString()} {
		other := req
		other.SiteID = site
		if _, err := f.products.PurchaseOptions(ctx, &other); err == nil {
			t.Fatal("未知站点不应看到购买选项")
		}
	}
	other := req
	other.VariantID = uuid.NewString()
	if _, err := f.products.PurchaseOptions(ctx, &other); err == nil {
		t.Fatal("未知规格不应可选")
	}
	facts, err := f.products.PublicVariants(ctx, &productdto.PublicVariantsReq{
		ProjectID: f.projectID, SiteID: f.siteID, VariantIDs: v.ID,
	})
	if err != nil || len(facts) != 1 || facts[0].Available == nil || *facts[0].Available != 50 {
		t.Fatalf("前台未读到 50 件库存：%+v，%v", facts, err)
	}
	attrQueries := 0
	if err := f.db.Callback().Query().After("gorm:query").Register("test:count_attribute_groups", func(tx *gorm.DB) {
		if tx.Statement.Table == "product_attributes" {
			attrQueries++
		}
	}); err != nil {
		t.Fatal(err)
	}
	const label = "净重 250g · 研磨 法压研磨"
	scope := productcontract.PurchaseScope{ProjectID: f.projectID, SiteID: f.siteID, PublishedOnly: true}
	lines := []productcontract.PurchaseLineReq{{VariantID: v.ID, Quantity: 1}, {VariantID: v.ID, Quantity: 2}}
	quote, err := f.products.QuotePurchaseLines(ctx, scope, lines)
	if err != nil || quote == nil || len(quote.Lines) != 2 || quote.Subtotal != 35400 {
		t.Fatalf("核价错误：%+v，%v", quote, err)
	}
	for _, line := range quote.Lines {
		if !line.PriceValid || line.Variant.VariantLabel != label || line.Variant.OptionValues["grind"] != "v3" {
			t.Fatalf("展示规格与冻结选项不一致：%+v", line.Variant)
		}
	}
	if attrQueries != 1 {
		t.Fatalf("整单属性查询应为一次，实际 %d 次", attrQueries)
	}
	snapshots, err := f.products.VariantSnapshots(ctx, []string{v.ID}, f.projectID)
	if err != nil || len(snapshots) != 1 || snapshots[0].VariantLabel != label {
		t.Fatalf("商品快照规格未解析：%+v，%v", snapshots, err)
	}
}
