package purchasehttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type purchaseBulkSpy struct {
	purchasecontract.PurchaseService
	bulkReq *purchasedto.PurchaseBulkCancelReq
	orders  []*purchasedto.PurchaseOrderResp
	sources []*purchasedto.SourceResp
	err     error
}

func (s *purchaseBulkSpy) BulkCancelPurchaseOrders(_ context.Context, req *purchasedto.PurchaseBulkCancelReq) error {
	s.bulkReq = req
	return s.err
}

func (s *purchaseBulkSpy) ListSources(_ context.Context, _ *purchasedto.ListSourceReq) ([]*purchasedto.SourceResp, error) {
	return s.sources, nil
}

func (s *purchaseBulkSpy) ListPurchaseOrdersPage(_ context.Context, _ *purchasedto.ListPurchaseOrderReq) (*purchasedto.PurchaseOrderPageResp, error) {
	return &purchasedto.PurchaseOrderPageResp{
		List:  s.orders,
		Total: int64(len(s.orders)),
		Page:  1,
		Limit: 100,
	}, nil
}

type purchaseProjectsStub struct{}

func (purchaseProjectsStub) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: "proj-1", Name: "Default"}}, nil
}

func purchaseTestRouter(t *testing.T, svc purchasecontract.PurchaseService) *web.Router {
	t.Helper()
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(r)
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == http.MethodGet && path == "/admin/inventory/purchases/receipt" {
				return &pageview.Resource{URL: path}
			}
			return nil
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodGet && path == "/admin/inventory/purchases/receipt" ||
				method == http.MethodPost && (path == "/api/inventory/purchase/update" || path == "/api/inventory/purchase/receipt")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	h := NewHandle(svc, PurchasePagePorts{Projects: purchaseProjectsStub{}})
	r.GET("/admin/inventory/purchases", h.PurchasesPage)
	r.GET("/admin/inventory/purchases/return-form", h.PurchaseReturnForm).Fragment()
	r.POST("/admin/inventory/purchases/bulk-cancel", h.PurchaseBulkCancel)
	if err := r.Group("/admin/inventory/purchases").BindViews(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPurchaseBulkCancelHandlerAndTemplate(t *testing.T) {
	spy := &purchaseBulkSpy{
		sources: []*purchasedto.SourceResp{{ID: "src-1", Code: "SUP", Name: "Supplier", Type: "external"}},
		orders:  []*purchasedto.PurchaseOrderResp{{ID: "po-1", Code: "PO-001", Status: "ordered", CanReceipt: true}},
	}
	r := purchaseTestRouter(t, spy)

	recPage := httptest.NewRecorder()
	r.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/inventory/purchases?project=proj-1", nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("采购列表渲染失败：%d: %s", recPage.Code, recPage.Body.String())
	}
	body := recPage.Body.String()
	for _, want := range []string{
		`data-check-all`,
		`data-bulk-bar`,
		`method="post" action="/admin/inventory/purchases/bulk-cancel"`,
		`name="ids" value="po-1"`,
		`/admin/inventory/purchases/receipt?project=proj-1&amp;id=po-1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("采购列表页缺少 %q", want)
		}
	}

	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/admin/inventory/purchases/bulk-cancel",
		strings.NewReader(url.Values{"projectId": {"proj-1"}, "ids": {"po-1", "po-2"}}.Encode()))
	reqOK.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("批量取消期望 200，实际 %d: %s", recOK.Code, recOK.Body.String())
	}
	if spy.bulkReq == nil || len(spy.bulkReq.IDs) != 2 {
		t.Fatalf("批量取消参数不匹配：%#v", spy.bulkReq)
	}

	spy.err = purchaseenums.Err(purchaseenums.ErrPurchaseOrderFrozen)
	recErr := httptest.NewRecorder()
	reqErr := httptest.NewRequest(http.MethodPost, "/admin/inventory/purchases/bulk-cancel",
		strings.NewReader(url.Values{"projectId": {"proj-1"}, "ids": {"po-frozen"}}.Encode()))
	reqErr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ServeHTTP(recErr, reqErr)
	if recErr.Code < 400 {
		t.Fatalf("冻结采购单批量取消应返回失败，实际 %d", recErr.Code)
	}
}
