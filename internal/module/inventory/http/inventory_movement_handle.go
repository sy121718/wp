package inventoryhttp

import (
	"context"
	"time"

	inventoryservice "go_wp/internal/module/inventory/service"
	"go_wp/pkg/pagination"

	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"

	"go_wp/pkg/utils/money"
	"go_wp/pkg/web"
)

type movementActions interface {
	ListMovements(ctx context.Context, req *inventorydto.ListMovementReq) (list []*inventorydto.MovementResp, err error)
	ListMovementsPage(ctx context.Context, req *inventorydto.ListMovementReq) (*inventorydto.MovementPageResp, error)
	BatchChangeStock(ctx context.Context, req *inventorydto.BatchChangeStockReq) (*inventorydto.StockChangeResp, error)
	ListStockSKURowsByIDs(ctx context.Context, projectID string, rawIDs []string) ([]inventorydto.StockSKURowResp, error)
	ParseStockImportAttachment(ctx context.Context, projectID, warehouseID string,
		attachmentID int64) (res *inventorydto.StockImportPreviewResp, err error)
}

const inventoryMovementsPath = "/admin/inventory/movements"

// InventoryMovementsPage 渲染库存流水页。
func (h *Handle) InventoryMovementsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.MovementPageReq](c)
	if err != nil {
		return nil, err
	}
	return h.movementsData(c, query)
}

func (h *Handle) movementsData(c *web.Ctx, query *inventorydto.MovementPageReq) (*inventorydto.InventoryPageResp, error) {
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
	reasons, err := h.listReasons(c, selected)
	if err != nil {
		return nil, err
	}

	filter, hasFilter := inventoryservice.MovementFilter(selected, query)
	rows := []inventorydto.MovementRowResp{}
	var pg pagination.Page
	var totals *inventorydto.MovementTotalsResp
	if selected != "" {
		result, err := h.movement.ListMovementsPage(ctx, filter)
		if err != nil {
			return nil, err
		}
		pg, totals = result.Pagination, result.Totals
		for _, row := range result.List {
			rows = append(rows, movementRowResp(row))
		}
	}
	resp := &inventorydto.InventoryPageResp{
		Projects:         projectOptions(projects),
		SelectedProject:  selected,
		Warehouses:       warehouses,
		Reasons:          reasons,
		Directions:       directionOptions(),
		Movements:        rows,
		FilterSKU:        filter.SKUCode,
		FilterWarehouse:  filter.WarehouseID,
		FilterWarehouses: filter.WarehouseIDs,
		FilterDirection:  filter.Direction,
		FilterReason:     filter.ReasonCode,
		FilterReasons:    filter.ReasonCodes,
		FilterTimeFrom:   filter.TimeFrom,
		FilterTimeTo:     filter.TimeTo,
		ListQuery:        query.ListQuery,
		Pagination:       pg,
	}
	resp.HasFilter = hasFilter
	resp.MovementTotals = totals
	return resp, nil
}

func movementRowResp(m *inventorydto.MovementResp) inventorydto.MovementRowResp {
	createdAt, _ := time.Parse(time.RFC3339, m.CreatedAt)
	return inventorydto.MovementRowResp{
		ID: m.ID, StockID: m.StockID, SKUCode: m.SKUCode,
		StockName: m.StockName, StockImageURL: m.StockImageURL,
		WarehouseName: m.WarehouseName, WarehouseCode: m.WarehouseCode,
		Direction:      m.Direction,
		Quantity:       m.Quantity,
		Delta:          m.Delta,
		QuantityBefore: m.QuantityBefore, QuantityAfter: m.QuantityAfter,
		ReasonName: m.ReasonName, ReasonCode: m.ReasonCode,
		SourceType: m.SourceType, SourceRef: m.SourceRef, Remark: m.Remark,
		OperatorID: m.OperatorID, OperatorName: m.OperatorName,
		AttachmentIDs: m.AttachmentIDs, BatchID: m.BatchID,
		UnitCostText: money.FormatYuanOrDash(m.UnitCost),
		CreatedAt:    createdAt,
	}
}
