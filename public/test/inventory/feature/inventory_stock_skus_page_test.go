package feature

import (
	"context"
	inventoryenums "go_wp/internal/module/inventory/enums"
	pageview "go_wp/pkg/view"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func newStockSKUsPageEngine(t *testing.T) (*web.Router, *invFixture) {
	t.Helper()
	f := newInvFixture(t)
	if f == nil {
		return nil, nil
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(templateRoot(), true))
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	pageview.InstallOnRouter(engine)

	engine.Use(func(c *web.Ctx) {

	})
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	handle := inventoryhttp.NewHandle(f.inventory, inventoryhttp.InventoryPagePorts{Projects: f.projects, VariantOptions: f.variantOptions})
	engine.GET("/admin/inventory/skus", pageview.Slot("admin/inventory/inventory_stock_skus.html", pageview.RenderPage), handle.InventoryStockSKUsPage)
	engine.POST("/admin/inventory/stock/create", handle.InventoryStockCreate)
	engine.POST("/admin/inventory/stock/update", handle.InventoryStockUpdate)
	engine.POST("/admin/inventory/stock/status", handle.InventoryStockStatus)
	if err := engine.Group("/admin/inventory/skus").BindViews(); err != nil {
		t.Fatal(err)
	}
	return engine, f
}

func TestStockSKUsPageListsAllRows(t *testing.T) {
	engine, f := newStockSKUsPageEngine(t)
	if engine == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	ctx := context.Background()

	if _, err := f.inventory.CreateStock(ctx, &inventorydto.CreateStockReq{
		ProjectID: f.projectID, WarehouseID: wh.ID, SKUCode: "RED-500", Name: "红茶 500ml",
		Quantity: 12, TrackQuantity: true, CostPrice: floatPtr(18.5),
	}); err != nil {
		t.Fatalf("建货行失败: %v", err)
	}

	if _, err := f.inventory.CreateStock(ctx, &inventorydto.CreateStockReq{
		ProjectID: f.projectID, WarehouseID: wh.ID, SKUCode: "GREEN-500", Name: "绿茶 500ml",
		Quantity: 3, TrackQuantity: true, CostPrice: floatPtr(2.4),
		Status: "disabled",
	}); err != nil {
		t.Fatalf("建停用货行失败: %v", err)
	}

	rec := httptestGet(engine, "/admin/inventory/skus")
	if rec.Code != 200 {
		t.Fatalf("台账页应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	page := rec.Body.String()
	for _, want := range []string{
		"红茶 500ml", "RED-500", "绿茶 500ml", "GREEN-500",
		"苏州仓", "SZ",

		"已停用",

		"暂无商品引用",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("台账页缺少 %q", want)
		}
	}

	if !strings.Contains(page, "18.5") {
		t.Fatalf("成本列应显示 18.5（最短表示），页面里没有")
	}
}

func TestStockSKUWriteActions(t *testing.T) {
	engine, f := newStockSKUsPageEngine(t)
	if engine == nil {
		return
	}
	sz := f.createWarehouse(t, "SZ", "苏州仓", true)
	sh := f.createWarehouse(t, "SH", "上海仓", false)

	rec := postForm(engine, "/admin/inventory/stock/create", url.Values{
		"projectId": {f.projectID}, "warehouseId": {sz.ID}, "skuCode": {"TEA-001"},
		"name": {"乌龙 500ml"}, "barcode": {"6901234567890"},
		"quantity": {"7"}, "trackQuantity": {"1"}, "costPrice": {"21.00"}, "status": {"active"},
	})
	if rec.Code != 200 {
		t.Fatalf("新建货行应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}

	var row struct {
		ID       string
		Quantity int
		Cost     *float64 `gorm:"column:cost_price"`
	}
	if err := f.db.Raw("SELECT id, quantity, cost_price FROM inventory_stocks "+
		"WHERE project_id = ? AND warehouse_id = ? AND sku_code = ?",
		f.projectID, sz.ID, "TEA-001").Scan(&row).Error; err != nil {
		t.Fatalf("读新建的行失败: %v", err)
	}
	if row.ID == "" || row.Quantity != 7 {
		t.Fatalf("新建落库不对：%+v", row)
	}
	// 名称与条码归 SKU 主档：新建库存行时应同步建档。
	var sku struct {
		Name    string
		Barcode string
	}
	if err := f.db.Raw("SELECT name, barcode FROM inventory_skus WHERE project_id = ? AND sku_code = ?",
		f.projectID, "TEA-001").Scan(&sku).Error; err != nil {
		t.Fatalf("读 SKU 主档失败: %v", err)
	}
	if sku.Name != "乌龙 500ml" || sku.Barcode != "6901234567890" {
		t.Fatalf("SKU 主档未同步：%+v", sku)
	}
	if row.Cost == nil || *row.Cost != 21 {
		t.Fatalf("新建时提交的成本价 21.00 应落库，实际 %v", row.Cost)
	}

	// 成本不可手改：改名走主档（库存行不存名），成本走重估单。
	rec = postForm(engine, "/admin/inventory/stock/update", url.Values{
		"projectId": {f.projectID}, "id": {row.ID}, "remark": {"改备注"},
		"status": {"active"},
	})
	if rec.Code != 200 {
		t.Fatalf("改货行应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var after struct {
		Quantity int
	}
	if err := f.db.Raw("SELECT quantity FROM inventory_stocks WHERE id = ?", row.ID).
		Scan(&after).Error; err != nil {
		t.Fatalf("回读行失败: %v", err)
	}
	if after.Quantity != 7 {
		t.Fatalf("改货行后数量应仍为 7，实际 %d", after.Quantity)
	}

	rec = postForm(engine, "/admin/inventory/stock/status", url.Values{
		"projectId": {f.projectID}, "id": {row.ID}, "status": {"disabled"},
	})
	if rec.Code != 200 {
		t.Fatalf("启停应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var status string
	if err := f.db.Raw("SELECT status FROM inventory_stocks WHERE id = ?", row.ID).Scan(&status).Error; err != nil {
		t.Fatalf("回读状态失败: %v", err)
	}
	if status != "disabled" {
		t.Fatalf("启停后状态应为 disabled，实际 %q", status)
	}

	if _, err := f.inventory.CreateStock(context.Background(), &inventorydto.CreateStockReq{
		ProjectID: f.projectID, WarehouseID: sh.ID, SKUCode: "TEA-002", Quantity: 1, TrackQuantity: true,
	}); err != nil {
		t.Fatalf("建第二个仓的行失败: %v", err)
	}
	rec = httptestGet(engine, "/admin/inventory/skus?project="+f.projectID+"&warehouseId="+sz.ID)
	if rec.Code != 200 {
		t.Fatalf("带仓筛选应 200，实际 %d", rec.Code)
	}
	page := rec.Body.String()
	if !strings.Contains(page, "TEA-001") {
		t.Fatalf("按 SZ 筛后应只剩 SZ 的行，页面里没有 TEA-001")
	}
	if strings.Contains(page, "TEA-002") {
		t.Fatalf("按 SZ 筛后不该出现 SH 的行（TEA-002）")
	}

	if !strings.Contains(page, "TEA-001") {
		t.Fatalf("台账页不该隐藏停用行")
	}
}

func TestStockSKUsPageEmptyState(t *testing.T) {
	engine, f := newStockSKUsPageEngine(t)
	if engine == nil {
		return
	}
	rec := httptestGet(engine, "/admin/inventory/skus?project="+f.projectID)
	if rec.Code != 200 {
		t.Fatalf("空态页应 200，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "这个仓里还没有货") {
		t.Fatalf("空态页应有引导标题，实际：%s", rec.Body.String())
	}
}

var _ = httptest.NewRecorder

func TestInventoryStockActorFromSession(t *testing.T) {
	router, f := newStockSKUsPageEngine(t)
	if router == nil {
		return
	}
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	group := router.Group("/actor")
	group.Use(func(c *web.Ctx) { c.Set("user_id", int64(123)); c.Set("username", "仓管"); c.Next() })
	h := inventoryhttp.NewHandle(f.inventory)
	group.POST("/create", h.InventoryStockCreate)
	group.Group("").JSON().POST("/change", h.ChangeStock).OnSuccess(inventoryenums.MsgChangeSuccess)
	group.Group("").JSON().POST("/deduct", h.DeductStock).OnSuccess(inventoryenums.MsgDeductSuccess)
	rec := postForm(router, "/actor/create", url.Values{"projectId": {f.projectID}, "warehouseId": {wh.ID}, "skuCode": {"ACTOR"}, "quantity": {"3"}, "trackQuantity": {"1"}, "operatorId": {"666"}, "operatorName": {"其他人"}})
	if rec.Code != 200 {
		t.Fatalf("创建失败 %d %s", rec.Code, rec.Body.String())
	}
	for _, op := range []struct{ action, dir, reason string }{{"change", "in", "purchase_in"}, {"deduct", "out", "transfer_out"}} {
		r := postJSON(t, router, "/actor/"+op.action, map[string]any{
			"projectId": f.projectID, "warehouseId": wh.ID, "direction": op.dir, "operatorId": "666", "operatorName": "其他人", "reasonCode": op.reason,
			"lines": []map[string]any{{"skuCode": "ACTOR", "quantity": 1, "warehouseId": wh.ID}},
		})
		if r.Code != 200 {
			t.Fatalf("库存操作 %s 失败 %d %s", op.action, r.Code, r.Body.String())
		}
	}
	var n int
	if err := f.db.Raw("SELECT COUNT(*) FROM inventory_stock_movements WHERE warehouse_id=? AND sku_code='ACTOR' AND operator_id='123' AND operator_name='仓管'", wh.ID).Row().Scan(&n); err != nil || n != 3 {
		t.Fatalf("流水未使用会话身份 %v %d", err, n)
	}
}
