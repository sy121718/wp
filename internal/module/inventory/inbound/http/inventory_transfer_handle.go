package inventoryhttp

import (
	"context"
	inventoryservice "go_wp/internal/module/inventory/service"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/pagination"

	"go_wp/pkg/web"
)

const inventoryTransfersPath = "/admin/inventory/transfers"

// InventoryTransfersPage 渲染调拨单页。
func (h *Handle) InventoryTransfersPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.ListTransferReq](c)
	if err != nil {
		return nil, err
	}
	return h.transfersData(c, query)
}

func (h *Handle) transfersData(c *web.Ctx,
	query *inventorydto.ListTransferReq) (*inventorydto.TransferListPageResp, error) {
	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.ProjectID, projects)
	filter, hasFilter := inventoryservice.TransferFilter(selected, *query)
	list := []*inventorydto.TransferRowResp{}
	var pg pagination.Page
	if selected != "" {
		res, lerr := h.transfers.ListTransfersPage(ctx, filter)
		if lerr != nil {
			return nil, lerr
		}
		list, pg = res.List, res.Pagination
	}
	warehouses, werr := h.warehouses(c, selected)
	if werr != nil {
		return nil, werr
	}
	resp := &inventorydto.TransferListPageResp{
		Warehouses:      warehouses,
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Rows:            list,
		FilterStatus:    filter.Status,
		FilterStatuses:  filter.Statuses,
		Keyword:         filter.Keyword,
		StatusOptions:   transferStatusOptions(),
		ListQuery:       query.ListQuery,
		Pagination:      pg,
	}
	resp.HasFilter = hasFilter
	return resp, nil
}

// InventoryTransferDetailPage 渲染调拨单详情页（只读事实 + 状态）。
func (h *Handle) InventoryTransferDetailPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.GetTransferReq](c)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.ID) == "" {
		return nil, enums.Err(enums.ErrInvalidParams)
	}
	projects, selected, err := h.transferPageBasics(c, req.ProjectID)
	if err != nil {
		return nil, err
	}
	req.ProjectID = selected
	detail, err := h.transfers.GetTransfer(c.Context(), req)
	if err != nil {
		return nil, err
	}
	return &inventorydto.TransferDetailPageResp{
		Projects:           projectOptions(projects),
		SelectedProject:    selected,
		Transfer:           detail.Transfer,
		HasTransfer:        detail.Transfer != nil,
		RequestAttachments: detail.RequestAttachments,
		ShipAttachments:    detail.ShipAttachments,
		ReceiveAttachments: detail.ReceiveAttachments,
		ListQuery:          req.ListQuery,
	}, nil
}

// InventoryTransferNewPage 渲染调拨单创建抽屉片段。
func (h *Handle) InventoryTransferNewPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.ListTransferReq](c)
	if err != nil {
		return nil, err
	}
	projects, selected, warehouses, err := h.transferPageWarehouses(c, query.ProjectID)
	if err != nil {
		return nil, err
	}
	return &inventorydto.TransferCreatePageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		ListQuery:       query.ListQuery,
	}, nil
}

// transferActionPage 仅接收路由注册时确定的动作。
func (h *Handle) transferActionPage(action string) func(*web.Ctx) (any, error) {
	return func(c *web.Ctx) (any, error) {
		req, err := binding.Query[inventorydto.GetTransferReq](c)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.ID) == "" {
			return nil, enums.Err(enums.ErrInvalidParams)
		}
		projects, selected, warehouses, err := h.transferPageWarehouses(c, req.ProjectID)
		if err != nil {
			return nil, err
		}
		req.ProjectID = selected
		detail, err := h.transfers.GetTransfer(c.Context(), req)
		if err != nil {
			return nil, err
		}
		return &inventorydto.TransferActionPageResp{
			Projects:        projectOptions(projects),
			SelectedProject: selected,
			Warehouses:      inventoryservice.TransferDestinations(detail.Transfer, warehouses),
			Action:          action,
			Transfer:        detail.Transfer,
			HasTransfer:     detail.Transfer != nil,
			ListQuery:       req.ListQuery,
		}, nil
	}
}

// transferPageBasics 取工程上下文与当前工程。
func (h *Handle) transferPageBasics(c *web.Ctx, projectID string) (
	projects []projectcontract.ProjectResp, selected string, err error) {
	projects, err = h.projects.List(c.Context())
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
func (h *Handle) InventoryTransferDetail(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.GetTransferReq](c)
	if err != nil {
		return nil, err
	}

	return h.transfers.GetTransfer(c.Context(), req)
}

func (h *Handle) CreateTransfer(c *web.Ctx) error {
	// 明细行是真正的结构化输入：明确 JSON 请求（builder 收集行），输出仍是 Jet 片段。
	req, err := binding.JSON[inventorydto.CreateTransferReq](c)
	if err != nil {
		return err
	}

	req.OperatorID, req.OperatorName = transferOperatorOf(c)

	_, err = h.transfers.CreateTransfer(c.Context(), req)
	return err
}

func (h *Handle) ShipTransfer(c *web.Ctx) error {
	req, err := binding.Form[inventorydto.TransferShipReq](c)
	if err != nil {
		return err
	}

	transferShipOperator(c, req)

	_, err = h.transfers.ShipTransfer(c.Context(), req)
	return err
}

func (h *Handle) ReceiveTransfer(c *web.Ctx) error {
	req, err := binding.Form[inventorydto.TransferReceiveReq](c)
	if err != nil {
		return err
	}

	transferReceiveOperator(c, req)

	_, err = h.transfers.ReceiveTransfer(c.Context(), req)
	return err
}

func (h *Handle) InventoryTransferStockOptions(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.TransferStockOptionReq](c)
	if err != nil {
		return nil, err
	}

	return h.transfers.ListTransferStockOptions(c.Context(), req)
}

func (h *Handle) ApproveTransfer(c *web.Ctx) error {
	req, err := binding.Form[inventorydto.TransferApproveReq](c)
	if err != nil {
		return err
	}

	transferApproveOperator(c, req)

	_, err = h.transfers.ApproveTransfer(c.Context(), req)
	return err
}

func (h *Handle) RejectTransfer(c *web.Ctx) error {
	req, err := binding.Form[inventorydto.TransferRejectReq](c)
	if err != nil {
		return err
	}

	transferRejectOperator(c, req)

	_, err = h.transfers.RejectTransfer(c.Context(), req)
	return err
}

func (h *Handle) CancelTransfer(c *web.Ctx) error {
	req, err := binding.Form[inventorydto.TransferCancelReq](c)
	if err != nil {
		return err
	}

	_, err = h.transfers.CancelTransfer(c.Context(), req)
	return err
}

type transferReturner interface {
	ReturnTransfer(ctx context.Context, req *inventorydto.TransferReturnReq) (*inventorydto.TransferResp, error)
}

// ReturnTransfer 处理在途调拨单异常退回源仓（Action 协议）。
func (h *Handle) ReturnTransfer(c *web.Ctx) error {
	req, err := binding.Form[inventorydto.TransferReturnReq](c)
	if err != nil {
		return err
	}
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
	ret, ok := h.transfers.(transferReturner)
	if !ok {
		return enums.Err(enums.ErrInvalidParams)
	}
	_, err = ret.ReturnTransfer(c.Context(), req)
	return err
}

// InventoryTransfersBulkApprove 批量审批通过调拨单。
func (h *Handle) InventoryTransfersBulkApprove(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.TransferBulkReq](c)
	if err != nil {
		return err
	}

	form.OperatorID, form.OperatorName = transferOperatorOf(c)

	return h.transfers.BulkApproveTransfers(c.Context(), form)
}

// InventoryTransfersBulkCancel 批量取消调拨单。
func (h *Handle) InventoryTransfersBulkCancel(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.TransferBulkReq](c)
	if err != nil {
		return err
	}

	return h.transfers.BulkCancelTransfers(c.Context(), form)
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
		{Value: "returned"},
		{Value: "rejected"},
		{Value: "cancelled"},
	}
}

type inventoryTransferContract interface {
	ListTransfers(ctx context.Context, req *inventorydto.ListTransferReq) ([]*inventorydto.TransferRowResp, error)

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

func (h *Handle) InventoryTransferListJSON(c *web.Ctx) (any, error) {
	req, err := binding.Query[inventorydto.ListTransferReq](c)
	if err != nil {
		return nil, err
	}

	return h.transfers.ListTransfers(c.Context(), req)
}
