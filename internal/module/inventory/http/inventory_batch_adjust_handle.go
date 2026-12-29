package inventoryhttp

import (
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// InventoryBatchAdjustPage 渲染仓库 SKU 批量库存变动（入库 / 出库 / 盘点）抽屉片段。
func (h *Handle) InventoryBatchAdjustPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.StockBatchAdjustPageReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.ProjectID, projects)
	rows, err := h.movement.ListStockSKURowsByIDs(ctx, selected, query.IDs)
	if err != nil {
		return nil, err
	}
	reasons, err := h.listReasons(c, selected)
	if err != nil {
		return nil, err
	}
	directions, activeReasons := inventoryservice.AdjustmentOptions(reasons, query.Direction)
	return &inventorydto.InventoryBatchAdjustPageResp{
		SelectedProject:   selected,
		SelectedDirection: strings.TrimSpace(query.Direction),
		Items:             rows,
		AdjustReasons:     activeReasons,
		AdjustDirections:  directions,
		ListQuery:         query.ListQuery,
	}, nil
}

// InventoryStockBatchChange 提交仓库 SKU 批量库存变动（JSON 输入 + Action 回执）。
func (h *Handle) InventoryStockBatchChange(c *web.Ctx) error {
	req, err := binding.JSON[inventorydto.BatchChangeStockReq](c)
	if err != nil {
		return err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	_, err = h.movement.BatchChangeStock(c.Context(), req)
	return err
}
