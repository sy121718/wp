package inventoryhttp

import (
	"bytes"
	"context"
	inventoryservice "go_wp/internal/module/inventory/service"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type inventoryHighFreqSpy struct {
	*inventoryservice.Service

	batchReq    *inventorydto.BatchChangeStockReq
	batchErr    error
	exportQuery *inventorydto.StockSKUExportQuery
	exportRows  []inventorydto.StockSKUExportRow
	exportErr   error
	skuRows     []inventorydto.StockSKURowResp
	reasons     []*inventorydto.ReasonResp
	stockOpts   []*inventorydto.TransferStockOptionResp
	outbound    *inventorydto.OutboundOrderResp
	warehouses  []*inventorydto.WarehouseResp
	importPrev  *inventorydto.StockImportPreviewResp
}

func (s *inventoryHighFreqSpy) BatchChangeStock(_ context.Context, req *inventorydto.BatchChangeStockReq) (*inventorydto.StockChangeResp, error) {
	s.batchReq = req
	if s.batchErr != nil {
		return nil, s.batchErr
	}
	return &inventorydto.StockChangeResp{BatchID: "batch-1", Direction: req.Direction}, nil
}

func (s *inventoryHighFreqSpy) ExportWarehouseSKUs(_ context.Context, _ string, req *inventorydto.StockSKUExportQuery) ([]inventorydto.StockSKUExportRow, error) {
	s.exportQuery = req
	if s.exportErr != nil {
		return nil, s.exportErr
	}
	return s.exportRows, nil
}

func (s *inventoryHighFreqSpy) ListStockSKURows(_ context.Context, _ *inventorydto.ListWarehouseSKUReq) ([]inventorydto.StockSKURowResp, error) {
	return s.skuRows, nil
}

func (s *inventoryHighFreqSpy) ListStockSKURowsByIDs(_ context.Context, _ string, _ []string) ([]inventorydto.StockSKURowResp, error) {
	return s.skuRows, nil
}

func (s *inventoryHighFreqSpy) ListStockSKURowsPage(_ context.Context, _ *inventorydto.ListWarehouseSKUReq) (*inventorydto.StockSKUPageResult, error) {
	return &inventorydto.StockSKUPageResult{Rows: s.skuRows, Total: int64(len(s.skuRows)), Page: 1, Limit: 20}, nil
}

func (s *inventoryHighFreqSpy) ListReasons(_ context.Context, _ *inventorydto.ListReasonReq) ([]*inventorydto.ReasonResp, error) {
	return s.reasons, nil
}

func (s *inventoryHighFreqSpy) ListWarehouses(_ context.Context, _ *inventorydto.ListWarehouseReq) ([]*inventorydto.WarehouseResp, error) {
	return s.warehouses, nil
}

func (s *inventoryHighFreqSpy) ListTransferStockOptions(_ context.Context, _ *inventorydto.TransferStockOptionReq) ([]*inventorydto.TransferStockOptionResp, error) {
	return s.stockOpts, nil
}

func (s *inventoryHighFreqSpy) GetOutboundOrder(_ context.Context, _ *inventorydto.OutboundOrderIDReq) (*inventorydto.OutboundOrderResp, error) {
	return s.outbound, nil
}

func (s *inventoryHighFreqSpy) ParseStockImportAttachment(_ context.Context, _, _ string, _ int64) (*inventorydto.StockImportPreviewResp, error) {
	return s.importPrev, nil
}

func TestInventoryStockSKUsMultiSheetExport(t *testing.T) {
	cost := 12.5
	spy := &inventoryHighFreqSpy{
		exportRows: []inventorydto.StockSKUExportRow{
			{
				ID: "s1", WarehouseID: "w1", WarehouseCode: "SZ", WarehouseName: "深圳主仓",
				SKUCode: "SKU-001", Name: "=cmd|danger", TrackQuantity: true, Quantity: 20, ReservedQuantity: 5, AvailableQuantity: 15, CostPrice: &cost,
			},
			{
				ID: "s2", WarehouseID: "w2", WarehouseCode: "SH", WarehouseName: "上海/分仓:A*B",
				SKUCode: "SKU-002", Name: "乌龙茶", TrackQuantity: true, Quantity: 30, ReservedQuantity: 0, AvailableQuantity: 30,
			},
			{
				ID: "s3", WarehouseID: "w3", WarehouseCode: "SH2", WarehouseName: "上海/分仓:A*B",
				SKUCode: "SKU-003", Name: "白茶", TrackQuantity: false, Quantity: 0, ReservedQuantity: 0, AvailableQuantity: 0,
			},
		},
	}

	router := web.New(nil)
	pageview.InstallOnRouter(router)
	h := newInventoryTestHandle(spy, InventoryPagePorts{Projects: &inventoryPageRenderProjects{}})
	router.Stream().GET("/admin/inventory/skus/export", web.NoStore, h.InventoryStockSKUsExport)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/admin/inventory/skus/export?project=project-1&warehouseId=w1&warehouseId=w2&fields=skuCode,name,quantity,availableQuantity&format=xlsx", nil)
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Fatalf("Content-Type 应为 xlsx，实际 %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control 应含 no-store，实际 %q", cc)
	}
	if spy.exportQuery == nil || len(spy.exportQuery.WarehouseIDs) != 2 {
		t.Fatalf("多选 warehouseId 未透传: %+v", spy.exportQuery)
	}

	book, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("无法解析导出的 xlsx: %v", err)
	}
	defer func() { _ = book.Close() }()

	sheets := book.GetSheetList()
	if len(sheets) != 3 {
		t.Fatalf("期望 3 个仓库工作表，实际 %d: %v", len(sheets), sheets)
	}
	if sheets[0] != "深圳主仓" {
		t.Fatalf("第 1 个工作表名期望 深圳主仓，实际 %q", sheets[0])
	}
	if sheets[1] == sheets[2] {
		t.Fatalf("重名仓库应自动去重: %v", sheets)
	}

	rows0, err := book.GetRows(sheets[0])
	if err != nil || len(rows0) != 2 {
		t.Fatalf("深圳主仓工作表行数异常: rows=%v err=%v", rows0, err)
	}
	if len(rows0[0]) != 4 || rows0[0][0] != "SKU 编码" || rows0[0][3] != "可售" {
		t.Fatalf("表头列未按勾选字段过滤: %v", rows0[0])
	}
	if rows0[1][0] != "SKU-001" || !strings.HasPrefix(rows0[1][1], "'=cmd") || rows0[1][2] != "20" || rows0[1][3] != "15" {
		t.Fatalf("深圳主仓数据行或公式防护异常: %v", rows0[1])
	}

	rows2, err := book.GetRows(sheets[2])
	if err != nil || len(rows2) != 2 || rows2[1][2] != "∞" {
		t.Fatalf("无限库存行应导出 ∞: rows=%v err=%v", rows2, err)
	}
}

func TestInventoryStockBatchChangeAction(t *testing.T) {
	t.Run("JSON 提交成功返回 Action 200", func(t *testing.T) {
		spy := &inventoryHighFreqSpy{}
		engine := inventoryFormEngine((newInventoryTestHandle(spy)).InventoryStockBatchChange)

		body := `{"projectId":"p1","direction":"out","reasonCode":"manual_out","sourceRef":"DOC-1","remark":"批量报损","attachmentIds":[11,12],"items":[{"stockId":"11111111-1111-4111-8111-111111111111","quantity":2}]}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/admin/inventory/form", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("期望 200，实际 %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("X-UI-Action") != "1" {
			t.Fatalf("Action 响应头缺失: %q", rec.Header().Get("X-UI-Action"))
		}
		if spy.batchReq == nil || spy.batchReq.Direction != "out" || len(spy.batchReq.AttachmentIDs) != 2 || len(spy.batchReq.Items) != 1 {
			t.Fatalf("绑定结果不匹配: %+v", spy.batchReq)
		}
	})

	t.Run("业务拒绝带 BlockedItems 返回 409 与定位明细", func(t *testing.T) {
		spy := &inventoryHighFreqSpy{
			batchErr: facing.WithBlockedItems(
				inventoryenums.Err(inventoryenums.ErrStockInsufficient),
				[]facing.BlockedItem{{ID: "st-1", Name: "SKU-LOW", ReasonKey: inventoryenums.ErrStockInsufficient}},
			),
		}
		engine := inventoryFormEngine((newInventoryTestHandle(spy)).InventoryStockBatchChange)

		body := `{"projectId":"p1","direction":"out","reasonCode":"manual_out","remark":"批量出库","items":[{"stockId":"11111111-1111-4111-8111-111111111111","quantity":99}]}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/admin/inventory/form", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(rec, req)

		if rec.Code != http.StatusConflict {
			t.Fatalf("期望 409，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			Code int `json:"code"`
			Data struct {
				Items []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("解析 Action 响应失败: %v", err)
		}
		if len(payload.Data.Items) != 1 || payload.Data.Items[0].ID != "st-1" || payload.Data.Items[0].Name != "SKU-LOW" {
			t.Fatalf("Action 错误明细未透出 SKU 定位: %s", rec.Body.String())
		}
	})
}

func TestInventoryTransferStockOptionsGroupingFields(t *testing.T) {
	spy := &inventoryHighFreqSpy{
		stockOpts: []*inventorydto.TransferStockOptionResp{
			{
				StockID: "st-1", ProductID: "prod-1", ProductName: "高山红茶", VariantLabel: "500g",
				Name: "高山红茶 / 500g", SKUCode: "TEA-500", VariantID: "var-1",
				Quantity: 10, ReservedQuantity: 2, AvailableQuantity: 8,
			},
		},
	}
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	h := newInventoryTestHandle(spy, InventoryPagePorts{})
	router.JSON().GET("/api/inventory/transfer/stock-options", h.InventoryTransferStockOptions)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/inventory/transfer/stock-options?warehouseId=w1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data []struct {
			StockID           string `json:"stockId"`
			ProductID         string `json:"productId"`
			ProductName       string `json:"productName"`
			VariantLabel      string `json:"variantLabel"`
			AvailableQuantity int    `json:"availableQuantity"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON 解析失败: %v", err)
	}
	if len(resp.Data) != 1 || resp.Data[0].ProductID != "prod-1" || resp.Data[0].ProductName != "高山红茶" ||
		resp.Data[0].VariantLabel != "500g" || resp.Data[0].AvailableQuantity != 8 {
		t.Fatalf("stock-options 分组字段不完整: %+v", resp.Data)
	}
}

func TestInventoryHighFreqTemplatesRender(t *testing.T) {
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	spy := &inventoryHighFreqSpy{
		warehouses: []*inventorydto.WarehouseResp{{ID: "w1", Code: "SZ", Name: "深圳主仓", Status: "active"}},
		reasons:    []*inventorydto.ReasonResp{{ID: "1", Code: "manual_in", Name: "手工入库", Direction: "in", Status: "active"}},
		skuRows: []inventorydto.StockSKURowResp{
			{ID: "11111111-1111-4111-8111-111111111111", WarehouseID: "w1", WarehouseName: "深圳主仓", WarehouseCode: "SZ", SKUCode: "SKU-A", Name: "红茶", TrackQuantity: true, QuantityText: "10", ReservedQuantity: 2, AvailableQuantity: 8, Status: "active"},
		},
		outbound: &inventorydto.OutboundOrderResp{
			ID: "out-1", CanShip: true, ReceiverName: "张三", ReceiverPhone: "13800138000", ReceiverAddress: "深圳市南山区科技园1号",
			Items: []*inventorydto.OutboundItemResp{{ID: "oi-1", ProductName: "红茶", VariantLabel: "500g", SKUCode: "SKU-A", Quantity: 2}},
		},
		importPrev: &inventorydto.StockImportPreviewResp{
			ProjectID: "project-1", WarehouseID: "w1", WarehouseCode: "SZ", WarehouseName: "深圳主仓", FileName: "stock.xlsx",
			TotalCount: 2, MatchedCount: 1, UnmatchedCount: 1,
			Rows: []inventorydto.StockImportPreviewRow{
				{Index: 1, RawSKU: "SKU-A", RawQuantity: 10, MatchedStockID: "s1", MatchedSKU: "SKU-A", CurrentQuantity: 8, Delta: 2},
				{Index: 2, RawSKU: "SKU-NEW", RawName: "新品", RawQuantity: 5},
			},
		},
	}

	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, _, _ string) bool { return true },
		Resource: func(_ *web.Ctx, path, _ string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	h := newInventoryTestHandle(spy, InventoryPagePorts{Projects: &inventoryPageRenderProjects{}})
	outH := &inventoryOutboundHandle{warehouse: spy, getOutboundOrder: spy.GetOutboundOrder, projects: &inventoryPageRenderProjects{}}
	router.GET("/admin/inventory/adjust/batch", h.InventoryBatchAdjustPage).Fragment()
	router.GET("/admin/inventory/skus", h.InventoryStockSKUsPage).Page()
	router.GET("/admin/inventory/outbound/ship-form", outH.OutboundShipForm).Fragment()
	router.GET("/admin/inventory/skus/batch-import/preview", h.InventoryStockImportPreview).Fragment()
	router.GET("/admin/inventory/transfers/new", h.InventoryTransferNewPage).Fragment()
	for _, prefix := range []string{
		"/admin/inventory/adjust/batch",
		"/admin/inventory/skus",
		"/admin/inventory/outbound/ship-form",
		"/admin/inventory/skus/batch-import/preview",
		"/admin/inventory/transfers/new",
	} {
		if err := router.Group(prefix).BindViews(); err != nil {
			t.Fatalf("BindViews(%s) 失败: %v", prefix, err)
		}
	}

	checks := []struct {
		name  string
		url   string
		wants []string
	}{
		{
			name:  "批量库存变动抽屉",
			url:   "/admin/inventory/adjust/batch?project=project-1&ids=11111111-1111-4111-8111-111111111111",
			wants: []string{`data-write-builder="inventory-batch-adjust"`, `data-batch-adjust-form`, `data-batch-adjust-row`, `SKU-A`},
		},
		{
			name:  "SKU 列表导出与批量调整入口",
			url:   "/admin/inventory/skus?project=project-1",
			wants: []string{`data-export-url="/admin/inventory/skus/export"`, `data-bulk-drawer="ids"`, `/admin/inventory/adjust/batch`},
		},
		{
			name:  "发包抽屉增强",
			url:   "/admin/inventory/outbound/ship-form?projectId=project-1&id=out-1",
			wants: []string{`data-outbound-ship-form`, `data-outbound-id="out-1"`, `data-outbound-batch-wh`, `data-outbound-draft-banner`, `张三`, `13800138000`},
		},
		{
			name:  "导入预览未匹配定位",
			url:   "/admin/inventory/skus/batch-import/preview?projectId=project-1&warehouseId=w1&attachmentId=9",
			wants: []string{`data-import-summary`, `data-import-unmatched-next`, `data-import-unmatched`, `SKU-NEW`},
		},
		{
			name:  "调拨新建按商品分组批量选品",
			url:   "/admin/inventory/transfers/new?projectId=project-1",
			wants: []string{`data-transfer-batch-toggle`, `data-transfer-batch-panel`, `data-transfer-batch-search`, `data-transfer-batch-confirm`},
		},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 渲染失败 (%d): %s", tc.name, rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, w := range tc.wants {
				if !strings.Contains(body, w) {
					t.Errorf("%s 缺少 %q", tc.name, w)
				}
			}
		})
	}

	_ = projectcontract.PickSelected
}
