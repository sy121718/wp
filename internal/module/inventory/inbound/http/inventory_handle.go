package inventoryhttp

import (
	"context"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// VariantOptionItem 是库存页面下拉所需的最小变体选项投影。
type VariantOptionItem struct {
	VariantID   string
	ProductID   string
	SKUCode     string
	ProductName string
}

type Handle struct {
	svc inventorycontract.InventoryService

	// 后台页面用：工程筛选、可售变体回调、调拨单服务与仓库下拉。
	projects       projectcontract.ProjectLister
	variantOptions func(ctx context.Context, projectID string) ([]VariantOptionItem, error)
	transfers      inventoryTransferContract
	warehouses     func(c *web.Ctx, projectID string) ([]inventorydto.WarehouseRowResp, error)
}

// InventoryPagePorts 是库存后台页面所需的读口；只在装配页面路由时传。
type InventoryPagePorts struct {
	Projects       projectcontract.ProjectLister
	VariantOptions func(ctx context.Context, projectID string) ([]VariantOptionItem, error)
	Transfers      inventoryTransferContract
	Warehouses     func(c *web.Ctx, projectID string) ([]inventorydto.WarehouseRowResp, error)
}

func NewHandle(svc inventorycontract.InventoryService, pages ...InventoryPagePorts) *Handle {
	h := &Handle{svc: svc}
	if len(pages) > 0 {
		h.projects = pages[0].Projects
		h.variantOptions = pages[0].VariantOptions
		h.transfers = pages[0].Transfers
		h.warehouses = pages[0].Warehouses
	}
	if h.transfers == nil {
		if t, ok := svc.(inventoryTransferContract); ok {
			h.transfers = t
		}
	}
	return h
}

func (h *Handle) CreateWarehouse(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.CreateWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.CreateWarehouse(c.Context(), req)
}

func (h *Handle) UpdateWarehouse(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.UpdateWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.UpdateWarehouse(c.Context(), req)
}

func (h *Handle) GetWarehouse(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.GetWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetWarehouse(c.Context(), req)
}

func (h *Handle) ListWarehouses(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.ListWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListWarehouses(c.Context(), req)
}

func (h *Handle) DeleteWarehouse(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.DeleteWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.DeleteWarehouse(c.Context(), req)
}

func (h *Handle) EnsureStock(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.EnsureStockReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.EnsureStock(c.Context(), req)
}

func (h *Handle) GetStock(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.GetStockReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetStock(c.Context(), req)
}

func (h *Handle) ListStocksBySKU(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.ListStockBySKUReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListStocksBySKU(c.Context(), req)
}

func (h *Handle) ListStocks(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.ListStockReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListStocks(c.Context(), req)
}

func (h *Handle) ChangeStock(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.ChangeStockReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	return h.svc.ChangeStock(c.Context(), req)
}

func (h *Handle) DeductStock(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.DeductStockReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	return h.svc.DeductStock(c.Context(), req)
}

func (h *Handle) ListMovements(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.ListMovementReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListMovements(c.Context(), req)
}

func (h *Handle) ListReasons(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.ListReasonReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListReasons(c.Context(), req)
}

func (h *Handle) CreateReason(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.CreateReasonReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.CreateReason(c.Context(), req)
}

func (h *Handle) UpdateReason(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.UpdateReasonReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.UpdateReason(c.Context(), req)
}

// DeleteReason 删除自定义变动原因（JSON 出口）。
func (h *Handle) DeleteReason(c *web.Ctx) (any, error) {
	req, err := binding.JSON[inventorydto.DeleteReasonReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteReason(c.Context(), req); err != nil {
		return nil, err
	}
	return web.Data{"id": req.ID}, nil
}

func projectOptions(in []projectcontract.ProjectResp) []inventorydto.ProjectOptionResp {
	out := make([]inventorydto.ProjectOptionResp, 0, len(in))
	for _, p := range in {
		out = append(out, inventorydto.ProjectOptionResp{ID: p.ID, Name: p.Name})
	}
	return out
}
