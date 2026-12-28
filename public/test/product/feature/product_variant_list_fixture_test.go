package feature

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"

	inventoryenums "go_wp/internal/module/inventory/enums"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataservice "go_wp/internal/module/masterdata/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"

	"go_wp/public/test/support"
)

type variantListFixture struct {
	inventory *inventoryservice.Service
	products  *productservice.Service
	db        *gorm.DB
	projects  *projectservice.Service
	projectID string
	warehouse *inventorydto.WarehouseResp
}

func newVariantListFixture(t *testing.T) *variantListFixture {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}

	// 夹具按「工程唯一」组织：ApplySchema 顺带清掉 defaults.sql 播的默认站点。
	support.ApplySchema(t, db)
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "变体清单测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	inv := inventoryservice.NewService(db, projects, "", nil)
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), nil)
	products.Link(productservice.ProductLinkDeps{Inventory: inv})
	inv.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: products})
	wh, err := inv.CreateWarehouse(context.Background(), &inventorydto.CreateWarehouseReq{
		ProjectID: project.ID, Code: "SZ", Name: "苏州仓",
	})
	if err != nil {
		t.Fatalf("建仓失败: %v", err)
	}
	return &variantListFixture{
		inventory: inv, products: products, db: db,
		projects: projects, projectID: project.ID, warehouse: wh,
	}
}

func (f *variantListFixture) mkAttr(t *testing.T, name, key string, valueKeys []string) *productdto.AttributeResp {
	t.Helper()
	values := make([]productdto.AttributeValueReq, 0, len(valueKeys))
	for _, k := range valueKeys {
		values = append(values, productdto.AttributeValueReq{Label: strings.ToUpper(k), Key: k})
	}
	attr, err := f.products.CreateAttribute(context.Background(), &productdto.CreateAttributeReq{
		ProjectID: f.projectID, Name: name, Key: key, Values: values,
	})
	if err != nil {
		t.Fatalf("创建属性组 %s 失败: %v", name, err)
	}
	return attr
}

func (f *variantListFixture) mkProduct(t *testing.T, name, slug string, attributeIDs []string) *productdto.ProductResp {
	t.Helper()
	res, err := f.products.Create(context.Background(), &productdto.CreateReq{
		ProjectID: f.projectID, Name: name, Slug: slug, AttributeIDs: attributeIDs,
	})
	if err != nil {
		t.Fatalf("创建商品 %s 失败: %v", name, err)
	}
	return res
}

func (f *variantListFixture) variantsOf(t *testing.T, productID string) []*productdto.VariantResp {
	t.Helper()
	detail, err := f.products.Get(context.Background(), &productdto.GetReq{ProjectID: f.projectID, ID: productID})
	if err != nil {
		t.Fatalf("读商品失败: %v", err)
	}
	return detail.Variants
}

func (f *variantListFixture) addStock(t *testing.T, v *productdto.VariantResp, qty int) {
	t.Helper()
	_, err := f.inventory.ChangeStock(context.Background(), &inventorydto.ChangeStockReq{
		ProjectID: f.projectID, WarehouseID: f.warehouse.ID,
		Direction: inventoryenums.DirectionIn, ReasonCode: "purchase_in", OperatorID: "tester",
		Lines: []inventorydto.StockChangeLineReq{{
			WarehouseID: f.warehouse.ID, ProductID: v.ProductID,
			VariantID: v.ID, SKUCode: v.SKUCode, Quantity: qty,
		}},
	})
	if err != nil {
		t.Fatalf("入库 %d 件失败: %v", qty, err)
	}
}

func (f *variantListFixture) save(t *testing.T, productID string, rows []productdto.VariantWriteRowReq) *productdto.SaveVariantListResp {
	t.Helper()
	res, err := f.products.SaveVariantList(context.Background(), &productdto.SaveVariantListReq{
		ProductID: productID, ProjectID: f.projectID, WarehouseID: f.warehouse.ID,
		OperatorID: "tester", Rows: rows,
	})
	if err != nil {
		t.Fatalf("保存变体清单失败: %v", err)
	}
	return res
}

func (f *variantListFixture) saveErr(t *testing.T, productID string, rows []productdto.VariantWriteRowReq) string {
	t.Helper()
	_, err := f.products.SaveVariantList(context.Background(), &productdto.SaveVariantListReq{
		ProductID: productID, ProjectID: f.projectID, WarehouseID: f.warehouse.ID,
		OperatorID: "tester", Rows: rows,
	})
	if err == nil {
		t.Fatalf("期望被拒，实际保存成功")
	}
	return err.Error()
}

func optionKeyOf(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	m := map[string]string{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("组合解析失败: %v（%s）", err, string(raw))
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+m[k])
	}
	return strings.Join(parts, "&")
}

func variantByOption(t *testing.T, f *variantListFixture, productID string, raw json.RawMessage) *productdto.VariantResp {
	t.Helper()
	want := optionKeyOf(t, raw)
	for _, v := range f.variantsOf(t, productID) {
		if optionKeyOf(t, v.OptionValues) == want {
			return v
		}
	}
	t.Fatalf("商品 %s 里没有组合 %s 的变体", productID, want)
	return nil
}

func postJSON(t *testing.T, engine *web.Router, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("序列化请求体失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func afterProductSnapshot(t *testing.T, db *gorm.DB, table string, inject func() error) *bool {
	t.Helper()
	fired := false
	name := "test:product_snapshot_interleave"
	if err := db.Callback().Query().After("gorm:after_query").Register(name, func(tx *gorm.DB) {
		if fired || tx.Statement.Table != table || tx.Error != nil {
			return
		}
		fired = true
		if err := inject(); err != nil {
			tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Query().Remove(name) })
	return &fired
}

type capturedProductChanges struct {
	masterdatacontract.MasterDataService
	inputs []*masterdatacontract.ChangeInput
}

func (p *capturedProductChanges) RecordChangesTx(_ context.Context, _ *gorm.DB, inputs []*masterdatacontract.ChangeInput) error {
	p.inputs = append(p.inputs, inputs...)
	return nil
}

// seedSkuCostRow 在测试工程里确保一个可售仓与一条带成本的跟踪库存行，
// 并补一条启用的 SKU 主档，供上架校验与定价工具读取。
func seedSkuCostRow(t *testing.T, db *gorm.DB, projectID, sku string, cost float64) {
	t.Helper()
	if err := db.Exec(`INSERT INTO inventory_skus (project_id, sku_code, name, status) VALUES (?, ?, ?, 'active')
		ON CONFLICT (project_id, sku_code) DO UPDATE SET status = 'active'`, projectID, sku, sku).Error; err != nil {
		t.Fatalf("补 SKU 主档失败: %v", err)
	}
	var warehouseID string
	if err := db.Raw(`SELECT id FROM inventory_warehouses WHERE project_id = ? ORDER BY is_default DESC, sort ASC LIMIT 1`, projectID).Scan(&warehouseID).Error; err != nil {
		t.Fatalf("读仓库失败: %v", err)
	}
	if warehouseID == "" {
		if err := db.Raw(`INSERT INTO inventory_warehouses (project_id, code, name, status, is_default, sellable)
			VALUES (?, 'WH', '测试仓', 'active', true, true) RETURNING id`, projectID).Scan(&warehouseID).Error; err != nil {
			t.Fatalf("建测试仓失败: %v", err)
		}
	}
	if err := db.Exec(`INSERT INTO inventory_stocks (project_id, warehouse_id, sku_code, quantity, reserved_quantity, track_quantity, cost_price)
		VALUES (?, ?, ?, 1, 0, true, ?)
		ON CONFLICT (warehouse_id, sku_code) DO UPDATE SET cost_price = EXCLUDED.cost_price, track_quantity = true`,
		projectID, warehouseID, sku, cost).Error; err != nil {
		t.Fatalf("写库存成本行失败: %v", err)
	}
}

func TestVariantListCompositionAndPricingGuard(t *testing.T) {
	f := newVariantListFixture(t)
	attr := f.mkAttr(t, "规格", "size", []string{"s", "m"})
	p := f.mkProduct(t, "规格商品", "sized", []string{attr.ID})
	rows := []productdto.VariantWriteRowReq{
		{SKUCode: "SIZE-S", OptionValues: json.RawMessage(`{"size":"s"}`)},
		{SKUCode: "SIZE-M", OptionValues: json.RawMessage(`{"size":"m"}`)},
	}
	f.save(t, p.ID, rows)
	items := f.variantsOf(t, p.ID)
	if len(items) != 2 {
		t.Fatalf("条数 %d", len(items))
	}
	for _, v := range items {
		if len(v.SKULines) != 1 || v.SKULines[0].SKUCode != v.SKUCode || v.SKULines[0].Qty != 1 {
			t.Fatalf("构成不一致: %+v", v)
		}
	}
	ctx := context.Background()
	if err := f.products.BulkUpdateVariantPrices(ctx, &productdto.BulkVariantPriceReq{ProductID: p.ID, ProjectID: f.projectID, VariantIDs: []string{items[1].ID}, Price: 50}); err != nil {
		t.Fatal(err)
	}
	_, err := f.products.SaveVariantList(ctx, &productdto.SaveVariantListReq{ProductID: p.ID, ProjectID: f.projectID, Rows: []productdto.VariantWriteRowReq{{VariantID: items[0].ID, SKUCode: items[0].SKUCode}}})
	if err == nil || web.ErrorStatus(err) != 409 || len(f.variantsOf(t, p.ID)) != 2 {
		t.Fatalf("应拒绝删除已调价变体: %v", err)
	}
}

func TestVariantPreviewModesAndSave(t *testing.T) {
	f := newVariantListFixture(t)
	attr := f.mkAttr(t, "规格", "size", []string{"s", "m"})
	p := f.mkProduct(t, "规格商品", "sized", []string{attr.ID})
	req := &productdto.PreviewVariantReq{ProjectID: f.projectID, ProductID: p.ID}
	preview := func(mode string, added, skipped int, removed ...int) *productdto.PreviewVariantResp {
		t.Helper()
		req.Mode = mode
		plan, err := f.products.PreviewVariantCombinations(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if plan.ProductID != p.ID || plan.Mode != mode || plan.Total != 2 || plan.Skipped != skipped || len(plan.Rows) != added || !slices.Equal(plan.RemoveIndices, removed) {
			t.Fatalf("预览结果不符 %s: %+v", mode, plan)
		}
		return plan
	}
	before := f.variantsOf(t, p.ID)
	first := preview("reset", 2, 0)
	req.OptionValues = []string{string(first.Rows[0].OptionValues), `{"size":"obsolete"}`}
	req.SKUCodes = []string{first.Rows[1].SKUCode, "CUSTOM"}
	for _, plan := range []*productdto.PreviewVariantResp{preview("append", 1, 1), preview("sync", 1, 1, 1)} {
		if plan.Rows[0].SKUCode == req.SKUCodes[0] || !bytes.Equal(plan.Rows[0].OptionValues, first.Rows[1].OptionValues) {
			t.Fatalf("未避开已编辑 SKU 或补错组合: %+v", plan)
		}
	}
	preview("reset", 2, 0, 0, 1)
	if got := f.variantsOf(t, p.ID); !slices.EqualFunc(before, got, func(a, b *productdto.VariantResp) bool {
		return a.ID == b.ID && a.SKUCode == b.SKUCode && bytes.Equal(a.OptionValues, b.OptionValues)
	}) {
		t.Fatalf("预览写入变体: %+v", got)
	}
	save := func(plan *productdto.PreviewVariantResp) {
		t.Helper()
		var rows []productdto.VariantWriteRowReq
		for _, r := range plan.Rows {
			row := productdto.VariantWriteRowReq{VariantID: r.VariantID, SKUCode: r.SKUCode, OptionValues: r.OptionValues}
			if r.VariantID == "" {
				price := 31.5
				row.Price = &price
			}
			rows = append(rows, row)
		}
		f.save(t, p.ID, rows)
		if got := f.variantsOf(t, p.ID); len(got) != 2 {
			t.Fatalf("保存后读取变体数 %d", len(got))
		}
	}
	save(first)
	req.SKUCodes = nil
	req.OptionValues = nil
	preview("append", 0, 2)
	original := f.variantsOf(t, p.ID)
	f.addStock(t, original[0], 2)
	for _, mode := range []string{"sync", "reset"} {
		plan := preview(mode, 2, 0)
		for _, r := range plan.Rows {
			old := variantByOption(t, f, p.ID, r.OptionValues)
			if r.VariantID != old.ID || r.SKUCode != old.SKUCode {
				t.Fatalf("%s 未复用已有变体 %+v", mode, r)
			}
		}
		save(plan)
		for _, v := range original {
			got := variantByOption(t, f, p.ID, v.OptionValues)
			if got.ID != v.ID || got.Price != 31.5 || got.SKUCode != v.SKUCode {
				t.Fatalf("%s 丢失变体身份或原价 %+v", mode, got)
			}
		}
	}
	for _, raw := range []string{"", "null", "[]", `{"size":null}`, `{"size":3}`} {
		req.OptionValues = []string{raw}
		req.SKUCodes = []string{"CUSTOM"}
		if _, err := f.products.PreviewVariantCombinations(context.Background(), req); err == nil {
			t.Fatalf("非法行未拒绝 %q", raw)
		}
	}
}

func TestSynthesizeVariantsReadsRequestedSKUs(t *testing.T) {
	f := newVariantListFixture(t)
	p := f.mkProduct(t, "多规格", "many-options", nil)
	// 被选中的第 501 项不会出现在目录首屏。
	rows := make([]map[string]any, 501)
	for i := range rows {
		rows[i] = map[string]any{"project_id": f.projectID, "sku_code": fmt.Sprintf("SKU%03d", i), "name": "示例", "spec_value": fmt.Sprintf("颜色%d", i)}
	}
	if err := f.db.Table("inventory_skus").CreateInBatches(rows, 100).Error; err != nil {
		t.Fatal(err)
	}
	req := &productdto.SynthesizeVariantsReq{ProjectID: f.projectID, ProductID: p.ID, AttributeName: "颜色", SKUCodes: []string{"sku500"}}
	before := f.variantsOf(t, p.ID)
	t.Run("读取失败不写入", func(t *testing.T) {
		const name = "test:fail_read_variant_skus"
		failure := errors.New("读取规格失败")
		callbacks := f.db.Callback().Query()
		if err := callbacks.Before("gorm:query").Register(name, func(tx *gorm.DB) {
			if tx.Statement.Table == "inventory_skus" {
				tx.AddError(failure)
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := callbacks.Remove(name); err != nil {
				t.Error(err)
			}
		})
		if _, err := f.products.SynthesizeVariantsFromSKUs(t.Context(), req); !errors.Is(err, failure) {
			t.Fatalf("目录读取失败未返回原错 %v", err)
		}
	})
	if got := f.variantsOf(t, p.ID); !slices.EqualFunc(before, got, func(a, b *productdto.VariantResp) bool { return a.ID == b.ID && a.Enabled == b.Enabled }) {
		t.Fatal("读取失败后变体被写入或停用")
	}
	res, err := f.products.SynthesizeVariantsFromSKUs(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 || variantByOption(t, f, p.ID, json.RawMessage(`{"颜色":"颜色500"}`)).SKUCode != "SKU500" {
		t.Fatalf("目录首屏以外的规格未被合成 %+v", res)
	}
}
