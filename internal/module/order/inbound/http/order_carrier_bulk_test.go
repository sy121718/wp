package orderhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type orderCarrierProjectStub struct {
	projectcontract.ProjectLister
	id string
}

func (p orderCarrierProjectStub) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: p.id, Name: "默认工程"}}, nil
}

type orderCarrierBulkStub struct {
	ordercontract.OrderService
	carriers      []*orderdto.CarrierResp
	lastStatusReq *orderdto.CarrierBulkStatusReq
	lastDeleteReq *orderdto.CarrierBulkDeleteReq
	bulkDeleteErr error
}

func (s *orderCarrierBulkStub) ListCarriers(context.Context, *orderdto.ListCarrierReq) ([]*orderdto.CarrierResp, error) {
	return s.carriers, nil
}

func (s *orderCarrierBulkStub) BulkUpdateCarrierStatus(_ context.Context, req *orderdto.CarrierBulkStatusReq) (int64, error) {
	if len(req.IDs) == 0 {
		return 0, orderenums.Err(orderenums.ErrInvalidParam)
	}
	s.lastStatusReq = req
	return int64(len(req.IDs)), nil
}

func (s *orderCarrierBulkStub) BulkDeleteCarriers(_ context.Context, req *orderdto.CarrierBulkDeleteReq) error {
	if s.bulkDeleteErr != nil {
		return s.bulkDeleteErr
	}
	if len(req.IDs) == 0 {
		return orderenums.Err(orderenums.ErrInvalidParam)
	}
	s.lastDeleteReq = req
	return nil
}

func TestOrderCarriersBulkHandlersAndTemplate(t *testing.T) {
	proj := "11111111-1111-1111-1111-111111111111"
	stub := &orderCarrierBulkStub{
		carriers: []*orderdto.CarrierResp{
			{ID: "c1", Code: "SF", Name: "顺丰", Status: "active", NextStatus: "disabled"},
			{ID: "c2", Code: "YTO", Name: "圆通", Status: "disabled", NextStatus: "active"},
		},
	}

	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(e)
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == "POST" && (path == "/admin/order-carriers/bulk-delete" || path == "/admin/order-carriers/bulk-status") {
				return &pageview.Resource{Title: "管理承运商"}
			}
			return nil
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodPost && (path == "/api/order/carrier/create" || path == "/api/order/carrier/update" || path == "/admin/order-carriers/bulk-delete" || path == "/admin/order-carriers/bulk-status")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})

	h := NewHandle(stub, OrderPagePorts{Projects: orderCarrierProjectStub{id: proj}})
	e.GET("/admin/order-carriers", h.OrderCarriersPage)
	if err := e.Group("/admin/order-carriers").BindViews(); err != nil {
		t.Fatal(err)
	}
	e.Group("").SuccessFragment().POST("/admin/order-carriers/bulk-status", h.OrderCarriersBulkStatus).OnSuccess(orderenums.OkCarrierSaved, "承运商已保存。")
	e.POST("/admin/order-carriers/bulk-delete", h.OrderCarriersBulkDelete)

	recPage := httptest.NewRecorder()
	e.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/order-carriers?project="+proj, nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("承运商列表渲染状态 %d: %s", recPage.Code, recPage.Body.String())
	}
	body := recPage.Body.String()
	for _, want := range []string{
		`data-check-all`,
		`method="post" action="/admin/order-carriers/bulk-status"`,
		`action="/admin/order-carriers/bulk-delete"`, `data-write-include="carriers-bulk-form:ids"`,
		`批量启用`, `批量停用`, `批量删除`,
		`任一承运商被历史发货单引用时，整批都不会删除。`,
		`form="carrier-toggle-c1" name="status" value="disabled"`,
		`form="carrier-toggle-c2" name="status" value="active"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("order_carriers 缺少 %q", want)
		}
	}

	post := func(path string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	recSt := post("/admin/order-carriers/bulk-status", url.Values{"projectId": {proj}, "ids": {"c1", "c2"}, "status": {"disabled"}})
	if recSt.Code != http.StatusOK || stub.lastStatusReq == nil || stub.lastStatusReq.Status != "disabled" || len(stub.lastStatusReq.IDs) != 2 {
		t.Fatalf("批量启停失败: code=%d req=%+v body=%s", recSt.Code, stub.lastStatusReq, recSt.Body.String())
	}

	recDel := post("/admin/order-carriers/bulk-delete", url.Values{"projectId": {proj}, "ids": {"c1"}})
	if recDel.Code != http.StatusOK || stub.lastDeleteReq == nil || len(stub.lastDeleteReq.IDs) != 1 {
		t.Fatalf("批量删除失败: code=%d req=%+v body=%s", recDel.Code, stub.lastDeleteReq, recDel.Body.String())
	}
}
