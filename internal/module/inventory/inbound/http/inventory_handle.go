package inventoryhttp

import (
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type Handle struct {
	svc inventorycontract.InventoryService

	// 后台页面用：工程筛选、可售变体读口、调拨单服务与仓库下拉。
	projects   projectcontract.ProjectLister
	products   productcontract.VariantOptionsReader
	transfers  inventoryTransferContract
	warehouses func(c *web.Ctx, projectID string) ([]inventorydto.WarehouseRowResp, error)
}

// InventoryPagePorts 是库存后台页面所需的读口；只在装配页面路由时传。
type InventoryPagePorts struct {
	Projects   projectcontract.ProjectLister
	Products   productcontract.VariantOptionsReader
	Transfers  inventoryTransferContract
	Warehouses func(c *web.Ctx, projectID string) ([]inventorydto.WarehouseRowResp, error)
}

func NewHandle(svc inventorycontract.InventoryService, pages ...InventoryPagePorts) *Handle {
	h := &Handle{svc: svc}
	if len(pages) > 0 {
		h.projects = pages[0].Projects
		h.products = pages[0].Products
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

func (h *Handle) CreateWarehouse(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.CreateWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.CreateWarehouse(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdateWarehouse(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.UpdateWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.UpdateWarehouse(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgUpdateSuccess, res)
}

func (h *Handle) GetWarehouse(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.GetWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.GetWarehouse(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDetailSuccess, res)
}

func (h *Handle) ListWarehouses(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.ListWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListWarehouses(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) DeleteWarehouse(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.DeleteWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	if err := h.svc.DeleteWarehouse(c.Request().Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDeleteSuccess, nil)
}

func (h *Handle) EnsureStock(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.EnsureStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.EnsureStock(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgCreateSuccess, res)
}

func (h *Handle) GetStock(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.GetStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.GetStock(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDetailSuccess, res)
}

func (h *Handle) ListStocksBySKU(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.ListStockBySKUReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListStocksBySKU(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) ListStocks(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.ListStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListStocks(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) ChangeStock(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.ChangeStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	res, err := h.svc.ChangeStock(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgChangeSuccess, res)
}

func (h *Handle) DeductStock(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.DeductStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	req.OperatorID, req.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	res, err := h.svc.DeductStock(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDeductSuccess, res)
}

func (h *Handle) ListMovements(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.ListMovementReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListMovements(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) ListReasons(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.ListReasonReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListReasons(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) CreateReason(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.CreateReasonReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.CreateReason(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdateReason(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.UpdateReasonReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.UpdateReason(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgUpdateSuccess, res)
}

// DeleteReason 删除自定义变动原因（JSON 出口）。
func (h *Handle) DeleteReason(c *web.Ctx) {
	req, err := binding.ParseJSON[inventorydto.DeleteReasonReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	if derr := h.svc.DeleteReason(c.Request().Context(), req); derr != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", derr)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDeleteSuccess, web.Data{"id": req.ID})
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

// inventoryFail 把失败事实交给共享 HTML 出口：界面写端点不再自己拼成品句。
func inventoryFail(c *web.Ctx, err error) {
	pageview.FailStatus(c, response.ErrorStatus(err), inventoryErrScene, err)
}

// inventoryFailMsg 按业务消息渲染失败区。
func inventoryFailMsg(c *web.Ctx, msg facing.Msg) {
	key := msg.Key
	if len(msg.Args) > 0 {
		key += "|" + strings.Join(msg.Args, "|")
	}
	pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, facing.WithStatus(facing.New(key), http.StatusBadRequest))
}

// inventoryWriteOK 是写操作的统一成功片段。
func inventoryWriteOK(c *web.Ctx) {
	pageview.Success(c)
}

func projectOptions(in []projectcontract.ProjectResp) []inventorydto.ProjectOptionResp {
	out := make([]inventorydto.ProjectOptionResp, 0, len(in))
	for _, p := range in {
		out = append(out, inventorydto.ProjectOptionResp{ID: p.ID, Name: p.Name})
	}
	return out
}
