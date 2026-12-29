package inventoryhttp

import (
	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// BatchOptionsJSON 返回某仓某 SKU 的可用批次与按需求量计算的 FIFO 预分配事实，供发包抽屉按需拉取。
func (h *Handle) BatchOptionsJSON(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.BatchOptionsQuery](c)
	if err != nil {
		return nil, err
	}
	bp := h.svc
	if bp == nil {
		return &inventorydto.BatchOptionsResp{Batches: []inventorydto.InventoryBatchItemResp{}, Picks: []inventorydto.BatchAllocationPick{}}, nil
	}
	return bp.BatchOptions(c.Context(), q.ProjectID, q.WarehouseID, q.SKUCode, q.Need)
}

// InventoryBatchDrawerPage 渲染仓库 SKU 批次详情抽屉（全量批次余量 + 最近追溯流水）。
func (h *Handle) InventoryBatchDrawerPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.BatchDrawerQuery](c)
	if err != nil {
		return nil, err
	}
	bp := h.svc
	if bp == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	return bp.GetStockBatchDetail(c.Context(), q.ProjectID, q.StockID)
}

// InventoryReconcilePage 渲染库存批次对账巡检页。
func (h *Handle) InventoryReconcilePage(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.ProjectPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(q.Project, projects)
	mismatches := []inventorydto.BatchReconcileMismatchResp{}
	if selected != "" {
		if bp := h.svc; bp != nil {
			mismatches, err = bp.ReconcileBatchStocks(ctx, selected)
			if err != nil {
				return nil, err
			}
		}
	}
	return &inventorydto.BatchReconcilePageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Mismatches:      mismatches,
		TotalMismatches: len(mismatches),
	}, nil
}

// RepairBatchMismatch 一键平账修复指定库存行的在库与批次差异（Action 协议）。
func (h *Handle) RepairBatchMismatch(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.RepairBatchMismatchReq](c)
	if err != nil {
		return err
	}
	bp := h.svc
	if bp == nil {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	_, err = bp.RepairBatchMismatch(c.Context(), form.ProjectID, form.StockID, form.Reason,
		builtin.CurrentUserIDText(c), builtin.OperatorName(c))
	return err
}
