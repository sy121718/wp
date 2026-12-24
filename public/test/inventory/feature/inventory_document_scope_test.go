package feature

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	mediarender "go_wp/internal/module/media/render"
	mediaservice "go_wp/internal/module/media/service"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestReturnInboundDetailAndRevaluationProjectScope(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	other, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "退货专用工程"})
	if err != nil {
		t.Fatal(err)
	}
	if err := casbin.InitCasbin(f.db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = casbin.Close() })
	for _, rule := range [][]string{{"812", "/admin/inventory/return-inbound", "GET", "inventory:return_inbound"}, {"812", "/api/inventory/stock/change", "POST", "inventory:stock_change"}} {
		if _, err := casbin.GetEnforcer().AddPolicy(rule); err != nil {
			t.Fatal(err)
		}
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(templateRoot(), true))
	pageview.InstallOnRouter(engine)
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Set("user_id", int64(812)); c.Next() })
	p := &platform.Platform{DB: f.db, Router: engine, API: engine.Group("/api"), AdminPages: engine.Group("/admin")}
	m := inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{Platform: p, Projects: f.projects, Products: f.products, Media: mediaservice.NewService(f.db, mediarender.Renderer{})})
	m.Setup()
	for _, prefix := range []string{"/admin/inventory/return-inbound/detail", "/admin/inventory/cost-reval/new"} {
		if err := engine.Group(prefix).BindViews(); err != nil {
			t.Fatal(err)
		}
	}
	wh := seedWarehouse(t, f.db, other.ID, "R1", true, 1)
	seedStock(t, f.db, other.ID, wh, "RETURN-1", 4, 0)
	voucher := f.voucher(t)
	id, err := m.Service.CreateReturnInboundDraft(ctx, &inventorycontract.ReturnInboundDraft{ProjectID: other.ID, SourceRef: "RETURN-ORDER", Lines: []inventorycontract.ReturnInboundLine{{SKUCode: "RETURN-1", Quantity: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	q := &inventorydto.OutboundOrderIDReq{ProjectID: other.ID, ID: id}
	draft, err := m.Service.GetReturnInboundOrder(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	req := &inventorydto.ReceiveReturnInboundReq{ProjectID: other.ID, ID: id, LineItemID: []string{draft.Items[0].ID}, LineQuantity: []string{"2"}, LineDisposition: []string{"scrap"}, AttachmentIDs: []int64{0}}
	if _, err := m.Service.ReceiveReturnInbound(ctx, req); err == nil {
		t.Fatal("无效凭证不应验收")
	}
	req.AttachmentIDs = []int64{voucher}
	if _, err := m.Service.ReceiveReturnInbound(ctx, req); err != nil {
		t.Fatal(err)
	}
	detail := func(pid string) (int, string) {
		r := httptestGet(engine, "/admin/inventory/return-inbound/detail?projectId="+pid+"&id="+id)
		return r.Code, r.Body.String()
	}
	if code, body := detail(other.ID); code != 200 || !strings.Contains(body, draft.Code) || !strings.Contains(body, "RETURN-1") || !strings.Contains(body, "报废") || strings.Contains(body, "<form") {
		t.Fatalf("退货只读详情：%d %.1000s", code, body)
	}
	if code, body := detail(f.projectID); code != 404 || strings.Contains(body, draft.Code) {
		t.Fatalf("退货详情跨工程：%d %.200s", code, body)
	}
	fields := url.Values{"projectId": {other.ID}, "warehouseId": {wh}, "skuCode": {"RETURN-1"}}
	r := httptestGet(engine, "/admin/inventory/cost-reval/new?"+fields.Encode())
	if r.Code != 200 || !strings.Contains(r.Body.String(), `name="projectId" value="`+other.ID+`"`) {
		t.Fatalf("重估抽屉：%d %.640s", r.Code, r.Body.String())
	}
	fields.Set("reason", "盘点")
	fields.Set("afterCost", "20")
	fields.Set("attachmentIds", "0")
	submit := func() int { return postForm(engine, "/admin/inventory/cost-reval", fields).Code }
	if code := submit(); code != 400 {
		t.Fatalf("无效凭证重估：%d", code)
	}
	fields.Set("attachmentIds", strconv.FormatInt(voucher, 10))
	fields.Set("projectId", f.projectID)
	if code := submit(); code != 404 {
		t.Fatalf("跨工程重估：%d", code)
	}
	fields.Set("projectId", other.ID)
	if code := submit(); code != 200 {
		t.Fatalf("有效凭证重估：%d", code)
	}
	var cost float64
	if err := f.db.Table("inventory_stocks").Where("warehouse_id = ? AND project_id = ?", wh, other.ID).Select("cost_price").Scan(&cost).Error; err != nil || cost != 20 {
		t.Fatalf("重估未生效：%v %v", cost, err)
	}
}
