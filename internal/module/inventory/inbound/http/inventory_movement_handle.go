package inventoryhttp

import (
	"context"
	"net/url"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils/money"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

const inventoryMovementsPath = "/admin/inventory/movements"

// InventoryMovementsPageTemplate 是库存流水页模板。
const InventoryMovementsPageTemplate = "admin/inventory/inventory_movements.html"

// InventoryMovementsPage 渲染库存流水页。
func (h *Handle) InventoryMovementsPage(c *web.Ctx) {
	query, err := binding.ParseQuery[inventorydto.MovementPageReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	data, err := h.movementsData(c, query)
	if err != nil {
		pageview.RenderPage(c, InventoryMovementsPageTemplate, inventoryPageErrorData(c, inventoryMetaMovements, err))
		return
	}
	pageview.RenderPage(c, InventoryMovementsPageTemplate, data)
}

func (h *Handle) movementsData(c *web.Ctx, query *inventorydto.MovementPageReq) (*inventorydto.InventoryPageResp, error) {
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
	reasons, err := h.listReasons(c, selected)
	if err != nil {
		return nil, err
	}
	page, limit := inventoryPageWindow(query.Page, query.Limit)
	warehouseIDs := uniqueInventoryStrings(query.WarehouseID, query.WarehouseIDs)
	reasonCodes := uniqueInventoryStrings(query.ReasonCode, query.ReasonCodes)
	rows, total, page, err := h.listMovements(c, selected, strings.TrimSpace(query.SKUCode),
		warehouseIDs, strings.TrimSpace(query.Direction),
		reasonCodes, strings.TrimSpace(query.TimeFrom),
		strings.TrimSpace(query.TimeTo), page, limit)
	if err != nil {
		return nil, err
	}
	pg := movementsPagination(selected, query, warehouseIDs, reasonCodes, total, page, limit)
	resp := &inventorydto.InventoryPageResp{
		Projects:         projectOptions(projects),
		SelectedProject:  selected,
		Warehouses:       warehouses,
		Reasons:          reasons,
		Directions:       directionOptions(),
		Movements:        rows,
		FilterSKU:        strings.TrimSpace(query.SKUCode),
		FilterWarehouse:  singleInventoryString(warehouseIDs),
		FilterWarehouses: warehouseIDs,
		FilterDirection:  strings.TrimSpace(query.Direction),
		FilterReason:     singleInventoryString(reasonCodes),
		FilterReasons:    reasonCodes,
		FilterTimeFrom:   strings.TrimSpace(query.TimeFrom),
		FilterTimeTo:     strings.TrimSpace(query.TimeTo),
		ListQuery:        binding.ListQuery(c, inventoryMovementsBackKeys...),
		Pagination:       pg,
	}
	resp.HasFilter = resp.ComputeHasFilter()
	// 汇总按同一筛选条件算；端口未装配（旧测试桩）时不显示汇总区。
	if reader, ok := h.svc.(interface {
		MovementTotals(context.Context, *inventorydto.ListMovementReq) (*inventorydto.MovementTotalsResp, error)
	}); ok && selected != "" {
		if totals, terr := reader.MovementTotals(ctx, &inventorydto.ListMovementReq{
			ProjectID: selected, SKUCode: strings.TrimSpace(query.SKUCode), WarehouseIDs: warehouseIDs,
			Direction: strings.TrimSpace(query.Direction), ReasonCodes: reasonCodes,
			TimeFrom: strings.TrimSpace(query.TimeFrom), TimeTo: strings.TrimSpace(query.TimeTo),
		}); terr == nil {
			resp.MovementTotals = totals
		}
	}
	return resp, nil
}

func movementsPagination(selected string, query *inventorydto.MovementPageReq, warehouseIDs, reasonCodes []string, total int64, page, limit int) pagination.Page {
	qVals := url.Values{}
	if selected != "" {
		qVals.Set("project", selected)
	}
	if kw := strings.TrimSpace(query.SKUCode); kw != "" {
		qVals.Set("sku", kw)
	}
	for _, wh := range warehouseIDs {
		qVals.Add("warehouseId", wh)
	}
	if dir := strings.TrimSpace(query.Direction); dir != "" {
		qVals.Set("direction", dir)
	}
	for _, rc := range reasonCodes {
		qVals.Add("reasonCode", rc)
	}
	if tf := strings.TrimSpace(query.TimeFrom); tf != "" {
		qVals.Set("timeFrom", tf)
	}
	if tt := strings.TrimSpace(query.TimeTo); tt != "" {
		qVals.Set("timeTo", tt)
	}
	return pagination.Page{
		Total: total, Page: page, Limit: limit,
		Base: reqparams.FilterBaseURLValues(inventoryMovementsPath, qVals),
	}
}

func singleInventoryString(vals []string) string {
	if len(vals) == 1 {
		return vals[0]
	}
	return ""
}

func uniqueInventoryStrings(single string, list []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(list)+1)
	if v := strings.TrimSpace(single); v != "" {
		seen[v] = struct{}{}
		out = append(out, v)
	}
	for _, raw := range list {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func movementRowResp(m *inventorydto.MovementResp) inventorydto.MovementRowResp {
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
		CreatedAt:    m.CreatedAt,
	}
}
