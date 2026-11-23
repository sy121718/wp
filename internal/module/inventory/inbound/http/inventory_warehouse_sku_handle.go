package inventoryhttp

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	pageview "go_wp/pkg/view"
)

const inventorySKUsPath = "/admin/inventory/skus"

const (
	stockSKUPageSize    = 50
	stockSKUMaxPageSize = 200
)

// InventoryStockSKUsPageTemplate 是仓库商品 SKU 列表页模板。
const InventoryStockSKUsPageTemplate = "admin/inventory/inventory_stock_skus.html"

// InventoryStockSKUNewPageTemplate 是仓库 SKU 新建页模板。
const InventoryStockSKUNewPageTemplate = "admin/inventory/inventory_stock_sku_new.html"

// InventoryStockSKUEditPageTemplate 是仓库 SKU 编辑页模板。
const InventoryStockSKUEditPageTemplate = "admin/inventory/inventory_stock_sku_edit.html"

// InventoryStockSKUsPage 渲染仓库商品 SKU 页。
func (h *inventoryPageHandle) InventoryStockSKUsPage(c *gin.Context) {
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

func (h *inventoryPageHandle) stockSKUsData(c *gin.Context, query *inventorydto.StockSKUPageReq) (*inventorydto.StockSKUListPageResp, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(query.ProjectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, err
	}
	page, limit := inventoryPageWindow(query.Page, query.Limit)
	rows := []inventorydto.StockSKURowResp{}
	var total int64
	if selected != "" {
		filter := &inventorydto.ListWarehouseSKUReq{
			ProjectID:   selected,
			WarehouseID: strings.TrimSpace(query.WarehouseID),
			Keyword:     strings.TrimSpace(query.Keyword),
			Status:      strings.TrimSpace(query.Status),
		}

		if total, err = h.inventory.CountWarehouseSKUsByFilter(ctx, filter); err != nil {
			return nil, err
		}
		page = clampInventoryPage(page, limit, total)
		filter.Page, filter.Size = page, limit
		if rows, err = h.stockSKURows(ctx, filter); err != nil {
			return nil, err
		}
	}

	pg := pagination.Page{Total: total, Page: page, Limit: limit}
	pg.Base = reqparams.FilterBaseURL(inventorySKUsPath, map[string]string{
		"project":     selected,
		"warehouseId": query.WarehouseID,
		"keyword":     query.Keyword,
		"status":      query.Status,
	})
	return &inventorydto.StockSKUListPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		Rows:            rows,
		FilterWarehouse: strings.TrimSpace(query.WarehouseID),
		FilterKeyword:   strings.TrimSpace(query.Keyword),
		FilterStatus:    strings.TrimSpace(query.Status),
		StatusOptions:   stockStatusOptions(),
		ListQuery:       binding.ListQuery(c, inventorySKUBackKeys...),
		Pagination:      pg,
	}, nil
}

func (h *inventoryPageHandle) stockSKURows(ctx context.Context, filter *inventorydto.ListWarehouseSKUReq) ([]inventorydto.StockSKURowResp, error) {
	return h.inventory.ListStockSKURows(ctx, filter)
}

// stockSKUFormPage 取工程、仓库上下文，供仓库 SKU 新建 / 编辑页共用。
func (h *inventoryPageHandle) stockSKUFormPage(c *gin.Context) (*inventorydto.StockSKUFormPageResp, string, string, string, string) {
	projects, err := h.projects.List(c.Request.Context())
	if err != nil {
		inventoryFail(c, err)
		return nil, "", "", "", ""
	}
	query, qerr := binding.ParseQuery[inventorydto.StockSKUPageReq](c)
	if qerr != nil {
		pageview.FailParam(c, "inventory")
		return nil, "", "", "", ""
	}
	selected := strings.TrimSpace(query.ProjectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return nil, "", "", "", ""
	}
	return &inventorydto.StockSKUFormPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		StatusOptions:   stockStatusOptions(),
		ListQuery:       binding.ListQuery(c, inventorySKUBackKeys...),
	}, selected, strings.TrimSpace(query.ID), strings.TrimSpace(query.WarehouseID), strings.TrimSpace(query.SKU)
}

// InventoryStockSKUNewPage 渲染仓库 SKU 新建页。
func (h *inventoryPageHandle) InventoryStockSKUNewPage(c *gin.Context) {
	d, _, _, _, _ := h.stockSKUFormPage(c)
	if d == nil {
		return
	}
	pageview.RenderPage(c, InventoryStockSKUNewPageTemplate, d)
}

// InventoryStockSKUEditPage 渲染仓库 SKU 编辑页：行事实由仓库 SKU 详情读口给出。
func (h *inventoryPageHandle) InventoryStockSKUEditPage(c *gin.Context) {
	d, selected, id, warehouseID, sku := h.stockSKUFormPage(c)
	if d == nil {
		return
	}
	if id == "" || warehouseID == "" || sku == "" {
		pageview.FailParam(c, "inventory")
		return
	}
	// 行事实复用列表读口：展示文案只由 service 算一次，控制器不另写一份。
	rows, err := h.inventory.ListStockSKURows(c.Request.Context(), &inventorydto.ListWarehouseSKUReq{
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
			pageview.RenderPage(c, InventoryStockSKUEditPageTemplate, d)
			return
		}
	}
	inventoryFail(c, inventoryenums.Err(inventoryenums.ErrStockNotFound))
}

func (h *inventoryPageHandle) InventoryStockCreate(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.WarehouseSKUFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.inventory.CreateStock(c.Request.Context(), form.CreateReq()); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryPageHandle) InventoryStockUpdate(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.WarehouseSKUFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.inventory.UpdateStock(c.Request.Context(), form.UpdateReq()); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryPageHandle) InventoryStockStatus(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.StockStatusFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.inventory.UpdateStockStatus(c.Request.Context(), form.StatusReq()); err != nil {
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
