package feature

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	productdto "go_wp/internal/module/product/dto"
	projectdto "go_wp/internal/module/project/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func newPurchasePageEngine(t *testing.T) (*web.Router, *purchaseFixture) {
	t.Helper()
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return nil, nil
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(templateRoot(), true))
	pageview.InstallOnRouter(engine)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			switch method + " " + path {
			case "POST /api/inventory/purchase/create",
				"POST /api/inventory/purchase/production",
				"POST /api/inventory/purchase/update",
				"POST /api/inventory/purchase/receipt",
				// PageAuthzAs 将生产页 GET 授权到同一写权限，视图端口接收到的是原始 GET。
				"GET /admin/inventory/purchases",
				"GET /admin/inventory/purchases/production",
				"GET /admin/inventory/purchases/detail",
				"GET /admin/inventory/purchases/detail/finance",
				"GET /admin/inventory/purchases/detail/returns":
				return true
			}
			return false
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	engine.Use(func(c *web.Ctx) {

	})
	handle := purchasehttp.NewHandle(f.purchase, purchasehttp.PurchasePagePorts{Inventory: f.inventory, Projects: f.projects, Products: f.products})
	engine.GET("/admin/inventory/purchases", handle.PurchasesPage)
	engine.GET("/admin/inventory/purchases/new", handle.PurchaseNewPage)
	engine.GET("/admin/inventory/purchases/detail", handle.PurchaseDetailPage)
	engine.GET("/admin/inventory/purchases/detail/finance", handle.PurchaseFinanceFragment).Fragment()
	engine.Scene("purchase").GET("/admin/inventory/purchases/detail/returns", handle.PurchaseReturnsFragment).Fragment()
	engine.GET("/admin/inventory/purchases/receipt", handle.PurchaseReceiptPage).Fragment()
	engine.GET("/admin/inventory/purchases/production", handle.PurchaseProductionPage)
	engine.POST("/admin/inventory/purchases/create", handle.PurchaseCreate)
	engine.POST("/admin/inventory/purchases/receipt", handle.PurchaseReceipt)
	engine.GET("/admin/inventory/purchases/return-form", handle.PurchaseReturnForm).Fragment()
	engine.POST("/admin/inventory/purchases/production", handle.PurchaseProduction)

	pageHandle := inventoryhttp.NewHandle(f.inventory, inventoryhttp.InventoryPagePorts{
		Projects: f.projects,
		VariantOptions: func(ctx context.Context, projectID string) ([]inventoryhttp.VariantOptionItem, error) {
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
		},
	})
	engine.GET("/admin/inventory/movements", pageHandle.InventoryMovementsPage).Page("admin/inventory/inventory_movements.html")
	for _, prefix := range []string{"/admin/inventory/purchases", "/admin/inventory/movements"} {
		if err := engine.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	return engine, f
}

const purchaseLineSkuField = "lineSku"

func renderedLineSkuOption(t *testing.T, body, variantID string) string {
	t.Helper()
	marker := "<option value=\"" + variantID + "|"
	idx := strings.Index(body, marker)
	if idx < 0 {
		t.Fatalf("采购页没有渲染变体 %s 的 SKU 选项值（模板字段名 / 值形状与 handler 对不上？）", variantID)
	}
	start := idx + len("<option value=\"")
	end := strings.Index(body[start:], "\"")
	if end < 0 {
		t.Fatalf("采购页的 SKU 选项值引号未闭合")
	}
	return body[start : start+end]
}

func seedPurchasePage(t *testing.T, f *purchaseFixture) (*inventorydto.WarehouseResp, *purchasedto.SourceResp,
	*purchasedto.SourceResp, *productdto.ProductResp, *productdto.VariantResp) {
	t.Helper()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	ext := mustPurchaseSource(t, f, "EXT_SUP", "苏州通达电子", purchaseenums.SourceTypeExternal)
	factory := mustPurchaseSource(t, f, "OWN_FACTORY", "自家杭州工厂", purchaseenums.SourceTypeInternal)
	p := mustProduct(t, f, "Tee")
	v := f.firstVariant(t, p.ID)
	return wh, ext, factory, p, v
}

func TestPurchasePageRendersAndWrites(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()
	wh, ext, factory, p, v := seedPurchasePage(t, f)
	_ = p

	bare := bareSKU(v.SKUCode, wh.Code)

	rec := httptestGet(engine, "/admin/inventory/purchases?project="+f.projectID)
	if rec.Code != http.StatusOK {
		t.Fatalf("采购入库页应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()

	// 列表页只留筛选与浏览；新建 / 生产入库 / 登记入库各走独立路由。
	for _, want := range []string{
		"采购入库", "新建采购单", "生产入库",
		"href=\"/admin/inventory/purchases/new?",
		"href=\"/admin/inventory/purchases/production?",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("采购入库页缺少 %s", want)
		}
	}
	if strings.Contains(body, "data-drawer-open") {
		t.Fatalf("列表页不该再挂抽屉")
	}

	newPage := httptestGet(engine, "/admin/inventory/purchases/new?project="+f.projectID)
	if newPage.Code != http.StatusOK {
		t.Fatalf("采购单新建页应 200，实际 %d", newPage.Code)
	}
	body = newPage.Body.String()
	if !strings.Contains(body, "name=\""+purchaseLineSkuField+"\"") {
		t.Fatalf("新建采购单表单必须渲染出 handler 读取的 SKU 字段 %q", purchaseLineSkuField)
	}

	lineSku := renderedLineSkuOption(t, body, v.ID)
	if !strings.HasSuffix(lineSku, "|"+bare) {
		t.Fatalf("选项值应带上仓库侧裸码 %q，实际 %q", bare, lineSku)
	}

	form := url.Values{}
	form.Set("csrf_token", "test-csrf")
	form.Set("projectId", f.projectID)
	form.Set("code", "po-page-1")
	form.Set("sourceId", ext.ID)
	form.Set("warehouseId", wh.ID)
	form.Add(purchaseLineSkuField, lineSku)
	form.Add("lineQuantity", "4")
	form.Add("lineUnitPrice", "6.5")
	rec = postForm(engine, "/admin/inventory/purchases/create", form)

	assertInventoryJump(t, rec, "ok")
	orders, err := f.purchase.ListPurchaseOrders(ctx, &purchasedto.ListPurchaseOrderReq{ProjectID: f.projectID})
	if err != nil || len(orders) != 1 {
		t.Fatalf("表单应建出一张采购单：%v %+v", err, orders)
	}
	order := orders[0]
	if order.Code != "PO-PAGE-1" || len(order.Lines) != 1 || order.Lines[0].Quantity != 4 {
		t.Fatalf("表单建单结果不正确：%+v", order)
	}
	if order.Lines[0].UnitPrice != 6.5 {
		t.Fatalf("表单单价未落库：%+v", order.Lines[0])
	}

	if order.Lines[0].SKUCode != bare {
		t.Fatalf("采购行快照不正确（SKU 必须是仓库侧裸码 %q）：%+v", bare, order.Lines[0])
	}

	rec = postForm(engine, "/admin/inventory/purchases/create", url.Values{
		"csrf_token": {"test-csrf"}, "projectId": {f.projectID}, "code": {"po-page-empty"},
		"sourceId": {ext.ID}, "warehouseId": {wh.ID},
		"lineQuantity": {"1"}, "lineUnitPrice": {"1"},
	})
	assertInventoryJump(t, rec, "err", "采购单至少要有一行")
	if got, lerr := f.purchase.ListPurchaseOrders(ctx, &purchasedto.ListPurchaseOrderReq{ProjectID: f.projectID}); lerr != nil || len(got) != 1 {
		t.Fatalf("被拒绝的建单不应留下采购单：%v %+v", lerr, got)
	}

	rec = httptestGet(engine, "/admin/inventory/purchases/receipt?project="+f.projectID+"&id="+order.ID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "action=\"/admin/inventory/purchases/receipt?") {
		t.Fatalf("收货页应渲染收货表单，实际 %d", rec.Code)
	}

	receiptForm := url.Values{
		"csrf_token": {"test-csrf"}, "projectId": {f.projectID}, "orderId": {order.ID},
		"unitPrice": {""},
		"lineId":    {order.Lines[0].ID}, "quantity": {"4"}, "requestId": {"PAGE-RECV-1"},
	}
	rec = postForm(engine, "/admin/inventory/purchases/receipt", receiptForm)
	assertInventoryJump(t, rec, "ok")
	if got := f.stockQty(t, v.ID, wh.ID); got != 4 {
		t.Fatalf("表单收货后真源应为 4，实际 %d", got)
	}
	if got := purchaseStatusIn(t, f, order.ID); got != purchaseenums.PurchaseStatusReceived {
		t.Fatalf("收满后状态应为 received，实际 %q", got)
	}

	rec = postForm(engine, "/admin/inventory/purchases/receipt", receiptForm)
	assertInventoryJump(t, rec, "ok")
	if got := f.stockQty(t, v.ID, wh.ID); got != 4 {
		t.Fatalf("重复提交不应二次加库存，实际 %d", got)
	}
	if got := orderReceiptCount(t, f, order.ID); got != 1 {
		t.Fatalf("重复提交不应产生第二张入库单，实际 %d", got)
	}

	prodForm, _ := renderProductionForm(t, engine, f.projectID)
	if got := prodForm.Get("sourceId"); got != factory.ID {
		t.Fatalf("生产入库的来源应只列内部货源 %s，实际 %q", factory.ID, got)
	}
	prodForm.Set("quantity", "2")
	prodForm.Set("unitCost", "3.5")
	rec = postForm(engine, productionFormAction, prodForm)
	assertInventoryJump(t, rec, "ok")
	if got := f.stockQty(t, v.ID, wh.ID); got != 6 {
		t.Fatalf("生产入库 2 后真源应为 6，实际 %d", got)
	}
	// 采购与生产均按移动加权成本入库，前 4 件单价 6.5，本批 2 件单价 3.5。
	if got := stockCostOfSKU(t, f, bareSKU(v.SKUCode, wh.Code), wh.ID); got == nil {
		t.Fatal("生产入库后库存行成本为空")
	} else if *got != 5.5 {
		t.Fatalf("生产入库后库存加权成本应为 5.5，实际 %v", *got)
	}

	rec = httptestGet(engine, "/admin/inventory/movements?project="+f.projectID+"&sku="+url.QueryEscape(bare))
	if rec.Code != http.StatusOK {
		t.Fatalf("库存流水页应 200，实际 %d", rec.Code)
	}
	body = rec.Body.String()
	for _, want := range []string{"PO-PAGE-1", "purchase_in", "production_in", bare} {
		if !strings.Contains(body, want) {
			t.Fatalf("库存流水缺少 %s", want)
		}
	}

	rec = postForm(engine, "/admin/inventory/purchases/receipt", url.Values{
		"csrf_token": {"test-csrf"}, "projectId": {f.projectID}, "orderId": {order.ID},
		"unitPrice": {""},
		"lineId":    {order.Lines[0].ID}, "quantity": {"1"}, "requestId": {"PAGE-RECV-2"},
	})
	assertInventoryJump(t, rec, "err", "采购单已全部入库，无需再收")
}

func TestPurchasePageMultiDeviceContract(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	wh, ext, factory, p, v := seedPurchasePage(t, f)
	_ = p

	mustPurchaseOrder(t, f, "PO-MD-1", ext.ID, wh.ID, []purchasedto.PurchaseLineReq{purchaseLine(p, v, 3, 4.5)})
	cost := 2.0
	if _, err := f.purchase.RegisterProductionInbound(context.Background(), &purchasedto.ProductionInboundReq{
		ProjectID: f.projectID, SourceID: factory.ID, WarehouseID: wh.ID,
		ProductID: p.ID, VariantID: v.ID, SKUCode: v.SKUCode,
		Quantity: 1, UnitCost: &cost, RequestID: "MD-PROD-1",
	}); err != nil {
		t.Fatalf("生产入库失败: %v", err)
	}

	rec := httptestGet(engine, "/admin/inventory/purchases?project="+f.projectID)
	if rec.Code != http.StatusOK {
		t.Fatalf("采购入库页应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "stack purchase-page") {
		t.Fatalf("页面缺少多端适配的根类 purchase-page")
	}

	if !strings.Contains(body, `class="table-wrap table-scroll" tabindex="0"`) {
		t.Fatalf("采购单表应包在可聚焦的滚动容器里（table-wrap + tabindex=0）")
	}

	if !strings.Contains(body, "data-label=\"采购单号\"") || !strings.Contains(body, "data-label=\"操作\"") {
		t.Fatalf("表格单元应带 data-label（窄屏堆叠时回显列名）")
	}

	tplRaw, terr := os.ReadFile(purchaseAdminTemplatePath("purchases.html"))
	if terr != nil {
		t.Fatalf("读采购入库页模板失败: %v", terr)
	}
	if strings.Contains(string(tplRaw), "<script") {
		t.Fatalf("采购入库页模板不应引入自定义 JS（交互由原生表单完成）")
	}

	for _, want := range []string{"<input", "<select", "<button"} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少原生控件 %s", want)
		}
	}

	// 写表单按页面分居：列表页仅保留批量取消写表单（1 处 csrf_token）；新建 1、详情动作 5。
	// 采购新建、收货抽屉与生产入库页使用公共抽屉/表单壳，csrf_token 由公共部件统一渲染，源码不再手写字面量。
	for name, want := range map[string]int{
		"purchases.html": 1, "purchase_new.html": 1, "drawers/purchase_receipt.html": 1,
		"purchase_production.html": 1, "purchase_detail.html": 5,
	} {
		raw, rerr := os.ReadFile(purchaseAdminTemplatePath(name))
		if rerr != nil {
			t.Fatalf("读模板 %s 失败: %v", name, rerr)
		}
		// 三种公共表单均生成一个令牌。渲染后的值由组件测试逐项校验。
		got := strings.Count(string(raw), "{{csrfField()}}")
		for _, component := range []string{"x-action", "x-drawer", "x-write"} {
			got += strings.Count(string(raw), "<form "+component+" ")
		}
		if got != want {
			t.Fatalf("%s 的 CSRF 入口数 = %d，期望 %d", name, got, want)
		}
	}
	if raw, rerr := os.ReadFile(purchaseAdminTemplatePath("drawers/purchase_receipt.html")); rerr != nil {
		t.Fatalf("读收货抽屉模板失败: %v", rerr)
	} else if !strings.Contains(string(raw), "<form x-drawer") {
		t.Fatalf("收货抽屉应迁到公共 <form x-drawer>")
	}
	if raw, rerr := os.ReadFile(purchaseAdminTemplatePath("purchase_production.html")); rerr != nil {
		t.Fatalf("读生产入库模板失败: %v", rerr)
	} else if !strings.Contains(string(raw), "<form x-write") {
		t.Fatalf("生产入库页应迁到公共 <form x-write>")
	}
	if got := strings.Count(string(tplRaw), "method=\"get\""); got != 2 {
		t.Fatalf("工程切换 + 采购单筛选都用 GET，模板里有 %d 处", got)
	}

	raw, err := os.ReadFile(templateRoot() + "/static/css/purchase.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)
	if !strings.Contains(css, "max-width: 720px") || !strings.Contains(css, ".purchase-page .form-inline .wbs") {
		t.Fatal("采购页面缺少响应式样式")
	}
	if !strings.Contains(string(tplRaw), "is-fixed is-stacked with-labels") {
		t.Fatal("表格未启用公共堆叠样式")
	}
	if !strings.Contains(css, "width: min(100%, 120px)") && !strings.Contains(css, "width: min(100%, 220px)") {
		t.Fatalf("输入宽度应按 min(100%%, <设计宽度>) 收口，不能写死像素")
	}
}

func purchaseAdminTemplatePath(name string) string {
	return filepath.Join(templateRoot(), "admin", "purchase", name)
}

func TestPurchasePermissionsAndMenuSeeded(t *testing.T) {
	f := newVoucherOptionalFixture(t)
	if f == nil {
		return
	}
	// 夹具已 Apply（并清掉默认站点）：这里不再重复 Apply，否则又会播回默认站点。
	support.ApplySchema(t, f.db)
	codes := []string{
		"inventory:purchase_list", "inventory:purchase_get", "inventory:purchase_create",
		"inventory:purchase_update", "inventory:purchase_receipt",
		"inventory:purchase_production", "inventory:purchase_history",
	}
	for _, code := range codes {
		var hit int64
		if err := f.db.Raw("SELECT COUNT(*) FROM sys_resource WHERE permission_code = ?", code).Scan(&hit).Error; err != nil {
			t.Fatalf("查询权限点 %s 失败: %v", code, err)
		}
		if hit != 1 {
			t.Fatalf("权限点 %s 应已 seed，实际 %d 条", code, hit)
		}
	}

	var apiPath, apiMethod string
	if err := f.db.Raw("SELECT api_path, api_method FROM sys_resource WHERE permission_code = 'inventory:purchase_receipt'").
		Row().Scan(&apiPath, &apiMethod); err != nil {
		t.Fatalf("查询权限点路径失败: %v", err)
	}
	if apiPath != "/api/inventory/purchase/receipt" || apiMethod != "POST" {
		t.Fatalf("权限点路径 / 方法不正确：%s %s", apiPath, apiMethod)
	}

	var menus int64
	if err := f.db.Raw("SELECT COUNT(*) FROM sys_resource WHERE type = 2 AND is_hidden = 0 AND title = '采购入库' AND deleted_at IS NULL").
		Scan(&menus).Error; err != nil {
		t.Fatalf("查询菜单失败: %v", err)
	}
	if menus != 1 {
		t.Fatalf("迁移 110 应 seed 「采购入库」后台菜单，实际 %d", menus)
	}
	for _, code := range []string{"inventory:purchase_create", "inventory:purchase_receipt", "inventory:purchase_production"} {
		var hit int64
		if err := f.db.Raw("SELECT COUNT(*) FROM sys_resource WHERE type = 2 AND is_hidden = 1 AND permission_code = ? AND deleted_at IS NULL", code).
			Scan(&hit).Error; err != nil {
			t.Fatalf("查询操作资源 %s 失败: %v", code, err)
		}
		if hit != 1 {
			t.Fatalf("采购操作资源 %s 应已 seed，实际 %d 条", code, hit)
		}
	}

	for _, table := range []string{
		"inventory_purchase_orders", "inventory_purchase_order_lines",
		"inventory_purchase_receipts", "inventory_purchase_receipt_items",
	} {
		var exists int64
		if err := f.db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?", table).
			Scan(&exists).Error; err != nil {
			t.Fatalf("查询表 %s 失败: %v", table, err)
		}
		if exists != 1 {
			t.Fatalf("迁移 108 应建出表 %s", table)
		}
	}
}

func TestPurchaseDetailNonDefaultProject(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()
	other, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "专用采购工程"})
	if err != nil {
		t.Fatal(err)
	}
	original := f.projectID
	f.projectID = other.ID
	wh, src, _, p, v := seedPurchasePage(t, f)
	order := mustPurchaseOrder(t, f, "PO-CROSS", src.ID, wh.ID, []purchasedto.PurchaseLineReq{purchaseLine(p, v, 3, 2)})
	if r := httptestGet(engine, "/admin/inventory/purchases/detail/returns?project="+other.ID); r.Code != 400 || !strings.Contains(r.Body.String(), "data-ui-error") {
		t.Errorf("缺失采购单 ID 应返回局部参数错误：%d %.280s", r.Code, r.Body.String())
	}
	for _, path := range []string{"detail", "detail/finance", "detail/returns", "receipt"} {
		get := func(pid string) (int, string) {
			r := httptestGet(engine, "/admin/inventory/purchases/"+path+"?project="+pid+"&id="+order.ID)
			return r.Code, r.Body.String()
		}
		if code, body := get(other.ID); code != 200 || len(body) == 0 || ((path == "detail" || path == "receipt") && !strings.Contains(body, other.ID)) {
			t.Errorf("工程内 %s：%d %.280s", path, code, body)
		}
		if code, body := get(original); code != 404 || strings.Contains(body, "PO-CROSS") {
			t.Errorf("跨工程 %s：%d %.280s", path, code, body)
		}
	}
}

func TestPurchaseMultiFilterRoundTrip(t *testing.T) {
	engine, f := newPurchasePageEngine(t)
	if engine == nil {
		return
	}
	wh, ext, factory, p, v := seedPurchasePage(t, f)
	order := mustPurchaseOrder(t, f, "PO-FILTER", ext.ID, wh.ID, []purchasedto.PurchaseLineReq{purchaseLine(p, v, 3, 4.5)})
	statuses := []string{" " + strings.ToUpper(order.Status) + " ", "cancelled", order.Status}
	sources := []string{ext.ID, factory.ID, ext.ID}
	result, err := f.purchase.ListPurchaseOrdersPage(context.Background(), &purchasedto.ListPurchaseOrderReq{ProjectID: f.projectID, Statuses: statuses, SourceIDs: sources, Keyword: " PO-FILTER "})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.List) != 1 || result.List[0].ID != order.ID || strings.Join(result.FilterStatuses, ",") != order.Status+",cancelled" || strings.Join(result.FilterSources, ",") != ext.ID+","+factory.ID || result.FilterKeyword != "PO-FILTER" {
		t.Fatalf("查询与回显口径不一致 %+v", result)
	}
	query := url.Values{"status": {order.Status, "cancelled"}, "sourceId": {ext.ID, factory.ID}, "keyword": {"PO-FILTER"}, "page": {"1"}, "limit": {"20"}}
	filter := query.Encode()
	for _, path := range []string{"", "/detail?id=" + order.ID, "/new", "/production"} {
		target := "/admin/inventory/purchases" + path
		if path != "" && strings.Contains(path, "?") {
			target += "&"
		} else {
			target += "?"
		}
		rec := httptestGet(engine, target+"project="+f.projectID+"&"+filter+"&ListQuery=bad&other=bad")
		if rec.Code != http.StatusOK {
			t.Fatalf("采购 %s 状态 %d", path, rec.Code)
		}
		wantPath := "/admin/inventory/purchases"
		if path == "" {
			wantPath += "/detail"
		}
		found := false
		var links []string
		for _, attr := range regexp.MustCompile(`href="(/admin/inventory/purchases[^"]*)"`).FindAllStringSubmatch(rec.Body.String(), -1) {
			raw := html.UnescapeString(attr[1])
			links = append(links, raw)
			link, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if link.Path != wantPath {
				continue
			}
			params := link.Query()
			if params.Get("project") != f.projectID || len(params["project"]) != 1 {
				continue
			}
			params.Del("project")
			if path == "" {
				if params.Get("id") != order.ID {
					continue
				}
				params.Del("id")
			}
			if params.Encode() != filter {
				t.Fatalf("采购 %s 链接丢失或夹带条件 %s", path, raw)
			}
			found = true
			if path == "/new" && !strings.Contains(rec.Body.String(), `data-write-next="`+attr[1]+`"`) {
				t.Fatal("新建成功后应返回同一筛选列表")
			}
		}
		if !found {
			t.Fatalf("采购 %s 缺少 %s 的筛选 %s，实际 %v", path, wantPath, filter, links)
		}
	}
	// 只授权新建、生产和详情，列表读取是独立授权。
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method != "GET" || path != "/admin/inventory/purchases"
	}})
	for _, path := range []string{"/new?", "/production?", "/detail?id=" + order.ID + "&"} {
		rec := httptestGet(engine, "/admin/inventory/purchases"+path+"project="+f.projectID+"&"+filter)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(body, `href="/admin/inventory/purchases?`) {
			t.Fatalf("无列表权限时 %s 不应输出列表链接，状态 %d", path, rec.Code)
		}
		if path == "/new?" && (strings.Contains(body, `data-write-next="/admin/inventory/purchases?`) || !strings.Contains(body, "data-write-reload")) {
			t.Fatal("无列表权限时新建成功应刷新当前页")
		}
	}
}
