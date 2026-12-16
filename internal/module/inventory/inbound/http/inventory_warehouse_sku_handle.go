package inventoryhttp

import (
	"net/http"
	"net/url"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

const inventorySKUsPath = "/admin/inventory/skus"

const (
	stockSKUPageSize    = 50
	stockSKUMaxPageSize = 200
)

// InventoryStockSKUsPageTemplate 是仓库商品 SKU 列表页模板。
const InventoryStockSKUsPageTemplate = "admin/inventory/inventory_stock_skus.html"

// InventoryStockSKUNewPageTemplate 是仓库 SKU 新建页模板。
const InventoryStockSKUNewPageTemplate = "admin/inventory/drawers/inventory_stock_sku_new.html"

// InventoryStockSKUEditPageTemplate 是仓库 SKU 编辑页模板。
const InventoryStockSKUEditPageTemplate = "admin/inventory/drawers/inventory_stock_sku_edit.html"

// InventoryStockSKUsPage 渲染仓库商品 SKU 页。
func (h *Handle) InventoryStockSKUsPage(c *web.Ctx) {
	query, err := binding.ParseQuery[inventorydto.StockSKUPageReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	data, err := h.stockSKUsData(c, query)
	if err != nil {
		pageview.RenderPage(c, InventoryStockSKUsPageTemplate, inventoryPageErrorData(c, inventoryMetaStockSKUs, err))
		return
	}
	pageview.RenderPage(c, InventoryStockSKUsPageTemplate, data)
}

func (h *Handle) stockSKUsData(c *web.Ctx, query *inventorydto.StockSKUPageReq) (*inventorydto.StockSKUListPageResp, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.ProjectID, projects)
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, err
	}
	page, limit := inventoryPageWindow(query.Page, query.Limit)
	warehouseIDs := uniqueInventoryStrings(query.WarehouseID, query.WarehouseIDs)
	rows := []inventorydto.StockSKURowResp{}
	var total int64
	if selected != "" {
		res, serr := h.svc.ListStockSKURowsPage(ctx, &inventorydto.ListWarehouseSKUReq{
			ProjectID:    selected,
			WarehouseIDs: warehouseIDs,
			Keyword:      strings.TrimSpace(query.Keyword),
			Status:       strings.TrimSpace(query.Status),
			ProductID:    strings.TrimSpace(query.ProductID),
			Page:         page,
			Size:         limit,
		})
		if serr != nil {
			return nil, serr
		}
		rows, total, page, limit = res.Rows, res.Total, res.Page, res.Limit
	}

	pg := stockSKUsPagination(selected, query, warehouseIDs, total, page, limit)
	resp := &inventorydto.StockSKUListPageResp{
		Projects:         projectOptions(projects),
		SelectedProject:  selected,
		Warehouses:       warehouses,
		Rows:             rows,
		FilterWarehouse:  singleInventoryString(warehouseIDs),
		FilterWarehouses: warehouseIDs,
		FilterKeyword:    strings.TrimSpace(query.Keyword),
		FilterStatus:     strings.TrimSpace(query.Status),
		FilterProductID:  strings.TrimSpace(query.ProductID),
		StatusOptions:    stockStatusOptions(),
		ListQuery:        binding.ListQuery(c, inventorySKUBackKeys...),
		Pagination:       pg,
	}
	resp.HasFilter = resp.ComputeHasFilter()
	return resp, nil
}

func stockSKUsPagination(selected string, query *inventorydto.StockSKUPageReq, warehouseIDs []string, total int64, page, limit int) pagination.Page {
	qVals := url.Values{}
	if selected != "" {
		qVals.Set("project", selected)
	}
	for _, wh := range warehouseIDs {
		qVals.Add("warehouseId", wh)
	}
	if kw := strings.TrimSpace(query.Keyword); kw != "" {
		qVals.Set("keyword", kw)
	}
	if st := strings.TrimSpace(query.Status); st != "" {
		qVals.Set("status", st)
	}
	if pid := strings.TrimSpace(query.ProductID); pid != "" {
		qVals.Set("productId", pid)
	}
	return pagination.Page{
		Total: total, Page: page, Limit: limit,
		Base: reqparams.FilterBaseURLValues(inventorySKUsPath, qVals),
	}
}

// stockSKUFormPage 取工程、仓库上下文，供仓库 SKU 新建 / 编辑页共用。
func (h *Handle) stockSKUFormPage(c *web.Ctx) (*inventorydto.StockSKUFormPageResp, string, string, string, string) {
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		inventoryFail(c, err)
		return nil, "", "", "", ""
	}
	query, qerr := binding.ParseQuery[inventorydto.StockSKUPageReq](c)
	if qerr != nil {
		pageview.FailParam(c, "inventory")
		return nil, "", "", "", ""
	}
	selected := projectcontract.PickSelected(query.ProjectID, projects)
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return nil, "", "", "", ""
	}
	whSingle := ""
	if whs := uniqueInventoryStrings(query.WarehouseID, query.WarehouseIDs); len(whs) > 0 {
		whSingle = whs[0]
	}
	return &inventorydto.StockSKUFormPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		StatusOptions:   stockStatusOptions(),
		ListQuery:       binding.ListQuery(c, inventorySKUBackKeys...),
	}, selected, strings.TrimSpace(query.ID), whSingle, strings.TrimSpace(query.SKU)
}

// InventoryStockSKUNewPage 渲染仓库 SKU 新建抽屉片段。
func (h *Handle) InventoryStockSKUNewPage(c *web.Ctx) {
	d, _, _, _, _ := h.stockSKUFormPage(c)
	if d == nil {
		return
	}
	pageview.RenderFragment(c, InventoryStockSKUNewPageTemplate, d)
}

// InventoryStockSKUEditPage 渲染仓库 SKU 编辑页：行事实由仓库 SKU 详情读口给出。
func (h *Handle) InventoryStockSKUEditPage(c *web.Ctx) {
	d, selected, id, warehouseID, sku := h.stockSKUFormPage(c)
	if d == nil {
		return
	}
	if id == "" || warehouseID == "" || sku == "" {
		pageview.FailParam(c, "inventory")
		return
	}
	// 行事实复用列表读口：展示文案只由 service 算一次，控制器不另写一份。
	rows, err := h.svc.ListStockSKURows(c.Request().Context(), &inventorydto.ListWarehouseSKUReq{
		ProjectID: selected, WarehouseID: warehouseID, Keyword: sku,
	})
	if err != nil {
		inventoryFail(c, err)
		return
	}
	for _, row := range rows {
		if row.ID == id {
			d.IsEdit = true
			d.HasRow = true
			d.Row = row
			pageview.RenderFragment(c, InventoryStockSKUEditPageTemplate, d)
			return
		}
	}
	inventoryFail(c, inventoryenums.Err(inventoryenums.ErrStockNotFound))
}

func (h *Handle) InventoryStockCreate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.WarehouseSKUFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.svc.CreateStock(c.Request().Context(), form.CreateReq()); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *Handle) InventoryStockUpdate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.WarehouseSKUFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.svc.UpdateStock(c.Request().Context(), form.UpdateReq()); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *Handle) InventoryStockStatus(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.StockStatusFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.svc.UpdateStockStatus(c.Request().Context(), form.StatusReq()); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

// InventoryStockBulkAlertThreshold 批量设置选中仓库库存行对应 SKU 的低库存预警阈值。
func (h *Handle) InventoryStockBulkAlertThreshold(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.BulkStockAlertThresholdReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.BulkUpdateStockAlertThreshold(c.Request().Context(), form); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

// stockStatusOptions 只交值与顺序；标签由模板按请求语言取词。
func stockStatusOptions() []inventorydto.OptionResp {
	return []inventorydto.OptionResp{
		{Value: inventoryenums.StatusActive},
		{Value: inventoryenums.StatusDisabled},
	}
}
