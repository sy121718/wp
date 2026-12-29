package inventoryhttp

import (
	"context"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventoryservice "go_wp/internal/module/inventory/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

type stockActions interface {
	ListStocksBySKU(ctx context.Context, req *inventorydto.ListStockBySKUReq) (list []*inventorydto.StockResp, err error)
	ListStockSKURows(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) ([]inventorydto.StockSKURowResp, error)
	ListStockSKURowsPage(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (*inventorydto.StockSKUPageResult, error)
	BulkUpdateStockAlertThreshold(ctx context.Context, req *inventorydto.BulkStockAlertThresholdReq) (int64, error)
	ExportWarehouseSKUs(ctx context.Context, projectID string, req *inventorydto.StockSKUExportQuery) ([]inventorydto.StockSKUExportRow, error)
}

const inventorySKUsPath = "/admin/inventory/skus"

// InventoryStockSKUsPage 渲染仓库商品 SKU 页。
func (h *Handle) InventoryStockSKUsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.StockSKUPageReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.ProjectID, projects)
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, err
	}

	filter, hasFilter := inventoryservice.StockFilter(selected, query)
	rows := []inventorydto.StockSKURowResp{}
	var pg pagination.Page
	if selected != "" {
		res, serr := h.stock.ListStockSKURowsPage(ctx, filter)
		if serr != nil {
			return nil, serr
		}
		rows, pg = res.Rows, res.Pagination
	}

	resp := &inventorydto.StockSKUListPageResp{
		Projects:         projectOptions(projects),
		SelectedProject:  selected,
		Warehouses:       warehouses,
		Rows:             rows,
		FilterWarehouse:  filter.WarehouseID,
		FilterWarehouses: filter.WarehouseIDs,
		FilterKeyword:    filter.Keyword,
		FilterStatus:     filter.Status,
		FilterProductID:  filter.ProductID,
		StatusOptions:    inventoryservice.StockStatusOptions(),
		ListQuery:        query.ListQuery,
		Pagination:       pg,
	}
	resp.HasFilter = hasFilter
	return resp, nil
}

// stockSKUFormPage 取工程、仓库上下文，供仓库 SKU 新建 / 编辑页共用。
func (h *Handle) stockSKUFormPage(c *web.Ctx) (*inventorydto.StockSKUFormPageResp, string, string, string, string, error) {
	projects, err := h.projects.List(c.Context())
	if err != nil {
		return nil, "", "", "", "", err
	}
	query, err := binding.Query[inventorydto.StockSKUPageReq](c)
	if err != nil {
		return nil, "", "", "", "", err
	}
	selected := projectcontract.PickSelected(query.ProjectID, projects)
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, "", "", "", "", err
	}
	whSingle := ""
	if whs := utils.MergeTrimmed(query.WarehouseID, query.WarehouseIDs); len(whs) > 0 {
		whSingle = whs[0]
	}
	return &inventorydto.StockSKUFormPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		StatusOptions:   inventoryservice.StockStatusOptions(),
		ListQuery:       query.ListQuery,
	}, selected, strings.TrimSpace(query.ID), whSingle, strings.TrimSpace(query.SKU), nil
}

// InventoryStockForm 提供新建仓库 SKU 和批量导入抽屉共用的初始数据。
func (h *Handle) InventoryStockForm(c *web.Ctx) (any, error) {
	d, _, _, _, _, err := h.stockSKUFormPage(c)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// InventoryStockSKUEditPage 渲染仓库 SKU 编辑页：行事实由仓库 SKU 详情读口给出。
func (h *Handle) InventoryStockSKUEditPage(c *web.Ctx) (any, error) {
	d, selected, id, warehouseID, sku, err := h.stockSKUFormPage(c)
	if err != nil {
		return nil, err
	}
	if id == "" || warehouseID == "" || sku == "" {
		return nil, enums.Err(enums.ErrInvalidParams)
	}
	// 按主键精确查询单行，避免默认分页上限与模糊 Keyword 匹配导致编辑抽屉误报 404。
	rows, err := h.stock.ListStockSKURows(c.Context(), &inventorydto.ListWarehouseSKUReq{
		ProjectID: selected, ID: id, WarehouseID: warehouseID,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.ID == id {
			d.IsEdit = true
			d.HasRow = true
			d.Row = row
			return d, nil
		}
	}
	return nil, inventoryenums.Err(inventoryenums.ErrStockNotFound)
}

func (h *Handle) InventoryStockCreate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.WarehouseSKUFormReq](c)
	if err != nil {
		return err
	}

	req := form.CreateReq()
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)

	_, err = h.svc.CreateStock(c.Context(), req)
	return err
}

func (h *Handle) InventoryStockUpdate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.WarehouseSKUFormReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.UpdateStock(c.Context(), form.UpdateReq())
	return err
}

func (h *Handle) InventoryStockStatus(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.StockStatusFormReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.UpdateStockStatus(c.Context(), form.StatusReq())
	return err
}

// InventoryStockBulkAlertThreshold 批量设置选中仓库库存行对应 SKU 的低库存预警阈值。
func (h *Handle) InventoryStockBulkAlertThreshold(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.BulkStockAlertThresholdReq](c)
	if err != nil {
		return err
	}

	_, err = h.stock.BulkUpdateStockAlertThreshold(c.Context(), form)
	return err
}
