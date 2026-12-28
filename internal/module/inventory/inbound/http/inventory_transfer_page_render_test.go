package inventoryhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/casbin"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
)

type transferPageRenderStub struct {
	inventorycontract.InventoryService
	rows     []*inventorydto.TransferRowResp
	total    int64
	selected string
}

func (s *transferPageRenderStub) ListTransfers(context.Context, *inventorydto.ListTransferReq) ([]*inventorydto.TransferRowResp, error) {
	return s.rows, nil
}

func (s *transferPageRenderStub) ListTransfersPage(_ context.Context, req *inventorydto.ListTransferReq) (*inventorydto.TransferPageResp, error) {
	page, size := 1, 20
	if req != nil {
		s.selected = req.ProjectID
		if req.Page > 0 {
			page = req.Page
		}
		if req.Size > 0 {
			size = req.Size
		}
	}
	return &inventorydto.TransferPageResp{
		List:  s.rows,
		Total: s.total,
		Page:  pagination.ClampPage(page, size, s.total), Pagination: pagination.NewPage(s.total, page, size),
		Limit: size,
	}, nil
}

func (s *transferPageRenderStub) GetTransfer(_ context.Context, req *inventorydto.GetTransferReq) (*inventorydto.TransferDetailResp, error) {
	s.selected = req.ProjectID
	return &inventorydto.TransferDetailResp{Transfer: &inventorydto.TransferResp{
		TransferRowResp: inventorydto.TransferRowResp{
			ID: "1", TransferNo: "TR-0001", Status: "requested", Actions: inventorydto.TransferActions{CanReview: true, CanCancel: true}, FromWarehouseID: "wh-from", ToWarehouseID: "wh-to", FromCode: "SZ", ToCode: "SH", TotalQuantity: 2,
		},
	}}, nil
}

func warehouseRowLister(_ *web.Ctx, projectID string) ([]inventorydto.WarehouseRowResp, error) {
	if projectID == "" {
		return []inventorydto.WarehouseRowResp{}, nil
	}
	return []inventorydto.WarehouseRowResp{
		{ID: "wh-from", Status: "active", Code: "SZ", Name: "苏州仓"},
		{ID: "wh-disabled", Status: "disabled", Code: "BAD", Name: "停用仓"},
		{ID: "wh-to", Status: "active", Code: "SH", Name: "上海仓"},
	}, nil
}

type transferProjects struct{}

func (transferProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: "project-1", Name: "默认工程"}, {ID: "project-2", Name: "二号工程"}}, nil
}
func newTransferPageRenderRouter(t *testing.T, stub *transferPageRenderStub) *web.Router {
	t.Helper()
	router := newInventoryPageTestRouter(t, stub, transferProjects{})
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(*web.Ctx, string, string) bool { return true },
		Resource: func(_ *web.Ctx, path, _ string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	handle := NewHandle(nil, InventoryPagePorts{Projects: transferProjects{}, Transfers: stub, Warehouses: warehouseRowLister})
	router.GET("/admin/inventory/transfers",
		handle.InventoryTransfersPage)
	if err := router.Group("/admin/inventory/transfers").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router
}

func TestTransfersPageTemplateParses(t *testing.T) {
	router := newTransferPageRenderRouter(t, &transferPageRenderStub{})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/inventory/transfers?projectId=project-1", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("调拨页应 200（模板必须能解析），实际 %d：%s", rec.Code, clipBody(rec.Body.String()))
	}
	body := rec.Body.String()

	if !strings.Contains(body, "<title>调拨单") {
		t.Errorf(`页签标题应取自视图（缺 "<title>调拨单"）—— Title 漏了 view:"title" 会静默回落成品牌名`)
	}
	if strings.Contains(body, "<title>管理后台") {
		t.Errorf("标题退化成品牌名了（视图的 Title 没有摊平到 .title 键）")
	}
}

func TestTransfersPageApproveLinksToActionPage(t *testing.T) {
	stub := &transferPageRenderStub{
		total: 1,
		rows: []*inventorydto.TransferRowResp{{
			ID: "1", TransferNo: "TR-0001", Status: "requested", Actions: inventorydto.TransferActions{CanReview: true, CanCancel: true},
			FromCode: "SZ", ToCode: "SH", TotalQuantity: 2, ItemCount: 1,
		}},
	}
	router := newTransferPageRenderRouter(t, stub)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/inventory/transfers?projectId=project-2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("应 200，实际 %d：%s", rec.Code, clipBody(rec.Body.String()))
	}

	body := rec.Body.String()
	if stub.selected != "project-2" || !strings.Contains(body, "/inventory/transfers/new?projectId=project-2") || !strings.Contains(body, "/inventory/transfers/action/approve?projectId=project-2") {
		t.Fatalf("调拨列表或抽屉丢失请求工程 %s", stub.selected)
	}
	if !strings.Contains(body, "TR-0001") {
		t.Fatalf("调拨单号没有出现在页面上")
	}
	// 申请中的单：列表只给远程抽屉入口（data-drawer-src 打开宽抽屉）。
	if !strings.Contains(body, `data-drawer-src="/admin/inventory/transfers/action/approve?`) {
		t.Fatalf("申请中的单应给出「同意」动作抽屉入口")
	}
	if strings.Contains(body, "tpl-transfer-approve-") {
		t.Fatalf("列表页不该再挂本地「同意」抽屉模板")
	}
}

func TestTransferActionPageRendersWarehouses(t *testing.T) {
	stub := &transferPageRenderStub{total: 1}
	router := newTransferPageRenderRouter(t, stub)
	handle := NewHandle(nil, InventoryPagePorts{Projects: transferProjects{}, Transfers: stub, Warehouses: warehouseRowLister})
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	for _, p := range [][]string{
		{"1", "/admin/inventory/transfers/detail", "GET", "read"},
		{"2", "/api/inventory/transfer/approve", "POST", "approve"},
		{"3", "/admin/inventory/transfers/detail", "GET", "read"},
		{"3", "/api/inventory/transfer/approve", "POST", "approve"},
	} {
		if _, err := e.AddPolicy(p); err != nil {
			t.Fatal(err)
		}
	}
	var uid int64
	setupTransferActionDrawers(router.Group("/admin", func(c *web.Ctx) { c.Set("user_id", uid); c.Next() }), handle)
	if err := router.Group("/admin/inventory/transfers/action").BindViews(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		user   int64
		action string
		status int
	}{
		{1, "approve", http.StatusForbidden},
		{2, "approve", http.StatusForbidden},
		{3, "reject", http.StatusForbidden},
		{3, "cancel", http.StatusNotFound},
	} {
		uid = tc.user
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/inventory/transfers/action/"+tc.action+"?projectId=project-2&id=1", nil))
		if rec.Code != tc.status || stub.selected != "" || strings.Contains(rec.Body.String(), "TR-0001") {
			t.Fatalf("用户 %d 访问 %s 应在读取调拨单之前拒绝，实际 %d，工程 %q", uid, tc.action, rec.Code, stub.selected)
		}
	}
	uid = 3
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/inventory/transfers/action/approve?projectId=project-2&id=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("应 200，实际 %d：%s", rec.Code, clipBody(rec.Body.String()))
	}
	body := rec.Body.String()
	if stub.selected != "project-2" || !strings.Contains(body, `name="projectId" value="project-2"`) {
		t.Fatalf("调拨审批没有保留非默认工程 %s", stub.selected)
	}
	if strings.Contains(body, "wh-from") || strings.Contains(body, "wh-disabled") || strings.Count(body, "wh-to") != 1 {
		t.Errorf("调拨审批仅可选择同工程在用的非源仓 %s", body)
	}
}

func clipBody(s string) string {
	if len(s) <= 800 {
		return s
	}
	return s[:800] + "…"
}

func TestInventoryListQueryPreservesFilters(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/inventory/transfers?status=requested&status=pending&size=8&limit=5&ListQuery=bad", nil))
	transfer, err := binding.Query[inventorydto.ListTransferReq](c)
	if err != nil || transfer.ListQuery != "size=8&status=requested&status=pending" {
		t.Fatalf("调拨多选及分页错误 %+v %v", transfer, err)
	}
	c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/inventory/skus?warehouseId=1&warehouseId=2&productId=product", nil))
	stock, err := binding.Query[inventorydto.StockSKUPageReq](c)
	if err != nil || stock.ListQuery != "productId=product&warehouseId=1&warehouseId=2" {
		t.Fatalf("库存多仓及商品筛选错误 %+v %v", stock, err)
	}
	c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/inventory/movements?warehouseId=1&warehouseId=2&reasonCode=a&reasonCode=b", nil))
	movement, err := binding.Query[inventorydto.MovementPageReq](c)
	if err != nil || movement.ListQuery != "reasonCode=a&reasonCode=b&warehouseId=1&warehouseId=2" {
		t.Fatalf("库存流水筛选错误 %+v %v", movement, err)
	}
}
