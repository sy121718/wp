package purchasehttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type purchaseReturnDetailStub struct {
	purchasecontract.PurchaseService
	detailPage *purchasedto.PurchaseDetailPageResp
	panelResp  *purchasedto.OrderReturnsPanelResp
	returnResp *purchasedto.PurchaseReturnDetailResp
	gotReturn  string
}

func (s *purchaseReturnDetailStub) PurchaseDetailPage(_ context.Context, _ string, _ string,
	_ []projectcontract.ProjectResp, _ string) (*purchasedto.PurchaseDetailPageResp, error) {
	return s.detailPage, nil
}

func (s *purchaseReturnDetailStub) OrderReturnsPanel(_ context.Context, _, _ string) (*purchasedto.OrderReturnsPanelResp, error) {
	return s.panelResp, nil
}

func (s *purchaseReturnDetailStub) PurchaseReturnDetail(_ context.Context, _, returnID string) (*purchasedto.PurchaseReturnDetailResp, error) {
	s.gotReturn = returnID
	return s.returnResp, nil
}

func TestPurchaseReturnDetailDrawerAndPanelRender(t *testing.T) {
	stub := &purchaseReturnDetailStub{
		detailPage: &purchasedto.PurchaseDetailPageResp{
			SelectedProject: "proj-1",
			HasOrder:        true,
			Order:           purchasedto.PurchaseOrderViewResp{ID: "po-1", Code: "PO-100", Status: "received"},
			Receipts: []purchasedto.OrderReceiptItemView{{
				ID: "ri-1", ReceiptCode: "PO-100-R1", WarehouseName: "苏州仓",
				SKUCode: "SKU-A", Quantity: 5, UnitPrice: "10.00", BaseUnitCost: "93.60",
				BatchID: "batch-uuid-1", BatchNo: "B-20261226-001", ReceivedAt: "2026-12-26 10:00",
			}},
		},
		panelResp: &purchasedto.OrderReturnsPanelResp{
			SelectedProject: "proj-1",
			OrderID:         "po-1",
			AttachmentCount: 2,
			Returns: []purchasedto.OrderReturnView{{
				ID: "ret-1", ReturnNo: "RET-20261226", WarehouseID: "wh-1", WarehouseName: "苏州仓",
				Currency: "USD", BaseCurrency: "CNY", BaseTotal: 720, Reason: "质量不合格",
				OperatorName: "Alice", CreateTime: "2026-12-26 11:00",
			}},
		},
		returnResp: &purchasedto.PurchaseReturnDetailResp{
			ID: "ret-1", ReturnNo: "RET-20261226", OrderID: "po-1", OrderCode: "PO-100",
			SourceName: "北美供货商", WarehouseID: "wh-1", WarehouseName: "苏州仓",
			Currency: "USD", BaseCurrency: "CNY", OrigTotal: "100.00", HasOrigTotal: true,
			BaseTotal: "720.00", FXRate: "7.2", Reason: "质量不合格：外箱受潮",
			OperatorName: "Alice", CreateTime: "2026-12-26 11:00",
			Attachments: []purchasedto.ReturnAttachmentView{
				{ID: 101, FileName: "damage.jpg", URL: "/uploads/damage.jpg", IsImage: true},
				{ID: 102, FileName: "report.pdf", URL: "/uploads/report.pdf", IsImage: false},
			},
			Items: []purchasedto.PurchaseReturnDetailItemView{{
				ID: "rti-1", SKUCode: "SKU-A", Quantity: 4,
				ReceiptItemID: "ri-001", SourceBatchID: "batch-uuid-1", SourceBatchNo: "B-20261226-001",
				UnitCost: "180.00", BaseAmount: "720.00",
			}},
		},
	}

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
			if method == http.MethodGet && path == "/admin/purchases/returns/detail" {
				return &pageview.Resource{URL: path}
			}
			return nil
		},
		CanAccess: func(_ *web.Ctx, _ string, _ string) bool { return true },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	h := NewHandle(stub, PurchasePagePorts{Projects: purchaseProjectsStub{}})
	r.GET("/admin/inventory/purchases/detail", h.PurchaseDetailPage)
	r.GET("/admin/inventory/purchases/detail/returns", h.PurchaseReturnsFragment).Fragment()
	r.GET("/admin/purchases/returns/detail", h.PurchaseReturnDetail).Fragment()
	if err := r.Group("/admin/inventory/purchases").BindViews(); err != nil {
		t.Fatalf("BindViews purchases: %v", err)
	}
	if err := r.Group("/admin/purchases/returns/detail").BindViews(); err != nil {
		t.Fatalf("BindViews returns detail: %v", err)
	}

	// 1. 采购退货只读详情抽屉渲染
	recDetail := httptest.NewRecorder()
	r.ServeHTTP(recDetail, httptest.NewRequest(http.MethodGet, "/admin/purchases/returns/detail?project=proj-1&id=ret-1", nil))
	if recDetail.Code != http.StatusOK {
		t.Fatalf("退货详情抽屉期望 200，实际 %d: %s", recDetail.Code, recDetail.Body.String())
	}
	if stub.gotReturn != "ret-1" {
		t.Fatalf("returnID 未透传: %q", stub.gotReturn)
	}
	detailBody := recDetail.Body.String()
	for _, want := range []string{
		`data-drawer-fragment`,
		`data-drawer-readonly`,
		`RET-20261226`,
		`PO-100`,
		`苏州仓`,
		`USD 100.00`,
		`CNY 720.00`,
		`7.2`,
		`质量不合格：外箱受潮`,
		`/uploads/damage.jpg`,
		`report.pdf`,
		`SKU-A`,
		`ri-001`,
		`B-20261226-001`,
		`180.00`,
	} {
		if !strings.Contains(detailBody, want) {
			t.Errorf("退货详情抽屉缺少 %q\nbody=%s", want, detailBody)
		}
	}

	// 2. 退货记录面板包含仓库列与「查看详情」抽屉入口
	recPanel := httptest.NewRecorder()
	r.ServeHTTP(recPanel, httptest.NewRequest(http.MethodGet, "/admin/inventory/purchases/detail/returns?project=proj-1&id=po-1", nil))
	if recPanel.Code != http.StatusOK {
		t.Fatalf("退货面板期望 200，实际 %d: %s", recPanel.Code, recPanel.Body.String())
	}
	panelBody := recPanel.Body.String()
	for _, want := range []string{
		`RET-20261226`,
		`苏州仓`,
		`/admin/purchases/returns/detail?project=proj-1&amp;id=ret-1`,
		`查看详情`,
	} {
		if !strings.Contains(panelBody, want) {
			t.Errorf("退货面板缺少 %q\nbody=%s", want, panelBody)
		}
	}

	// 3. 采购单详情页收货明细展示入库批次
	recPO := httptest.NewRecorder()
	r.ServeHTTP(recPO, httptest.NewRequest(http.MethodGet, "/admin/inventory/purchases/detail?project=proj-1&id=po-1", nil))
	if recPO.Code != http.StatusOK {
		t.Fatalf("采购单详情页期望 200，实际 %d: %s", recPO.Code, recPO.Body.String())
	}
	poBody := recPO.Body.String()
	for _, want := range []string{`PO-100-R1`, `B-20261226-001`, `93.60`} {
		if !strings.Contains(poBody, want) {
			t.Errorf("采购单详情页收货明细缺少 %q", want)
		}
	}
}
