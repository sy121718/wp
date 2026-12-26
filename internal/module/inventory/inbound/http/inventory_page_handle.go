package inventoryhttp

import (
	"go_wp/pkg/pagination"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"go_wp/pkg/web/safepath"
)

// InventoryStockDetailPage 渲染某 SKU 的各仓库存页：外部编码与跟踪开关按仓维护。
func (h *Handle) InventoryStockDetailPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.StockPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	sku := strings.TrimSpace(query.SKUCode)
	if sku == "" {
		return &inventorydto.InventoryPageResp{
			Projects:        projectOptions(projects),
			SelectedProject: selected,
			ReturnURL:       safepath.LocalReturnPath(query.ReturnURL),
			StockRows:       []inventorydto.StockByWarehouseRowResp{},
			ListQuery:       binding.ListQuery(c, inventoryStockBackKeys...),
		}, nil
	}
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, err
	}
	stockRows := []inventorydto.StockByWarehouseRowResp{}
	if selected != "" {
		rows, err := h.svc.ListStocksBySKU(ctx, &inventorydto.ListStockBySKUReq{
			ProjectID: selected, SKUCode: sku,
		})
		if err != nil {
			return nil, err
		}
		byWarehouse := make(map[string]*inventorydto.StockResp, len(rows))
		for _, r := range rows {
			byWarehouse[r.WarehouseID] = r
		}
		for _, w := range warehouses {
			r := byWarehouse[w.ID]
			if r == nil {
				stockRows = append(stockRows, inventorydto.StockByWarehouseRowResp{
					WarehouseID: w.ID, Present: false,
					WarehouseName: w.Name, WarehouseCode: w.Code,
					IsDefault: w.IsDefault,
					SKUCode:   sku,
				})
				continue
			}
			stockRows = append(stockRows, inventorydto.StockByWarehouseRowResp{
				WarehouseID: w.ID, Present: true,
				WarehouseName: r.WarehouseName, WarehouseCode: r.WarehouseCode,
				IsDefault: w.IsDefault,
				VariantID: r.VariantID, SKUCode: r.SKUCode,
				ExternalSKU:   r.ExternalSKU,
				TrackQuantity: r.TrackQuantity, Quantity: r.Quantity,
				ReservedQuantity:  r.ReservedQuantity,
				AvailableQuantity: r.AvailableQuantity,
				UpdatedAt:         r.UpdatedAt,
			})
		}
	}
	data := &inventorydto.InventoryPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		ReturnURL:       safepath.LocalReturnPath(query.ReturnURL),
		Warehouses:      warehouses,
		SelectedSKU:     sku,
		StockRows:       stockRows,
		ListQuery:       binding.ListQuery(c, inventoryStockBackKeys...),
	}
	return data, nil
}

// InventoryAdjustPage 渲染库存调整（盘点 / 报损 / 入库）抽屉片段。
func (h *Handle) InventoryAdjustPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.StockPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, err
	}
	options, err := h.loadVariantOptions(ctx, selected)
	if err != nil {
		return nil, err
	}
	reasons, err := h.listReasons(c, selected)
	if err != nil {
		return nil, err
	}
	directions, reasons := inventoryservice.AdjustmentOptions(reasons, query.Direction)
	return &inventorydto.InventoryAdjustPageResp{
		Projects:          projectOptions(projects),
		SelectedProject:   selected,
		Warehouses:        warehouses,
		VariantOptions:    options,
		AdjustReasons:     reasons,
		AdjustDirections:  directions,
		SelectedVariant:   strings.TrimSpace(query.VariantID),
		SelectedWarehouse: strings.TrimSpace(query.WarehouseID),
		SelectedDirection: strings.TrimSpace(query.Direction),
		ListQuery:         binding.ListQuery(c, inventoryStockBackKeys...),
	}, nil
}

func (h *Handle) listMovements(c *web.Ctx, projectID, sku string, warehouseIDs []string,
	direction string, reasonCodes []string, timeFrom, timeTo string, page, limit int) (out []inventorydto.MovementRowResp, pg pagination.Page, err error) {
	ctx := c.Request().Context()
	out = []inventorydto.MovementRowResp{}
	if projectID == "" {
		return out, pg, nil
	}

	res, err := h.svc.ListMovementsPage(ctx, &inventorydto.ListMovementReq{
		ProjectID: projectID, SKUCode: sku, WarehouseIDs: warehouseIDs,
		Direction: direction, ReasonCodes: reasonCodes,
		TimeFrom: timeFrom, TimeTo: timeTo,
		Page: page, Size: limit,
	})
	if err != nil {
		return nil, pg, err
	}

	for _, m := range res.List {
		out = append(out, movementRowResp(m))
	}
	return out, res.Pagination, nil
}

const inventoryErrScene = "inventory"
