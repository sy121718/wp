package inventoryhttp

import (
	"context"
	"net/http"

	"strings"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

const inventoryTransfersPath = "/admin/inventory/transfers"

// InventoryTransfersPageTemplate 是调拨单列表页模板。
const InventoryTransfersPageTemplate = "admin/inventory/inventory_transfers.html"

// InventoryTransferDetailPageTemplate 是调拨单详情页模板。
const InventoryTransferDetailPageTemplate = "admin/inventory/inventory_transfer_detail.html"

// InventoryTransferNewPageTemplate 是调拨单创建页模板。
const InventoryTransferNewPageTemplate = "admin/inventory/drawers/inventory_transfer_new.html"

// InventoryTransferActionPageTemplate 是调拨单审批 / 驳回 / 出货 / 签收动作页模板。
const InventoryTransferActionPageTemplate = "admin/inventory/drawers/inventory_transfer_action.html"

const (
	transferActionApprove = "approve"
	transferActionReject  = "reject"
	transferActionShip    = "ship"
	transferActionReceive = "receive"
)

// InventoryTransfersPage 渲染调拨单页。
func (h *Handle) InventoryTransfersPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[inventorydto.ListTransferReq](c)
	if err != nil {
		return nil, err
	}
	data, err := h.transfersData(c, query)
	if err != nil {
		return c.View(InventoryTransfersPageTemplate, inventoryPageErrorData(c, err)), nil
	}
	return c.View(InventoryTransfersPageTemplate, data), nil
}

func (h *Handle) transfersData(c *web.Ctx,
	query *inventorydto.ListTransferReq) (*inventorydto.TransferListPageResp, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.ProjectID, projects)
	statuses := utils.MergeTrimmed(query.Status, query.Statuses)
	list := []*inventorydto.TransferRowResp{}
	var pg pagination.Page
	if selected != "" {
		query.ProjectID = selected
		query.Statuses = statuses
		res, lerr := h.transfers.ListTransfersPage(ctx, query)
		if lerr != nil {
			return nil, lerr
		}
		list, pg = res.List, res.Pagination
	}
	warehouses, werr := h.warehouses(c, selected)
	if werr != nil {
		return nil, werr
	}
	statusSingle := ""
	if len(statuses) == 1 {
		statusSingle = statuses[0]
	}
	resp := &inventorydto.TransferListPageResp{
		Warehouses:      warehouses,
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Rows:            list,
		FilterStatus:    statusSingle,
		FilterStatuses:  statuses,
		Keyword:         query.Keyword,
		StatusOptions:   transferStatusOptions(),
		ListQuery:       binding.ListQuery(c, inventoryTransferBackKeys...),
		Pagination:      pg,
	}
	resp.HasFilter = resp.ComputeHasFilter()
	return resp, nil
}

// InventoryTransferDetailPage 渲染调拨单详情页（只读事实 + 状态）。
func (h *Handle) InventoryTransferDetailPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.GetTransferReq](c)
	if err != nil || strings.TrimSpace(req.ID) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	projects, selected, err := h.transferPageBasics(c, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = selected
	detail, err := h.transfers.GetTransfer(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.View(InventoryTransferDetailPageTemplate, &inventorydto.TransferDetailPageResp{
		Projects:           projectOptions(projects),
		SelectedProject:    selected,
		Transfer:           detail.Transfer,
		HasTransfer:        detail.Transfer != nil,
		RequestAttachments: detail.RequestAttachments,
		ShipAttachments:    detail.ShipAttachments,
		ReceiveAttachments: detail.ReceiveAttachments,
		ListQuery:          binding.ListQuery(c, inventoryTransferBackKeys...),
	}), nil
}

// InventoryTransferNewPage 渲染调拨单创建抽屉片段。
func (h *Handle) InventoryTransferNewPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[inventorydto.ListTransferReq](c)
	if err != nil {
		return nil, err
	}
	projects, selected, warehouses, err := h.transferPageWarehouses(c, query.ProjectID)
	if err != nil {
		return nil, err
	}
	return c.Fragment(InventoryTransferNewPageTemplate, &inventorydto.TransferCreatePageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		ListQuery:       binding.ListQuery(c, inventoryTransferBackKeys...),
	}), nil
}

// InventoryTransferActionPage 渲染调拨单审批 / 驳回 / 出货 / 签收动作页。
func (h *Handle) InventoryTransferActionPage(c *web.Ctx) (web.Result, error) {
	action := strings.TrimSpace(c.Param("action"))
	if !isTransferAction(action) {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	req, err := binding.Query[inventorydto.GetTransferReq](c)
	if err != nil || strings.TrimSpace(req.ID) == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	projects, selected, warehouses, err := h.transferPageWarehouses(c, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = selected
	detail, err := h.transfers.GetTransfer(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(InventoryTransferActionPageTemplate, &inventorydto.TransferActionPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		Action:          action,
		Transfer:        detail.Transfer,
		HasTransfer:     detail.Transfer != nil,
		ListQuery:       binding.ListQuery(c, inventoryTransferBackKeys...),
	}), nil
}

func isTransferAction(action string) bool {
	switch action {
	case transferActionApprove, transferActionReject, transferActionShip, transferActionReceive:
		return true
	}
	return false
}

// transferPageBasics 取工程上下文与当前工程。
func (h *Handle) transferPageBasics(c *web.Ctx, projectID string) (
	projects []projectcontract.ProjectResp, selected string, err error) {
	projects, err = h.projects.List(c.Request().Context())
	if err != nil {
		return nil, "", err
	}
	selected = projectcontract.PickSelected(projectID, projects)
	return projects, selected, nil
}

// transferPageWarehouses 取工程上下文与该工程仓库。
func (h *Handle) transferPageWarehouses(c *web.Ctx, projectID string) (
	projects []projectcontract.ProjectResp, selected string, warehouses []inventorydto.WarehouseRowResp, err error) {
	projects, selected, err = h.transferPageBasics(c, projectID)
	if err != nil {
		return nil, "", nil, err
	}
	if h.warehouses == nil {
		return projects, selected, []inventorydto.WarehouseRowResp{}, nil
	}
	warehouses, err = h.warehouses(c, selected)
	if err != nil {
		return nil, "", nil, err
	}
	return projects, selected, warehouses, nil
}

// InventoryTransferDetail 是 JSON 详情接口：成功即返回详情事实。
func (h *Handle) InventoryTransferDetail(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.GetTransferReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.transfers.GetTransfer(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

func (h *Handle) CreateTransfer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	// 明细行是真正的结构化输入：明确 JSON 请求（builder 收集行），输出仍是 Jet 片段。
	req, err := binding.JSON[inventorydto.CreateTransferReq](c)
	if err != nil {
		return nil, facing.WithStatus(inventoryenums.Err(inventoryenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
	if _, err := h.transfers.CreateTransfer(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) ShipTransfer(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[inventorydto.TransferShipReq](c)
	if err != nil {
		return nil, err
	}
	transferShipOperator(c, req)
	if _, err := h.transfers.ShipTransfer(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) ReceiveTransfer(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[inventorydto.TransferReceiveReq](c)
	if err != nil {
		return nil, err
	}
	transferReceiveOperator(c, req)
	if _, err := h.transfers.ReceiveTransfer(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) InventoryTransferStockOptions(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.TransferStockOptionReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.transfers.ListTransferStockOptions(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(list), nil
}

func (h *Handle) ApproveTransfer(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[inventorydto.TransferApproveReq](c)
	if err != nil {
		return nil, err
	}
	transferApproveOperator(c, req)
	if _, err := h.transfers.ApproveTransfer(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) RejectTransfer(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[inventorydto.TransferRejectReq](c)
	if err != nil {
		return nil, err
	}
	transferRejectOperator(c, req)
	if _, err := h.transfers.RejectTransfer(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) CancelTransfer(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[inventorydto.TransferCancelReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.transfers.CancelTransfer(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// InventoryTransfersBulkApprove 批量审批通过调拨单。
func (h *Handle) InventoryTransfersBulkApprove(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.TransferBulkReq](c)
	if err != nil {
		return nil, facing.WithStatus(inventoryenums.Err(inventoryenums.ErrInvalidParam), http.StatusBadRequest)
	}
	form.OperatorID, form.OperatorName = transferOperatorOf(c)
	if err := h.transfers.BulkApproveTransfers(c.Request().Context(), form); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// InventoryTransfersBulkCancel 批量取消调拨单。
func (h *Handle) InventoryTransfersBulkCancel(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[inventorydto.TransferBulkReq](c)
	if err != nil {
		return nil, facing.WithStatus(inventoryenums.Err(inventoryenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.transfers.BulkCancelTransfers(c.Request().Context(), form); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func transferOperatorOf(c *web.Ctx) (int64, string) {
	return int64(builtin.CurrentUserID(c)), builtin.OperatorName(c)
}

func transferShipOperator(c *web.Ctx, req *inventorydto.TransferShipReq) {
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
}

func transferReceiveOperator(c *web.Ctx, req *inventorydto.TransferReceiveReq) {
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
}

func transferApproveOperator(c *web.Ctx, req *inventorydto.TransferApproveReq) {
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
}

func transferRejectOperator(c *web.Ctx, req *inventorydto.TransferRejectReq) {
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
}

// transferStatusOptions 只交值与顺序；标签由模板按请求语言取词。
func transferStatusOptions() []inventorydto.OptionResp {
	return []inventorydto.OptionResp{
		{Value: ""},
		{Value: "requested"},
		{Value: "pending"},
		{Value: "in_transit"},
		{Value: "completed"},
		{Value: "rejected"},
		{Value: "cancelled"},
	}
}

type inventoryTransferContract interface {
	ListTransfers(ctx context.Context, req *inventorydto.ListTransferReq) ([]*inventorydto.TransferRowResp, error)
	CountTransfers(ctx context.Context, req *inventorydto.ListTransferReq) (int64, error)
	ListTransfersPage(ctx context.Context, req *inventorydto.ListTransferReq) (*inventorydto.TransferPageResp, error)
	GetTransfer(ctx context.Context, req *inventorydto.GetTransferReq) (*inventorydto.TransferDetailResp, error)
	CreateTransfer(ctx context.Context, req *inventorydto.CreateTransferReq) (*inventorydto.TransferResp, error)
	ListTransferStockOptions(ctx context.Context, req *inventorydto.TransferStockOptionReq) ([]*inventorydto.TransferStockOptionResp, error)
	ApproveTransfer(ctx context.Context, req *inventorydto.TransferApproveReq) (*inventorydto.TransferResp, error)
	RejectTransfer(ctx context.Context, req *inventorydto.TransferRejectReq) (*inventorydto.TransferResp, error)
	ShipTransfer(ctx context.Context, req *inventorydto.TransferShipReq) (*inventorydto.TransferResp, error)
	ReceiveTransfer(ctx context.Context, req *inventorydto.TransferReceiveReq) (*inventorydto.TransferResp, error)
	CancelTransfer(ctx context.Context, req *inventorydto.TransferCancelReq) (*inventorydto.TransferResp, error)
	BulkApproveTransfers(ctx context.Context, req *inventorydto.TransferBulkReq) error
	BulkCancelTransfers(ctx context.Context, req *inventorydto.TransferBulkReq) error
}

func (h *Handle) InventoryTransferListJSON(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[inventorydto.ListTransferReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.transfers.ListTransfers(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return web.OK(list), nil
}
