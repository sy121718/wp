package inventoryhttp

import (
	"context"
	"net/http"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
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

func (h *Handle) CreateWarehouse(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.CreateWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.CreateWarehouse(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgCreateSuccess, res), nil
}

func (h *Handle) UpdateWarehouse(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.UpdateWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.UpdateWarehouse(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgUpdateSuccess, res), nil
}

func (h *Handle) GetWarehouse(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.GetWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetWarehouse(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusNotFound)
	}
	return web.OKMsg(inventoryenums.MsgDetailSuccess, res), nil
}

func (h *Handle) ListWarehouses(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.ListWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListWarehouses(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgListSuccess, list), nil
}

func (h *Handle) DeleteWarehouse(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.DeleteWarehouseReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteWarehouse(c.Request().Context(), req); err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgDeleteSuccess, nil), nil
}

func (h *Handle) EnsureStock(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.EnsureStockReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.EnsureStock(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgCreateSuccess, res), nil
}

func (h *Handle) GetStock(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.GetStockReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetStock(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusNotFound)
	}
	return web.OKMsg(inventoryenums.MsgDetailSuccess, res), nil
}

func (h *Handle) ListStocksBySKU(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.ListStockBySKUReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListStocksBySKU(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgListSuccess, list), nil
}

func (h *Handle) ListStocks(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.ListStockReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListStocks(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgListSuccess, list), nil
}

func (h *Handle) ChangeStock(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.ChangeStockReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	res, err := h.svc.ChangeStock(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgChangeSuccess, res), nil
}

func (h *Handle) DeductStock(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.DeductStockReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	res, err := h.svc.DeductStock(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgDeductSuccess, res), nil
}

func (h *Handle) ListMovements(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.ListMovementReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListMovements(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgListSuccess, list), nil
}

func (h *Handle) ListReasons(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.ListReasonReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListReasons(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgListSuccess, list), nil
}

func (h *Handle) CreateReason(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.CreateReasonReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.CreateReason(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgCreateSuccess, res), nil
}

func (h *Handle) UpdateReason(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.UpdateReasonReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.UpdateReason(c.Request().Context(), req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgUpdateSuccess, res), nil
}

// DeleteReason 删除自定义变动原因（JSON 出口）。
func (h *Handle) DeleteReason(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[inventorydto.DeleteReasonReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteReason(c.Request().Context(), req); err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return web.OKMsg(inventoryenums.MsgDeleteSuccess, web.Data{"id": req.ID}), nil
}

var (
	inventoryStockBackKeys     = []string{"project", "sku", "variantId", "warehouseId", "direction", "reasonCode", "timeFrom", "timeTo", "page", "limit"}
	inventoryWarehouseBackKeys = []string{"project"}
	inventoryReasonBackKeys    = []string{"project"}

	inventoryMovementsBackKeys = []string{"project", "sku", "warehouseId", "direction", "reasonCode", "timeFrom", "timeTo", "page", "limit"}

	inventorySKUBackKeys = []string{"project", "warehouseId", "keyword", "status", "page", "limit"}

	inventoryTransferBackKeys = []string{"projectId", "status", "keyword", "page", "limit"}
)

func inventoryMsgText(c *web.Ctx, m facing.Msg) string { return response.MsgText(c, m) }

func projectOptions(in []projectcontract.ProjectResp) []inventorydto.ProjectOptionResp {
	out := make([]inventorydto.ProjectOptionResp, 0, len(in))
	for _, p := range in {
		out = append(out, inventorydto.ProjectOptionResp{ID: p.ID, Name: p.Name})
	}
	return out
}
