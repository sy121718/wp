package feature

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryservice "go_wp/internal/module/inventory/service"
	productdto "go_wp/internal/module/product/dto"
	producthttp "go_wp/internal/module/product/http"
	productservice "go_wp/internal/module/product/service"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func restoreDefaultProductAdminPort() {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, _ string, _ string) bool { return true },
	})
}

func init() {
	restoreDefaultProductAdminPort()
}

func grantProductPerms(engine *web.Router) {

}

func newVariantPageEngine(t *testing.T) (*web.Router, *attrFixture) {
	t.Helper()
	f := newAttrFixture(t)
	if f == nil {
		return nil, nil
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(attrTemplateRoot(), true))
	pageview.InstallOnRouter(engine)
	grantProductPerms(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	handle := producthttp.NewProductHandle(producthttp.ProductHandleDeps{Service: f.svc, Reader: f.svc})
	pages := engine.Group("").Scene("product")
	pages.GET("/admin/products", handle.ProductsPage)
	pages.GET("/admin/products/detail", handle.ProductDetailPage)
	pages.GET("/admin/products/edit", handle.ProductEditPage)
	pages.GET("/admin/products/variants/edit", handle.VariantForm).Fragment("admin/product/drawers/variant_edit.html")
	pages.GET("/admin/products/variants/bind", handle.VariantForm).Fragment("admin/product/drawers/variant_bind.html")
	pages.GET("/admin/products/variants/import", handle.VariantImportForm).Fragment("admin/product/drawers/variant_import.html")
	if err := engine.Group("/admin/products").BindViews(); err != nil {
		t.Fatal(err)
	}
	return engine, f
}

func getProductsPage(engine *web.Router, projectID string) string {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/products?project="+projectID, nil)
	engine.ServeHTTP(rec, req)
	return rec.Body.String()
}

func editLocation(projectID, productID string) string {
	return "/admin/products/edit?project=" + projectID + "&amp;product=" + productID
}

func getProductEditPage(engine *web.Router, projectID, productID string) string {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/products/edit?project="+projectID+"&product="+productID, nil)
	engine.ServeHTTP(rec, req)
	return rec.Body.String()
}

func assertEditRedirect(t *testing.T, loc, projectID, productID string) {
	t.Helper()
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("Location 无法解析：%v（%s）", err, loc)
	}
	if u.Path != "/admin/products/edit" {
		t.Fatalf("商品级写操作应回编辑页，实际 Location=%q", loc)
	}
	if u.Query().Get("project") != projectID || u.Query().Get("product") != productID {
		t.Fatalf("回跳应带该工程与该商品，实际 Location=%q", loc)
	}
}

func getProductDetailPage(engine *web.Router, projectID, productID string) string {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/products/detail?project="+projectID+"&product="+productID, nil)
	engine.ServeHTTP(rec, req)
	return rec.Body.String()
}

func TestProductsPageRendersVariantGeneratePanel(t *testing.T) {
	engine, f := newVariantPageEngine(t)
	if engine == nil {
		return
	}
	color := mkVariationAttr(t, f, "颜色", "color", []string{"red", "blue"})
	product := mkVariationProduct(t, f, "面板商品", "panel-product", []string{color.ID}, nil)

	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == http.MethodPost && (path == "/api/product/variant/preview" || path == "/api/product/variant/save")
	}})
	t.Cleanup(restoreDefaultProductAdminPort)
	body := getWholePage(t, engine, "/admin/products/edit?project="+f.projectID+"&product="+product.ID)
	for _, want := range []string{"按属性生成变体", "属性与变体", "参与变体", "data-variant-gen-dialog"} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q", want)
		}
	}
	checked := map[string]bool{}
	generate, save := false, false
	for node := range productDOM(t, body).Descendants() {
		a := productAttrs(node)
		if _, ok := a["data-generate-selected"]; ok && node.Data == "button" && a["type"] == "button" {
			generate = true
		}
		if node.Data == "input" && a["type"] == "checkbox" && a["data-attr-val"] == color.ID {
			_, selected := a["checked"]
			checked[a["value"]] = selected
		}
		if node.Data == "form" && a["action"] == "/api/product/variant/save" {
			save = true
		}
		if node.Data == "form" && a["action"] == "/api/product/variant/create" {
			t.Fatalf("预览和保存权限不应输出新建表单 %s", a["action"])
		}
	}
	if !save {
		t.Fatal("缺少清单保存表单")
	}
	if !generate || len(checked) != 2 || !checked[color.Values[0].ID] || !checked[color.Values[1].ID] {
		t.Fatalf("生成按钮或已选颜色不完整，按钮=%t，勾选=%v", generate, checked)
	}
}

func TestVariantGenerateSelectionsCreateCombinations(t *testing.T) {
	engine, f := newVariantPageEngine(t)
	if engine == nil {
		return
	}
	attr := mkVariationAttr(t, f, "颜色", "color", []string{"red", "blue"})
	product := mkVariationProduct(t, f, "流程商品", "flow-product", []string{attr.ID}, nil)

	if _, err := f.svc.GenerateVariants(t.Context(), &productdto.GenerateVariantsReq{
		ProjectID: f.projectID, ProductID: product.ID,
		Selections: []productdto.VariantSelectionReq{{
			AttributeID: attr.ID, ValueIDs: []string{attr.Values[0].ID, attr.Values[1].ID},
		}},
	}); err != nil {
		t.Fatalf("按勾选生成变体失败: %v", err)
	}
	detail, err := f.svc.Get(t.Context(), &productdto.GetReq{ProjectID: f.projectID, ID: product.ID})
	if err != nil {
		t.Fatalf("读商品失败: %v", err)
	}
	if detail.VariantCount != 2 {
		t.Fatalf("勾选两个值应生成 2 个组合，实际 %d", detail.VariantCount)
	}
	detailBody := getProductDetailPage(engine, f.projectID, product.ID)
	display := productDisplayData(t, detailBody)
	if len(display.Attributes) != 1 || display.Attributes[0].ID != attr.ID || display.Attributes[0].Name != "颜色" || len(display.Variants) != 0 {
		t.Fatalf("页面应交付属性，避免向数据岛重复传入整份变体数据：%+v", display)
	}
	labels := map[string]string{}
	for _, value := range display.Attributes[0].Values {
		labels[value.Key] = value.Label
	}
	if labels["red"] != "RED" || labels["blue"] != "BLUE" {
		t.Fatalf("属性值标签被丢失：%v", labels)
	}
	seen := map[string]bool{}
	ids := map[string]bool{}
	for n := range productDOM(t, detailBody).Descendants() {
		if n.Data != "span" {
			continue
		}
		attrs := productAttrs(n)
		id := attrs["data-product-spec"]
		if id == "" {
			continue
		}
		if ids[id] {
			t.Fatalf("重复变体 %s", id)
		}
		ids[id] = true
		var values map[string]string
		if err := json.Unmarshal([]byte(attrs["data-option-values"]), &values); err != nil {
			t.Fatal(err)
		}
		seen[values["color"]] = true
	}
	for _, variant := range detail.Variants {
		if !ids[variant.ID] {
			t.Fatalf("缺少变体 %s", variant.ID)
		}
	}
	if len(seen) != 2 || !seen["red"] || !seen["blue"] {
		t.Fatalf("页面变体组合不完整：%v", seen)
	}
}

func TestVariantGenerateEmptySelectionsExpandsAll(t *testing.T) {
	_, f := newVariantPageEngine(t)
	if f == nil {
		return
	}
	attr := mkVariationAttr(t, f, "尺寸", "size", []string{"s", "m"})
	product := mkVariationProduct(t, f, "全部生成商品", "all-mode", []string{attr.ID}, nil)

	if _, err := f.svc.GenerateVariants(t.Context(), &productdto.GenerateVariantsReq{
		ProjectID: f.projectID, ProductID: product.ID,
	}); err != nil {
		t.Fatalf("空选择生成失败: %v", err)
	}
	got, err := f.svc.Get(t.Context(), &productdto.GetReq{ProjectID: f.projectID, ID: product.ID})
	if err != nil {
		t.Fatalf("读商品失败: %v", err)
	}
	if got.VariantCount != 2 {
		t.Fatalf("全部启用值应生成 2 个组合，实际 %d", got.VariantCount)
	}
}

func TestProductEditVariantsUseJSONWriteBase(t *testing.T) {
	engine, f := newVariantPageEngine(t)
	if engine == nil {
		return
	}
	attr := mkVariationAttr(t, f, "颜色", "color", []string{"red"})
	product := mkVariationProduct(t, f, "基座商品", "base-product", []string{attr.ID}, nil)

	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == http.MethodPost && (path == "/api/product/variant/save" || path == "/api/product/variant/create")
	}})
	t.Cleanup(restoreDefaultProductAdminPort)
	body := getWholePage(t, engine, "/admin/products/edit?project="+f.projectID+"&product="+product.ID)
	var save, create, preview bool
	for node := range productDOM(t, body).Descendants() {
		a := productAttrs(node)
		if node.Data == "section" && a["id"] == "pd-variants" {
			preview = a["data-preview-url"] == "" && a["data-project"] == f.projectID && a["data-product"] == product.ID
		}
		if node.Data != "form" || a["method"] != "post" {
			continue
		}
		switch a["action"] {
		case "/api/product/variant/save":
			_, write := a["data-write"]
			_, reload := a["data-write-reload"]
			save = write && reload && a["id"] == "product-variants-form" && a["data-write-builder"] == "product-variant-rows"
		case "/api/product/variant/create":
			create = a["id"] == "variant-create-form"
		}
	}
	if !save || !create || !preview {
		t.Fatalf("变体声明异常，保存=%t，新建=%t，已隐藏预览=%t", save, create, preview)
	}
	if strings.Contains(body, "data-generate-selected") {
		t.Fatal("未授权生成时不应展示生成按钮")
	}
	for _, bad := range []string{
		`action="/admin/products/variant/save"`,
		`action="/admin/products/variant/create"`,
		`action="/admin/products/variant/generate"`,
		`data-preview-url="/admin/products/variant/preview"`,
		`name="rows"`,
	} {
		if strings.Contains(body, bad) {
			t.Fatalf("变体区不应再出现旧提交形态 %q", bad)
		}
	}
}

func productDisplayData(t *testing.T, body string) *productdto.ProductResp {
	t.Helper()
	const opening = `<script type="application/json" id="product-display-data">`
	_, rest, found := strings.Cut(body, opening)
	if !found {
		t.Fatal("商品页面缺少显示数据")
	}
	raw, _, closed := strings.Cut(rest, "</script>")
	if !closed {
		t.Fatal("商品显示数据没有闭合")
	}
	var result productdto.ProductResp
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("商品显示数据不是原始 JSON：%v", err)
	}
	return &result
}

type variantCatalogProbe struct {
	inventorycontract.ProductStockPort
	calls int
	err   error
}

func (p *variantCatalogProbe) SKUCatalogEntries(context.Context, string) ([]*inventorycontract.SKUCatalogEntry, error) {
	p.calls++
	if p.err != nil {
		return nil, p.err
	}
	return []*inventorycontract.SKUCatalogEntry{{SKUCode: "ONLY-IN-CATALOG", Name: "<库存>", SpecValue: "红", Available: 5}}, nil
}

func TestProductEditVariantDrawers(t *testing.T) {
	engine, f := newVariantPageEngine(t)
	if engine == nil {
		return
	}
	attr := mkVariationAttr(t, f, "颜色", "color", []string{"red", "blue"})
	p := mkVariationProduct(t, f, "远程变体", "remote-product", []string{attr.ID}, nil)
	if _, err := f.svc.GenerateVariants(t.Context(), &productdto.GenerateVariantsReq{ProjectID: f.projectID, ProductID: p.ID}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Get(t.Context(), &productdto.GetReq{ProjectID: f.projectID, ID: p.ID})
	if err != nil || len(got.Variants) != 2 {
		t.Fatalf("读取变体失败 %v", err)
	}
	composite := got.Variants[1].ID
	if _, err = f.svc.UpdateVariant(t.Context(), &productdto.UpdateVariantReq{ProjectID: f.projectID, ID: composite, SKULines: []productdto.SKULineReq{{SKUCode: "GROUP-A", Qty: 2}, {SKUCode: "GROUP-B", Qty: 3}}}); err != nil {
		t.Fatal(err)
	}
	probe := &variantCatalogProbe{ProductStockPort: inventoryservice.NewService(f.db, f.projects, "", nil)}
	f.svc.Link(productservice.ProductLinkDeps{Inventory: probe})
	const base = "/admin/products/variants/"
	query := "?project=" + f.projectID + "&product=" + p.ID
	id := got.Variants[0].ID
	getWholePage(t, engine, "/admin/products/edit"+query)
	combo, err := f.svc.VariantForm(t.Context(), f.projectID, p.ID, composite)
	if err != nil || !combo.Variant.StockBinding.Composite || probe.calls != 0 {
		t.Fatalf("首屏和组合扣减不能加载目录，调用 %d 次，错误 %v", probe.calls, err)
	}
	for _, test := range []struct{ name, extra, form, field string }{
		{"edit", "&id=" + id, "variant-edit-form-" + id, "skuCode"},
		{"bind", "&id=" + id, "variant-bind-form-" + id, "stockLimit"},
		{"import", "", "variant-synth-form", "attributeName"},
	} {
		calls := probe.calls
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, base+test.name+query+test.extra, nil))
		body := rec.Body.String()
		if test.name == "bind" || test.name == "import" {
			want, forbidden := "warehouseSku", "skuCodes"
			if test.name == "import" {
				want, forbidden = forbidden, want
			}
			if !strings.Contains(body, `name="`+want+`"`) || strings.Contains(body, `name="`+forbidden+`"`) || !strings.Contains(body, `aria-label="ONLY-IN-CATALOG"`) {
				t.Fatalf("%s 目录选项应只使用 %s 并读出 SKU，状态 %d", test.name, want, rec.Code)
			}
		}
		if test.name != "import" && !strings.Contains(body, `value="`+got.Variants[0].StockBinding.SKUCode+`"`) {
			t.Fatalf("%s 丢失目录外的原始绑定", test.name)
		}
		if rec.Code != 200 || probe.calls != calls+1 || !strings.Contains(body, `id="`+test.form+`"`) || !strings.Contains(body, `name="`+test.field+`"`) || !strings.Contains(body, "ONLY-IN-CATALOG") || strings.Contains(body, got.Variants[1].ID) || strings.Contains(body, "<库存>") || !strings.Contains(body, "data-write-reload") {
			t.Fatalf("%s 状态 %d 目录读取 %d 次：%s", test.name, rec.Code, probe.calls-calls, clip(body, 700))
		}
	}
	calls := probe.calls
	for _, bad := range []string{"bind" + query, "edit" + query + "&id=bad", "edit?project=" + f.projectID + "&product=" + got.Variants[1].ID + "&id=" + id, "import?project=" + f.projectID + "&product=" + id, "bind?project=" + id + "&product=" + p.ID + "&id=" + id} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, base+bad, nil))
		if rec.Code < 400 || rec.Code >= 500 || probe.calls != calls {
			t.Errorf("非法请求 %s 状态 %d，目录读取 %d 次", bad, rec.Code, probe.calls-calls)
		}
	}
	probe.err = errors.New("internal catalog failure")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, base+"bind"+query+"&id="+id, nil))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), probe.err.Error()) || strings.Contains(rec.Body.String(), "variant-bind-form-") {
		t.Fatalf("目录故障应安全返回错误，实际 %d %s", rec.Code, clip(rec.Body.String(), 500))
	}
}

func TestProductVariantCatalogAvailabilityError(t *testing.T) {
	f := newAttrFixture(t)
	if f == nil {
		return
	}
	seedSkuCostRow(t, f.db, f.projectID, "ERR-SKU", 3.5)
	inv := inventoryservice.NewService(f.db, f.projects, "", nil)
	const hook = "test:product:sku-catalog-availability"
	failure := errors.New("sellable warehouse read failed")
	callbacks := f.db.Callback().Row()
	if err := callbacks.Before("gorm:row").Register(hook, func(q *gorm.DB) {
		if q.Statement.Table == "inventory_warehouses" {
			q.AddError(failure)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := callbacks.Remove(hook); err != nil {
			t.Errorf("清理故障注入失败 %v", err)
		}
	})
	entries, err := inv.SKUCatalogEntries(t.Context(), f.projectID)
	if !errors.Is(err, failure) || len(entries) != 0 {
		t.Fatalf("查询失败不能伪装成可售 0，结果 %v 错误 %v", entries, err)
	}
}
