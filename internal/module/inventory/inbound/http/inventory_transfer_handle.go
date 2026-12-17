package inventoryhttp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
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
func (h *Handle) InventoryTransfersPage(c *web.Ctx) {
	query, err := binding.ParseQuery[inventorydto.ListTransferReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	data, err := h.transfersData(c, query)
	if err != nil {
		pageview.RenderPage(c, InventoryTransfersPageTemplate, inventoryPageErrorData(c, inventoryMetaTransfers, err))
		return
	}
	pageview.RenderPage(c, InventoryTransfersPageTemplate, data)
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
	var total int64
	page, size := 1, 0
	if selected != "" {
		query.ProjectID = selected
		query.Statuses = statuses
		res, lerr := h.transfers.ListTransfersPage(ctx, query)
		if lerr != nil {
			return nil, lerr
		}
		list, total, page, size = res.List, res.Total, res.Page, res.Limit
	}
	pg := pagination.Page{Total: total, Page: page, Limit: size}
	qVals := url.Values{}
	if selected != "" {
		qVals.Set("project", selected)
	}
	for _, st := range statuses {
		qVals.Add("status", st)
	}
	if kw := strings.TrimSpace(query.Keyword); kw != "" {
		qVals.Set("keyword", kw)
	}
	pg.Base = reqparams.FilterBaseURLValues(inventoryTransfersPath, qVals)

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
func (h *Handle) InventoryTransferDetailPage(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.GetTransferReq](c)
	if err != nil || strings.TrimSpace(req.ID) == "" {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	projects, selected, ok := h.transferPageBasics(c, req.ProjectID)
	if !ok {
		return
	}
	req.ProjectID = selected
	detail, derr := h.transfers.GetTransfer(c.Request().Context(), req)
	if derr != nil {
		inventoryFail(c, derr)
		return
	}
	pageview.RenderPage(c, InventoryTransferDetailPageTemplate, &inventorydto.TransferDetailPageResp{
		Projects:           projectOptions(projects),
		SelectedProject:    selected,
		Transfer:           detail.Transfer,
		HasTransfer:        detail.Transfer != nil,
		RequestAttachments: detail.RequestAttachments,
		ShipAttachments:    detail.ShipAttachments,
		ReceiveAttachments: detail.ReceiveAttachments,
		ListQuery:          binding.ListQuery(c, inventoryTransferBackKeys...),
	})
}

// InventoryTransferNewPage 渲染调拨单创建抽屉片段。
func (h *Handle) InventoryTransferNewPage(c *web.Ctx) {
	query, err := binding.ParseQuery[inventorydto.ListTransferReq](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	projects, selected, warehouses, ok := h.transferPageWarehouses(c, query.ProjectID)
	if !ok {
		return
	}
	pageview.RenderFragment(c, InventoryTransferNewPageTemplate, &inventorydto.TransferCreatePageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		ListQuery:       binding.ListQuery(c, inventoryTransferBackKeys...),
	})
}

// InventoryTransferActionPage 渲染调拨单审批 / 驳回 / 出货 / 签收动作页。
func (h *Handle) InventoryTransferActionPage(c *web.Ctx) {
	action := strings.TrimSpace(c.Param("action"))
	if !isTransferAction(action) {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	req, err := binding.ParseQuery[inventorydto.GetTransferReq](c)
	if err != nil || strings.TrimSpace(req.ID) == "" {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	projects, selected, warehouses, ok := h.transferPageWarehouses(c, req.ProjectID)
	if !ok {
		return
	}
	req.ProjectID = selected
	detail, derr := h.transfers.GetTransfer(c.Request().Context(), req)
	if derr != nil {
		inventoryFail(c, derr)
		return
	}
	pageview.RenderFragment(c, InventoryTransferActionPageTemplate, &inventorydto.TransferActionPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		Action:          action,
		Transfer:        detail.Transfer,
		HasTransfer:     detail.Transfer != nil,
		ListQuery:       binding.ListQuery(c, inventoryTransferBackKeys...),
	})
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
	projects []projectcontract.ProjectResp, selected string, ok bool) {
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		inventoryFail(c, err)
		return nil, "", false
	}
	selected = projectcontract.PickSelected(projectID, projects)
	return projects, selected, true
}

// transferPageWarehouses 取工程上下文与该工程仓库。
func (h *Handle) transferPageWarehouses(c *web.Ctx, projectID string) (
	projects []projectcontract.ProjectResp, selected string, warehouses []inventorydto.WarehouseRowResp, ok bool) {
	projects, selected, ok = h.transferPageBasics(c, projectID)
	if !ok {
		return nil, "", nil, false
	}
	if h.warehouses == nil {
		return projects, selected, []inventorydto.WarehouseRowResp{}, true
	}
	warehouses, err := h.warehouses(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return nil, "", nil, false
	}
	return projects, selected, warehouses, true
}

// InventoryTransferDetail 是 JSON 详情接口：成功即返回详情事实。
func (h *Handle) InventoryTransferDetail(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.GetTransferReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.transfers.GetTransfer(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) CreateTransfer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	// 明细行是真正的结构化输入：明确 JSON 请求（builder 收集行），输出仍是 Jet 片段。
	req, err := binding.ParseJSON[inventorydto.CreateTransferReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
	_, err = h.transfers.CreateTransfer(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	inventoryWriteOK(c)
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

func (h *Handle) InventoryTransferStockOptions(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.TransferStockOptionReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.transfers.ListTransferStockOptions(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	response.Success(c, list)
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
func (h *Handle) InventoryTransfersBulkApprove(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.TransferBulkReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	form.OperatorID, form.OperatorName = transferOperatorOf(c)
	if err := h.transfers.BulkApproveTransfers(c.Request().Context(), form); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

// InventoryTransfersBulkCancel 批量取消调拨单。
func (h *Handle) InventoryTransfersBulkCancel(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.TransferBulkReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	if err := h.transfers.BulkCancelTransfers(c.Request().Context(), form); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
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

func (h *Handle) InventoryTransferListJSON(c *web.Ctx) {
	req, err := binding.ParseQuery[inventorydto.ListTransferReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.transfers.ListTransfers(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	response.Success(c, list)
}
