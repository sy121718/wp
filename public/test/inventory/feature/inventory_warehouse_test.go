package feature

import (
	"bytes"
	"context"
	"errors"
	mediarender "go_wp/internal/module/media/render"
	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/web"
	"golang.org/x/net/html"
	"gorm.io/gorm"

	fxservice "go_wp/internal/module/fx/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	inventoryservice "go_wp/internal/module/inventory/service"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	purchaseservice "go_wp/internal/module/purchase/service"

	masterdataservice "go_wp/internal/module/masterdata/service"
	"go_wp/internal/templates"
	"go_wp/public/test/support"
)

type invFixture struct {
	inventory *inventoryservice.Service
	purchase  *purchaseservice.Service
	products  *productservice.Service
	db        *gorm.DB
	projects  *projectservice.Service
	projectID string
}

// injectInventoryFeatureWords 把本用例库里的词条灌进 i18n 缓存。
func injectInventoryFeatureWords(t *testing.T, db *gorm.DB) {
	t.Helper()
	var rows []struct {
		ItemKey string `gorm:"column:item_key"`
		Lang    string
		Value   string `gorm:"column:value"`
	}
	if err := db.Table("sys_i18n").Select("item_key", "lang", "item_value AS value").
		Where("status = ?", 1).Scan(&rows).Error; err != nil {
		t.Fatalf("读取词条失败：%v", err)
	}
	words := make(map[string]map[string]string, len(rows))
	for _, r := range rows {
		if words[r.ItemKey] == nil {
			words[r.ItemKey] = map[string]string{}
		}
		words[r.ItemKey][r.Lang] = r.Value
	}
	i18n.InjectForTest(words, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
}

func newInvFixture(t *testing.T) *invFixture {
	t.Helper()
	return newInvFixtureWithDB(t, support.NewMigratedPGTestDB(t))
}

func newInvFixtureWithDB(t *testing.T, db *gorm.DB) *invFixture {
	t.Helper()
	if db == nil {
		return nil
	}

	support.ApplySchema(t, db)
	// 失败区与结果片段只从词库取词：把本用例库里的词条灌进缓存，不读会漂移的全局库。
	injectInventoryFeatureWords(t, db)
	// 本夹具按「一个工程」组织；先清掉 defaults.sql 播种的默认站点（每次 Apply 都会补），
	// 否则两个工程并存，没显式传 projectID 的读取会退化成 ErrProjRequired。
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "库存测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	media := mediaservice.NewService(db, mediarender.Renderer{})
	inv := inventoryservice.NewService(db, projects, "", media)
	products := productservice.NewService(db, projects, masterdataservice.NewService(db, projects), nil)
	products.Link(productservice.ProductLinkDeps{Inventory: inv})
	inv.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: products})

	purchase := purchaseservice.NewService(db, projects, inv, nil)
	purchase.Link(purchaseservice.PurchaseLinkDeps{Media: media,
		FX: fxservice.NewService(fxservice.Deps{DB: db, Projects: projects}),
	})
	return &invFixture{
		inventory: inv, purchase: purchase, products: products, db: db,
		projects: projects, projectID: project.ID,
	}
}

func (f *invFixture) createWarehouse(t *testing.T, code, name string, isDefault bool) *inventorydto.WarehouseResp {
	t.Helper()
	w, err := f.inventory.CreateWarehouse(context.Background(), &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: code, Name: name, IsDefault: isDefault,
	})
	if err != nil {
		t.Fatalf("建仓 %s 失败: %v", code, err)
	}
	return w
}

func (f *invFixture) firstVariant(t *testing.T, productID string) *productdto.VariantResp {
	t.Helper()
	detail, err := f.products.Get(context.Background(), &productdto.GetReq{ID: productID})
	if err != nil {
		t.Fatalf("读商品失败: %v", err)
	}
	if len(detail.Variants) == 0 {
		t.Fatalf("商品 %s 没有任何变体", productID)
	}
	// 阶段 D：商品保存不再建库存行；旧用例默认「变体在默认仓有一行」，
	// 这里在测试夹具里显式补建，保持用例其余断言仍测库存行为本身。
	var defaultWh string
	if err := f.db.Raw("SELECT id FROM inventory_warehouses WHERE project_id = ? AND is_default LIMIT 1",
		f.projectID).Scan(&defaultWh).Error; err == nil && defaultWh != "" {
		v := detail.Variants[0]
		if _, eerr := f.inventory.EnsureStock(context.Background(), &inventorydto.EnsureStockReq{
			ProjectID: f.projectID, ProductID: productID, VariantID: v.ID, SKUCode: v.SKUCode, WarehouseID: defaultWh,
		}); eerr != nil {
			t.Fatalf("补建默认仓库存行失败: %v", eerr)
		}
	}
	return detail.Variants[0]
}

func bareSKU(code, warehouseCode string) string {
	return productservice.StripWarehousePrefix(code, warehouseCode)
}

func (f *invFixture) stockQty(t *testing.T, variantID, warehouseID string) int {
	t.Helper()
	var qty int
	err := f.db.Raw("SELECT quantity FROM inventory_stocks WHERE variant_id = ? AND warehouse_id = ?",
		variantID, warehouseID).Scan(&qty).Error
	if err != nil {
		t.Fatalf("读库存真源失败: %v", err)
	}
	return qty
}

func TestWarehouseCreateAndDefaultFallback(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()

	sz := f.createWarehouse(t, "SZ", "苏州仓", false)
	if !sz.IsDefault {
		t.Fatalf("工程内第一个仓应自动成为默认仓，实际 isDefault=false")
	}

	sh := f.createWarehouse(t, "sh", "上海仓", false)
	if sh.Code != "SH" {
		t.Fatalf("短码应归一为大写，实际 %q", sh.Code)
	}
	if sh.IsDefault {
		t.Fatalf("第二个仓不应自动成为默认仓")
	}

	p, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "Tee", Slug: "tee"})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	v := f.firstVariant(t, p.ID)
	row, err := f.inventory.GetStock(ctx, &inventorydto.GetStockReq{VariantID: v.ID, WarehouseID: sz.ID})
	if err != nil {
		t.Fatalf("默认仓兜底未生成库存记录: %v", err)
	}
	if row.Quantity != 0 {
		t.Fatalf("新生成的库存记录应为 0，实际 %d", row.Quantity)
	}

	yes := true
	if _, err = f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{ID: sh.ID, IsDefault: &yes}); err != nil {
		t.Fatalf("切换默认仓失败: %v", err)
	}
	list, err := f.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("仓库列表失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 个仓库，实际 %d", len(list))
	}
	if !list[0].IsDefault || list[0].ID != sh.ID {
		t.Fatalf("默认仓应排在列表最前且为 SH，实际 %+v", list[0])
	}
	for _, w := range list {
		if w.ID == sz.ID && w.IsDefault {
			t.Fatalf("切换默认仓后 SZ 不应再是默认仓")
		}
	}

	v2, err := f.products.CreateVariant(ctx, &productdto.CreateVariantReq{ProductID: p.ID})
	if err != nil {
		t.Fatalf("新增变体失败: %v", err)
	}
	// 阶段 D：新增变体不再自动建库存行；用例改为显式在新默认仓建行，验证按仓独立。
	if _, err = f.inventory.EnsureStock(ctx, &inventorydto.EnsureStockReq{
		ProjectID: f.projectID, ProductID: p.ID, VariantID: v2.ID, SKUCode: v2.SKUCode, WarehouseID: sh.ID,
	}); err != nil {
		t.Fatalf("在新默认仓建库存行失败: %v", err)
	}
	if _, err = f.inventory.GetStock(ctx, &inventorydto.GetStockReq{VariantID: v2.ID, WarehouseID: sh.ID}); err != nil {
		t.Fatalf("SH 应有新增变体的库存行: %v", err)
	}
	if _, err = f.inventory.GetStock(ctx, &inventorydto.GetStockReq{VariantID: v2.ID, WarehouseID: sz.ID}); err == nil {
		t.Fatalf("SZ 不应有新增变体的库存记录")
	}

	if err = f.inventory.DeleteWarehouse(ctx, &inventorydto.DeleteWarehouseReq{ID: sh.ID}); err == nil ||
		err.Error() != inventoryenums.ErrWarehouseIsDefault {
		t.Fatalf("删除默认仓应返回 ErrWhIsDefault，实际 %v", err)
	}
	disabled := inventoryenums.StatusDisabled
	if _, err = f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{ID: sh.ID, Status: &disabled}); err == nil ||
		err.Error() != inventoryenums.ErrWarehouseIsDefault {
		t.Fatalf("停用默认仓应返回 ErrWhIsDefault，实际 %v", err)
	}
	no := false
	if _, err = f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{ID: sh.ID, IsDefault: &no}); err == nil ||
		err.Error() != inventoryenums.ErrWarehouseIsDefault {
		t.Fatalf("取消默认标记应返回 ErrWhIsDefault，实际 %v", err)
	}

	if err = f.inventory.DeleteWarehouse(ctx, &inventorydto.DeleteWarehouseReq{ID: sz.ID}); err != nil {
		t.Fatalf("删除非默认仓失败: %v", err)
	}

	if _, err = f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: "sh", Name: "重复短码",
	}); err == nil || err.Error() != inventoryenums.ErrWarehouseCodeTaken {
		t.Fatalf("重复短码应返回 ErrWhCodeTaken，实际 %v", err)
	}
	for _, bad := range []string{"S_1", "苏州", "TOOLONGCODE"} {
		if _, err = f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
			ProjectID: f.projectID, Code: bad, Name: "非法短码",
		}); err == nil || err.Error() != inventoryenums.ErrWarehouseCodeInvalid {
			t.Fatalf("非法短码 %q 应返回 ErrWhCodeBad，实际 %v", bad, err)
		}
	}

	other, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "没有仓库的工程"})
	if err != nil {
		t.Fatalf("建第二工程失败: %v", err)
	}
	if _, err = f.inventory.EnsureStock(ctx, &inventorydto.EnsureStockReq{
		ProjectID: other.ID, VariantID: v.ID,
	}); err == nil || err.Error() != inventoryenums.ErrWarehouseDefaultMissing {
		t.Fatalf("缺默认仓应返回 ErrWarehouseDefaultMissing，实际 %v", err)
	}
}

func TestStockPerSkuPerWarehouse(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	sz := f.createWarehouse(t, "SZ", "苏州仓", true)
	sh := f.createWarehouse(t, "SH", "上海仓", false)

	p, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "Tee", Slug: "tee"})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	v := f.firstVariant(t, p.ID)

	bare := bareSKU(v.SKUCode, sz.Code)

	if _, err = f.inventory.EnsureStock(ctx, &inventorydto.EnsureStockReq{
		ProjectID: f.projectID, ProductID: p.ID, VariantID: v.ID, SKUCode: bare, WarehouseID: sh.ID,
	}); err != nil {
		t.Fatalf("在第二个仓生成库存记录失败: %v", err)
	}

	if _, err = f.inventory.EnsureStock(ctx, &inventorydto.EnsureStockReq{
		ProjectID: f.projectID, ProductID: p.ID, VariantID: v.ID, SKUCode: bare, WarehouseID: sh.ID,
	}); err != nil {
		t.Fatalf("重复生成库存记录失败: %v", err)
	}
	var n int64
	if err = f.db.Raw("SELECT COUNT(*) FROM inventory_stocks WHERE variant_id = ?", v.ID).Scan(&n).Error; err != nil {
		t.Fatalf("统计库存行失败: %v", err)
	}
	if n != 2 {
		t.Fatalf("同一 SKU 应恰好有两行（SZ + SH），实际 %d", n)
	}

	if err = f.db.Exec("INSERT INTO inventory_stocks (project_id, warehouse_id, product_id, variant_id, sku_code) VALUES (?,?,?,?,?)",
		f.projectID, sh.ID, p.ID, v.ID, bare).Error; err == nil {
		t.Fatalf("(变体, 仓库) 重复插入应被唯一约束拒绝")
	}

	rows, err := f.inventory.ListStocksBySKU(ctx, &inventorydto.ListStockBySKUReq{
		ProjectID: f.projectID, SKUCode: bare,
	})
	if err != nil {
		t.Fatalf("按 SKU 查库存失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("某 SKU 应有 2 条仓库维度记录，实际 %d", len(rows))
	}
	if rows[0].WarehouseID != sz.ID || rows[1].WarehouseID != sh.ID {
		t.Fatalf("默认仓应排在最前：%+v", rows)
	}
	if rows[0].WarehouseName == "" || rows[1].WarehouseCode != "SH" {
		t.Fatalf("库存行应带上仓库名与短码：%+v", rows)
	}
	for _, r := range rows {
		if r.Quantity != 0 {
			t.Fatalf("初始库存应为 0，实际 %d", r.Quantity)
		}
		if r.SKUCode != bare || r.VariantID != v.ID {
			t.Fatalf("库存维度应指向同一仓库侧 SKU（裸码 %q）/ 变体：%+v", bare, r)
		}
	}
}

func TestStockReadsTrueSourceNotCache(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	sz := f.createWarehouse(t, "SZ", "苏州仓", true)

	p, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "Tee", Slug: "tee"})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	v := f.firstVariant(t, p.ID)

	row, err := f.inventory.GetStock(ctx, &inventorydto.GetStockReq{VariantID: v.ID, WarehouseID: sz.ID})
	if err != nil {
		t.Fatalf("读库存失败: %v", err)
	}
	if row.Quantity != 0 {
		t.Fatalf("库存必须读真源（0），实际读了缓存？得到 %d", row.Quantity)
	}

	bare := bareSKU(v.SKUCode, sz.Code)
	rows, err := f.inventory.ListStocksBySKU(ctx, &inventorydto.ListStockBySKUReq{
		ProjectID: f.projectID, SKUCode: bare,
	})
	if err != nil {
		t.Fatalf("按 SKU 查库存失败: %v", err)
	}
	if len(rows) != 1 || rows[0].Quantity != 0 {
		t.Fatalf("列表也必须读真源，实际 %+v", rows)
	}

}

func TestInventoryAdminPage(t *testing.T) {
	engine, f := newInventoryPageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()

	drawer := httptestGet(engine, "/admin/inventory/warehouses/new?project="+f.projectID)
	html := drawer.Body.String()
	if drawer.Code != http.StatusOK || strings.Count(html, `name="csrf_token"`) != 1 ||
		!strings.Contains(html, `action="/admin/inventory/warehouse/create?`) ||
		!strings.Contains(html, `data-write-target="result"`) || !strings.Contains(html, `data-drawer-fragment`) ||
		strings.Contains(html, "hx-post") || strings.Contains(html, `type="submit"`) {
		t.Fatalf("新建仓库抽屉应使用原生表单，缺少创建权限时不输出提交按钮，状态 %d，片段 %.360s", drawer.Code, html)
	}

	rec := postForm(engine, "/admin/inventory/warehouse/create", url.Values{
		"projectId": {f.projectID}, "code": {"SZ"}, "name": {"苏州仓"}, "isDefault": {"1"},
	})
	assertInventoryJump(t, rec, "ok")
	rec = postForm(engine, "/admin/inventory/warehouse/create", url.Values{
		"projectId": {f.projectID}, "code": {"SH"}, "name": {"上海仓"},
	})
	assertInventoryJump(t, rec, "ok")

	p, err := f.products.Create(ctx, &productdto.CreateReq{ProjectID: f.projectID, Name: "Tee", Slug: "tee"})
	if err != nil {
		t.Fatalf("建商品失败: %v", err)
	}
	v := f.firstVariant(t, p.ID)
	warehouses, err := f.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: f.projectID})
	if err != nil || len(warehouses) != 2 {
		t.Fatalf("仓库列表异常：%v %+v", err, warehouses)
	}
	shID := ""
	for _, w := range warehouses {
		if w.Code == "SH" {
			shID = w.ID
		}
	}
	if _, err = f.inventory.EnsureStock(ctx, &inventorydto.EnsureStockReq{
		ProjectID: f.projectID, ProductID: p.ID, VariantID: v.ID, SKUCode: v.SKUCode, WarehouseID: shID,
	}); err != nil {
		t.Fatalf("在第二个仓生成库存记录失败: %v", err)
	}

	rec = httptestGet(engine, "/admin/inventory/stock?project="+f.projectID+"&sku="+url.QueryEscape(v.SKUCode))
	if rec.Code != http.StatusOK {
		t.Fatalf("SKU 库存页应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	for _, want := range []string{
		"库存管理", "苏州仓", "上海仓", "SZ", "默认仓",
		v.SKUCode, "可售", "table-wrap table-scroll",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("SKU 库存页缺少 %q", want)
		}
	}

	rec = httptestGet(engine, "/admin/inventory/warehouses?project="+f.projectID)
	if rec.Code != http.StatusOK {
		t.Fatalf("仓库管理页应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	whBody := rec.Body.String()
	for _, want := range []string{"仓库管理", "新建仓库", "苏州仓", "上海仓", "SZ", "默认仓"} {
		if !strings.Contains(whBody, want) {
			t.Fatalf("仓库管理页缺少 %q", want)
		}
	}

	if strings.Count(body, v.SKUCode) < 3 {
		t.Fatalf("页面应同时列出该 SKU 在两个仓的库存行：%s", body)
	}

	rec = postForm(engine, "/admin/inventory/warehouse/default", url.Values{
		"projectId": {f.projectID}, "id": {shID},
	})
	assertInventoryJump(t, rec, "ok")
	after, err := f.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: f.projectID})
	if err != nil || !after[0].IsDefault || after[0].ID != shID {
		t.Fatalf("设默认仓未生效：%v %+v", err, after)
	}

	rec = postForm(engine, "/admin/inventory/warehouse/delete", url.Values{
		"projectId": {f.projectID}, "id": {shID},
	})
	assertInventoryJump(t, rec, "err")
}

func TestInventoryPermissionsAndMenusSeeded(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	// 夹具已 Apply（并清掉默认站点），这里只读权限点，不再重复 Apply。
	var n int64
	if err := f.db.Raw("SELECT COUNT(*) FROM sys_resource WHERE permission_code IS NOT NULL AND module = 'inventory'").Scan(&n).Error; err != nil {
		t.Fatalf("查询权限点失败: %v", err)
	}

	// 这条钉的是「库存域权限点被完整 seed」：数量会随后续迁移增长，
	// 所以判据是「不少于早期基线的 28 个」而不是钉死一个数 —— 钉死会让每次加权限点都要改测试。
	if n < 28 {
		t.Fatalf("库存域权限点应不少于 28 个（后续迁移只会增加），实际 %d", n)
	}

	for _, code := range []string{"inventory:stock_change", "inventory:stock_deduct", "inventory:movement_list",
		"inventory:reason_list", "inventory:reason_create", "inventory:reason_update"} {
		var hit int64
		if err := f.db.Raw("SELECT COUNT(*) FROM sys_resource WHERE permission_code = ?", code).Scan(&hit).Error; err != nil {
			t.Fatalf("查询权限点 %s 失败: %v", code, err)
		}
		if hit != 1 {
			t.Fatalf("权限点 %s 应已 seed，实际 %d 条", code, hit)
		}
	}

	for _, code := range []string{"inventory:cache_sync", "inventory:cache_reconcile"} {
		var hit int64
		if err := f.db.Raw("SELECT COUNT(*) FROM sys_resource WHERE permission_code = ?", code).Scan(&hit).Error; err != nil {
			t.Fatalf("查询权限点 %s 失败: %v", code, err)
		}
		if hit != 0 {
			t.Fatalf("权限点 %s 已随库存缓存下线（迁移 122 删除），不该再出现，实际 %d 条 —— 检查 104 的 seed 与幂等条件是否又把它加了回来", code, hit)
		}
	}
	if err := f.db.Raw("SELECT COUNT(*) FROM sys_resource WHERE type = 2 AND title = '库存概览' AND deleted_at IS NULL").Scan(&n).Error; err != nil {
		t.Fatalf("查询菜单失败: %v", err)
	}
	if n != 0 {
		t.Fatalf("「库存概览」是已删除的遗留页，不该再有菜单，实际 %d", n)
	}
}

func (f *invFixture) variantOptions(ctx context.Context, projectID string) ([]inventoryhttp.VariantOptionItem, error) {
	if f.products == nil {
		return nil, nil
	}
	opts, err := f.products.ListAllVariantOptions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]inventoryhttp.VariantOptionItem, 0, len(opts))
	for _, o := range opts {
		out = append(out, inventoryhttp.VariantOptionItem{
			VariantID: o.VariantID, ProductID: o.ProductID, SKUCode: o.SKUCode, ProductName: o.ProductName,
		})
	}
	return out, nil
}

func newInventoryPageEngine(t *testing.T) (*web.Router, *invFixture) {
	t.Helper()
	f := newInvFixture(t)
	if f == nil {
		return nil, nil
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(templateRoot(), true))

	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			switch method + " " + path {
			case "GET /admin/inventory/warehouses/new", "GET /admin/inventory/warehouses/edit",
				"GET /admin/inventory/adjust",
				"GET /admin/inventory/reasons/new", "GET /admin/inventory/reasons/edit",
				"GET /admin/inventory/skus/new", "GET /admin/inventory/skus/edit",
				"GET /admin/inventory/skus/batch-import/new", "GET /admin/inventory/cost-reval/new",
				"GET /admin/inventory/transfers/new",
				"POST /admin/inventory/stock/change", "POST /api/inventory/stock/change", "POST /admin/inventory/reason/create":
				return true
			}
			return false
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method != "GET" {
				return nil
			}
			if path == "/admin/inventory/warehouses/new" {
				return &pageview.Resource{URL: path, Title: "新建仓库"}
			}
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	// 生产装配在基础层挂成功/失败出口与请求取词；缺了它们写响应会落成 JSON 或空响应。
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	handle := inventoryhttp.NewHandle(f.inventory, inventoryhttp.InventoryPagePorts{Projects: f.projects, VariantOptions: f.variantOptions})
	engine.GET("/admin/inventory/movements", handle.InventoryMovementsPage).Page("admin/inventory/inventory_movements.html")
	engine.GET("/admin/inventory/adjust", handle.InventoryAdjustPage).Fragment()
	engine.GET("/admin/inventory/stock", handle.InventoryStockDetailPage)
	engine.GET("/admin/inventory/skus", handle.InventoryStockSKUsPage).Page("admin/inventory/inventory_stock_skus.html")

	engine.GET("/admin/inventory/warehouses", handle.InventoryWarehousesPage)
	engine.GET("/admin/inventory/warehouses/new", handle.InventoryWarehouseNewPage).Fragment()
	engine.GET("/admin/inventory/warehouses/edit", handle.InventoryWarehouseEditPage).Fragment()
	engine.GET("/admin/inventory/reasons", handle.InventoryReasonsPage).Page()
	engine.GET("/admin/inventory/reasons/new", handle.InventoryReasonNewPage).Fragment()
	engine.GET("/admin/inventory/reasons/edit", handle.InventoryReasonEditPage).Fragment()
	engine.POST("/admin/inventory/warehouse/create", handle.InventoryWarehouseCreate)
	engine.POST("/admin/inventory/warehouse/update", handle.InventoryWarehouseUpdate)
	engine.POST("/admin/inventory/warehouse/default", handle.InventoryWarehouseDefault)
	engine.POST("/admin/inventory/warehouse/delete", handle.InventoryWarehouseDelete)
	engine.POST("/admin/inventory/stock/change", handle.InventoryStockChange)
	engine.POST("/admin/inventory/reason/create", handle.InventoryReasonCreate)
	engine.POST("/admin/inventory/reason/update", handle.InventoryReasonUpdate)
	for _, prefix := range []string{"/admin/inventory/warehouses", "/admin/inventory/reasons", "/admin/inventory/adjust", "/admin/inventory/stock", "/admin/inventory/movements", "/admin/inventory/skus"} {
		if err := engine.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	return engine, f
}

func templateRoot() string {
	return "../../../../internal/templates"
}

func httptestGet(engine *web.Router, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func postForm(engine *web.Router, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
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

func assertVariantCreatedJump(t *testing.T, rec *httptest.ResponseRecorder, wantBack string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("写动作结论走整页提示，应为 200（不再是 302），实际 %d：%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "" {
		t.Fatalf("整页提示不应带 Location（否则浏览器会再跳一次），实际 %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("提示页必须 no-store（回跳目标随本次操作变化，缓存会让人看到上一条结论），实际 %q", got)
	}

	doc, err := html.Parse(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("提示页不是可解析的 HTML: %v", err)
	}

	card := findNode(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && hasAttr(n, "data-jump-state")
	})
	if card == nil {
		t.Fatalf("提示页缺少 data-jump-state 标记：%s", rec.Body.String())
	}
	if got := attrValue(card, "data-jump-state"); got != "ok" {
		t.Fatalf("变体创建成功应为 ok 态，实际 %q", got)
	}

	meta := findNode(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "meta" && strings.EqualFold(attrValue(n, "http-equiv"), "refresh")
	})
	if meta == nil {
		t.Fatal("成功提示页应有 meta refresh（1 秒后自动回跳）")
	}
	if got, want := attrValue(meta, "content"), "1;url="+wantBack; got != want {
		t.Fatalf("meta refresh 回跳目标应为 %q，实际 %q", want, got)
	}

	link := findNode(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "a" && strings.Contains(attrValue(n, "class"), "btn-primary")
	})
	if link == nil {
		t.Fatal("成功提示页应有「立即前往」链接")
	}
	if got := attrValue(link, "href"); got != wantBack {
		t.Fatalf("「立即前往」应指向归属商品编辑页 %q，实际 %q", wantBack, got)
	}

	if msg := nodeText(findNode(doc, func(n *html.Node) bool { return attrValue(n, "class") == "jump-msg" })); strings.TrimSpace(msg) == "" {
		t.Fatal("提示页缺少结论文案")
	}
}

func productEditJumpTarget(projectID, productID string) string {
	q := url.Values{}
	q.Set("project", strings.TrimSpace(projectID))
	q.Set("product", strings.TrimSpace(productID))
	return "/admin/products/edit?" + q.Encode()
}

func findNode(root *html.Node, match func(*html.Node) bool) *html.Node {
	if root == nil {
		return nil
	}
	if match(root) {
		return root
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := findNode(child, match); found != nil {
			return found
		}
	}
	return nil
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func attrValue(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			sb.WriteString(cur.Data)
		}
		for child := cur.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return sb.String()
}

func countVariants(t *testing.T, f *invFixture, productID string) int64 {
	t.Helper()
	var n int64
	if err := f.db.Raw("SELECT COUNT(*) FROM product_variants WHERE product_id = ?", productID).Scan(&n).Error; err != nil {
		t.Fatalf("统计变体失败: %v", err)
	}
	return n
}

func strPtr(s string) *string { return &s }

func TestInventoryWarehouseNonDefaultProject(t *testing.T) {
	engine, f := newInventoryPageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()
	first := f.projectID
	f.createWarehouse(t, "DF", "默认工程仓", true)
	other, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "仓库专用工程"})
	if err != nil {
		t.Fatal(err)
	}
	f.projectID = other.ID
	f.createWarehouse(t, "A", "原默认仓", true)
	wh := f.createWarehouse(t, "B", "备用仓", false)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == "POST" && path == "/api/inventory/warehouse/update"
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method != "GET" {
				return nil
			}
			if path == "/admin/inventory/warehouses/new" {
				return &pageview.Resource{URL: path, Title: "新建仓库"}
			}
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	rec := httptestGet(engine, "/admin/inventory/warehouses?project="+other.ID)
	_, part, ok := strings.Cut(rec.Body.String(), `id="wh-default-`+wh.ID+`"`)
	form, _, _ := strings.Cut(part, "</form>")
	if rec.Code != 200 || !ok || !strings.Contains(form, `name="projectId" value="`+other.ID+`"`) {
		t.Fatalf("默认仓缺少工程：%d %.320s", rec.Code, form)
	}
	fields := url.Values{"projectId": {other.ID}, "id": {wh.ID}, "code": {"B"}, "name": {"新默认仓"}}
	assertInventoryJump(t, postForm(engine, "/admin/inventory/warehouse/update", fields), "ok")
	fields.Del("code")
	fields.Del("name")
	assertInventoryJump(t, postForm(engine, "/admin/inventory/warehouse/default", fields), "ok")
	fields.Set("projectId", first)
	if rec := postForm(engine, "/admin/inventory/warehouse/default", fields); rec.Code != 404 {
		t.Fatalf("跨工程设默认：%d", rec.Code)
	}
	got, err := f.inventory.GetWarehouse(ctx, &inventorydto.GetWarehouseReq{ProjectID: other.ID, ID: wh.ID})
	if err != nil || !got.IsDefault || got.Name != "新默认仓" {
		t.Fatalf("非默认工程更新失败 %+v %v", got, err)
	}
}

func (f *invFixture) voucher(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := f.db.Raw("INSERT INTO sys_attachment (file_name, file_path, file_size, file_type, mime_type) VALUES ('v.jpg','/storage/v.jpg',1,'image','image/jpeg') RETURNING id").Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDeleteWarehouseBlockedByHistoricalMovements(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	f.createWarehouse(t, "SZ", "默认苏州仓", true)
	sh := f.createWarehouse(t, "SH", "待删上海仓", false)

	p := mustProduct(t, f, "清零历史流水商品")
	v := f.firstVariant(t, p.ID)
	sku := stockSKUOf(t, f, v.ID, sh.ID)
	changeInBareSKU(t, f, p, v, sh.ID, 10, sku)
	if _, err := f.inventory.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: f.projectID, Direction: inventoryenums.DirectionOut, ReasonCode: "sale_out",
		Lines: []inventorydto.StockChangeLineReq{{
			VariantID: v.ID, ProductID: p.ID, SKUCode: sku,
			WarehouseID: sh.ID, Quantity: 10,
		}},
	}); err != nil {
		t.Fatalf("出库清零失败: %v", err)
	}

	if err := f.inventory.DeleteWarehouse(ctx, &inventorydto.DeleteWarehouseReq{
		ID: sh.ID, ProjectID: f.projectID,
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrWarehouseHasStock)) {
		t.Fatalf("清零后仍有历史流水的仓删仓应返回 ErrWarehouseHasStock 而非触发 append-only 500，实际 %v", err)
	}
	if err := f.inventory.BulkDeleteWarehouses(ctx, &inventorydto.BulkDeleteWarehouseReq{
		IDs: []string{sh.ID}, ProjectID: f.projectID,
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrWarehouseHasStock)) {
		t.Fatalf("批量删仓同样应返回 ErrWarehouseHasStock，实际 %v", err)
	}
	if _, err := f.inventory.GetWarehouse(ctx, &inventorydto.GetWarehouseReq{ID: sh.ID, ProjectID: f.projectID}); err != nil {
		t.Fatalf("被拒删除后仓库必须保留: %v", err)
	}
}

func TestDeleteProductSetsStockClueColumnsNull(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "无流水零库存商品")
	v := f.firstVariant(t, p.ID)
	sku := stockSKUOf(t, f, v.ID, wh.ID)

	if err := f.products.Delete(ctx, &productdto.DeleteReq{ID: p.ID, ProjectID: f.projectID}); err != nil {
		t.Fatalf("删除零库存无流水商品失败: %v", err)
	}
	var row struct {
		ProductID *string `gorm:"column:product_id"`
		VariantID *string `gorm:"column:variant_id"`
	}
	if err := f.db.Raw("SELECT product_id, variant_id FROM inventory_stocks WHERE project_id = ? AND warehouse_id = ? AND sku_code = ?",
		f.projectID, wh.ID, sku).Scan(&row).Error; err != nil {
		t.Fatalf("查询货行失败: %v", err)
	}
	if row.ProductID != nil || row.VariantID != nil {
		t.Fatalf("删商品后货行线索列应置 NULL，实际 product_id=%v variant_id=%v", row.ProductID, row.VariantID)
	}
	var cnt int64
	if err := f.db.Raw("SELECT COUNT(*) FROM inventory_stocks WHERE project_id = ? AND warehouse_id = ? AND sku_code = ?",
		f.projectID, wh.ID, sku).Scan(&cnt).Error; err != nil || cnt != 1 {
		t.Fatalf("删商品不得级联删掉货行本身: cnt=%d err=%v", cnt, err)
	}
}
