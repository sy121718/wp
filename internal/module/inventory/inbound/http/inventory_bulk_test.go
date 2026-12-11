package inventoryhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
)

type inventoryBulkSpy struct {
	inventorycontract.InventoryService
	delReasonsReq  *inventorydto.DeleteReasonsReq
	delSKUsReq     *inventorydto.BulkDeleteSKUReq
	alertReq       *inventorydto.BulkStockAlertThresholdReq
	approveBulkReq *inventorydto.TransferBulkReq
	cancelBulkReq  *inventorydto.TransferBulkReq
	skuList        []*inventorydto.SKUResp
	err            error
}

func (s *inventoryBulkSpy) BulkDeleteReasons(_ context.Context, req *inventorydto.DeleteReasonsReq) (int, int, error) {
	s.delReasonsReq = req
	if s.err != nil {
		return 0, 0, s.err
	}
	return len(req.IDs), 0, nil
}

func (s *inventoryBulkSpy) BulkDeleteSKUs(_ context.Context, req *inventorydto.BulkDeleteSKUReq) (int, int, error) {
	s.delSKUsReq = req
	if s.err != nil {
		return 0, 0, s.err
	}
	return len(req.IDs), 0, nil
}

func (s *inventoryBulkSpy) BulkUpdateStockAlertThreshold(_ context.Context, req *inventorydto.BulkStockAlertThresholdReq) (int64, error) {
	s.alertReq = req
	if req.AlertThreshold < 0 {
		return 0, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if s.err != nil {
		return 0, s.err
	}
	return int64(len(req.IDs)), nil
}

func (s *inventoryBulkSpy) BulkApproveTransfers(_ context.Context, req *inventorydto.TransferBulkReq) (int, int, error) {
	s.approveBulkReq = req
	if s.err != nil {
		return 0, 0, s.err
	}
	return len(req.IDs), 0, nil
}

func (s *inventoryBulkSpy) BulkCancelTransfers(_ context.Context, req *inventorydto.TransferBulkReq) (int, int, error) {
	s.cancelBulkReq = req
	if s.err != nil {
		return 0, 0, s.err
	}
	return len(req.IDs), 0, nil
}

func (s *inventoryBulkSpy) ListSKUs(_ context.Context, _ *inventorydto.ListSKUReq) (*inventorydto.SKUPageResp, error) {
	return &inventorydto.SKUPageResp{
		List:  s.skuList,
		Total: int64(len(s.skuList)),
		Page:  1,
	}, nil
}

func TestInventoryBulkHandlers(t *testing.T) {
	t.Run("reasons bulk delete 200 and 400", func(t *testing.T) {
		spy := &inventoryBulkSpy{}
		engine := inventoryFormEngine((&Handle{svc: spy}).InventoryReasonsBulkDelete)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}, "ids": {"1", "2", "1"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("reasons bulk delete 期望 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		if spy.delReasonsReq == nil || len(spy.delReasonsReq.IDs) != 2 {
			t.Fatalf("期望去重后 2 个 id，实际 %+v", spy.delReasonsReq)
		}

		recEmpty := httptest.NewRecorder()
		reqEmpty := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}}.Encode()))
		reqEmpty.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(recEmpty, reqEmpty)
		if recEmpty.Code != http.StatusBadRequest {
			t.Fatalf("空选择期望 400，实际 %d", recEmpty.Code)
		}
	})

	t.Run("sku catalog bulk delete 200 and in-use 409/400", func(t *testing.T) {
		spy := &inventoryBulkSpy{}
		skuH := &skuCatalogHandle{svc: spy}
		engine := inventoryFormEngine(skuH.SKUCatalogBulkDelete)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}, "ids": {"SKU-A", "SKU-B"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("sku bulk delete 期望 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		if spy.delSKUsReq == nil || len(spy.delSKUsReq.IDs) != 2 {
			t.Fatalf("期望传 2 个 SKU，实际 %+v", spy.delSKUsReq)
		}

		spy.err = inventoryenums.Err(inventoryenums.ErrSKUInUse)
		recFail := httptest.NewRecorder()
		reqFail := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}, "ids": {"SKU-A"}}.Encode()))
		reqFail.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(recFail, reqFail)
		if recFail.Code < 400 {
			t.Fatalf("被引用 SKU 应拒绝，实际 %d", recFail.Code)
		}
	})

	t.Run("stock bulk alert threshold 200 and negative 400", func(t *testing.T) {
		spy := &inventoryBulkSpy{}
		engine := inventoryFormEngine((&Handle{svc: spy}).InventoryStockBulkAlertThreshold)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}, "ids": {"st-1", "st-2"}, "alertThreshold": {"15"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("批量预警阈值期望 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		if spy.alertReq == nil || spy.alertReq.AlertThreshold != 15 || len(spy.alertReq.IDs) != 2 {
			t.Fatalf("预警参数不匹配：%#v", spy.alertReq)
		}

		recNeg := httptest.NewRecorder()
		reqNeg := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}, "ids": {"st-1"}, "alertThreshold": {"-1"}}.Encode()))
		reqNeg.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engine.ServeHTTP(recNeg, reqNeg)
		if recNeg.Code != http.StatusBadRequest {
			t.Fatalf("负阈值期望 400，实际 %d", recNeg.Code)
		}
	})

	t.Run("transfers bulk approve and cancel", func(t *testing.T) {
		spy := &inventoryBulkSpy{}
		h := &Handle{transfers: spy}
		engineApprove := inventoryFormEngine(h.InventoryTransfersBulkApprove)
		recA := httptest.NewRecorder()
		reqA := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}, "ids": {"tr-1"}}.Encode()))
		reqA.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engineApprove.ServeHTTP(recA, reqA)
		if recA.Code != http.StatusOK || spy.approveBulkReq == nil || len(spy.approveBulkReq.IDs) != 1 {
			t.Fatalf("批量审批失败：code=%d req=%+v body=%s", recA.Code, spy.approveBulkReq, recA.Body.String())
		}

		engineCancel := inventoryFormEngine(h.InventoryTransfersBulkCancel)
		recC := httptest.NewRecorder()
		reqC := httptest.NewRequest(http.MethodPost, "/admin/inventory/form",
			strings.NewReader(url.Values{"projectId": {"p1"}, "ids": {"tr-1", "tr-2"}}.Encode()))
		reqC.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		engineCancel.ServeHTTP(recC, reqC)
		if recC.Code != http.StatusOK || spy.cancelBulkReq == nil || len(spy.cancelBulkReq.IDs) != 2 {
			t.Fatalf("批量取消失败：code=%d req=%+v body=%s", recC.Code, spy.cancelBulkReq, recC.Body.String())
		}
	})
}

func TestInventoryBulkTemplatesRenderCheckboxesAndBar(t *testing.T) {
	stub := &transferPageRenderStub{
		rows:  []*inventorydto.TransferRowResp{{ID: "tr-1", TransferNo: "TR-001", Status: "requested", FromCode: "A", ToCode: "B"}},
		total: 1,
	}
	router := newTransferPageRenderRouter(t, stub)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/inventory/transfers?project=project-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("调拨列表渲染失败：%d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`data-check-all`,
		`data-bulk-bar`,
		`hx-post="/admin/inventory/transfers/bulk-approve"`,
		`hx-post="/admin/inventory/transfers/bulk-cancel"`,
		`name="ids" value="tr-1"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("调拨列表模板缺少 %q", want)
		}
	}

	skuStub := &inventoryBulkSpy{skuList: []*inventorydto.SKUResp{{SKUCode: "SKU-01", Name: "Sample", Status: "active"}}}
	skuRouter := newInventoryPageTestRouter(t, &inventoryPageRenderStub{}, &inventoryPageRenderProjects{})
	skuH := &skuCatalogHandle{svc: skuStub, projects: &inventoryPageRenderProjects{}}
	skuRouter.GET("/admin/inventory/skus-catalog", skuH.InventorySKUCatalogPage)
	recSKU := httptest.NewRecorder()
	skuRouter.ServeHTTP(recSKU, httptest.NewRequest(http.MethodGet, "/admin/inventory/skus-catalog?project=project-1", nil))
	if recSKU.Code != http.StatusOK {
		t.Fatalf("SKU 目录页渲染失败：%d", recSKU.Code)
	}
	bodySKU := recSKU.Body.String()
	for _, want := range []string{
		`data-check-all`,
		`data-bulk-bar`,
		`hx-post="/admin/inventory/skus-catalog/bulk-delete"`,
		`name="ids" value="SKU-01"`,
	} {
		if !strings.Contains(bodySKU, want) {
			t.Errorf("SKU 目录模板缺少 %q", want)
		}
	}
}
