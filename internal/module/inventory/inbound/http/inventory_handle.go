package inventoryhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

type Handle struct {
	svc inventorycontract.InventoryService
}

func NewHandle(svc inventorycontract.InventoryService) *Handle { return &Handle{svc: svc} }

func (h *Handle) CreateWarehouse(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.CreateWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.CreateWarehouse(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdateWarehouse(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.UpdateWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.UpdateWarehouse(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgUpdateSuccess, res)
}

func (h *Handle) GetWarehouse(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.GetWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.GetWarehouse(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDetailSuccess, res)
}

func (h *Handle) ListWarehouses(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.ListWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListWarehouses(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) DeleteWarehouse(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.DeleteWarehouseReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	if err := h.svc.DeleteWarehouse(c.Request.Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDeleteSuccess, nil)
}

func (h *Handle) EnsureStock(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.EnsureStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.EnsureStock(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgCreateSuccess, res)
}

func (h *Handle) GetStock(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.GetStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.GetStock(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDetailSuccess, res)
}

func (h *Handle) ListStocksBySKU(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.ListStockBySKUReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListStocksBySKU(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) ListStocks(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.ListStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListStocks(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) ChangeStock(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.ChangeStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.ChangeStock(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgChangeSuccess, res)
}

func (h *Handle) DeductStock(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.DeductStockReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.DeductStock(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgDeductSuccess, res)
}

func (h *Handle) ListMovements(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.ListMovementReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListMovements(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) ListReasons(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.ListReasonReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.svc.ListReasons(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgListSuccess, list)
}

func (h *Handle) CreateReason(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.CreateReasonReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.CreateReason(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgCreateSuccess, res)
}

func (h *Handle) UpdateReason(c *gin.Context) {
	req, err := binding.ParseJSON[inventorydto.UpdateReasonReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.svc.UpdateReason(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", err)
		return
	}
	response.SuccessWithMessage(c, inventoryenums.MsgUpdateSuccess, res)
}

var (
	inventoryStockBackKeys     = []string{"project", "sku", "variantId", "warehouseId", "direction", "reasonCode", "timeFrom", "timeTo", "page", "limit"}
	inventoryWarehouseBackKeys = []string{"project"}
	inventoryReasonBackKeys    = []string{"project"}

	inventoryMovementsBackKeys = []string{"project", "sku", "warehouseId", "direction", "reasonCode", "timeFrom", "timeTo", "page", "limit"}

	inventorySKUBackKeys = []string{"project", "warehouseId", "keyword", "status", "page", "limit"}

	inventoryTransferBackKeys = []string{"project", "status", "keyword", "page", "limit"}
)

func inventoryMsgText(c *gin.Context, m facing.Msg) string { return response.MsgText(c, m) }

// inventoryFail 把失败事实交给共享 HTML 出口：界面写端点不再自己拼成品句。
func inventoryFail(c *gin.Context, err error) {
	pageview.FailStatus(c, response.ErrorStatus(err), inventoryErrScene, err)
}

// inventoryFailMsg 按业务消息渲染失败区。
func inventoryFailMsg(c *gin.Context, msg facing.Msg) {
	key := msg.Key
	if len(msg.Args) > 0 {
		key += "|" + strings.Join(msg.Args, "|")
	}
	pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, facing.WithStatus(facing.New(key), http.StatusBadRequest))
}

// inventoryWriteOK 是写操作的统一成功片段。
func inventoryWriteOK(c *gin.Context) {
	pageview.Success(c)
}

func projectOptions(in []projectcontract.ProjectResp) []inventorydto.ProjectOptionResp {
	out := make([]inventorydto.ProjectOptionResp, 0, len(in))
	for _, p := range in {
		out = append(out, inventorydto.ProjectOptionResp{ID: p.ID, Name: p.Name})
	}
	return out
}
