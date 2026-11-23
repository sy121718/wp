package inventoryhttp

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const inventoryTransfersPath = "/admin/inventory/transfers"

// InventoryTransfersPageTemplate 是调拨单列表页模板。
const InventoryTransfersPageTemplate = "admin/inventory/inventory_transfers.html"

// InventoryTransferDetailPageTemplate 是调拨单详情页模板。
const InventoryTransferDetailPageTemplate = "admin/inventory/inventory_transfer_detail.html"

// InventoryTransferNewPageTemplate 是调拨单创建页模板。
const InventoryTransferNewPageTemplate = "admin/inventory/inventory_transfer_new.html"

// InventoryTransferActionPageTemplate 是调拨单审批 / 驳回 / 出货 / 签收动作页模板。
const InventoryTransferActionPageTemplate = "admin/inventory/inventory_transfer_action.html"

const (
	transferActionApprove = "approve"
	transferActionReject  = "reject"
	transferActionShip    = "ship"
	transferActionReceive = "receive"
)

// InventoryTransfersPage 渲染调拨单页。
func (h *inventoryTransferPageHandle) InventoryTransfersPage(c *gin.Context) {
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

func (h *inventoryTransferPageHandle) transfersData(c *gin.Context,
	query *inventorydto.ListTransferReq) (*inventorydto.TransferListPageResp, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := query.ProjectID
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	list := []*inventorydto.TransferRowResp{}
	var total int64
	// 分页口径归业务层：service 在 ListTransfers 时归一页码与页大小，
	// 控制器只读生效值，不自己再算一遍默认值与上限。
	page, size := 1, 0
	if selected != "" {
		query.ProjectID = selected
		if list, err = h.transfers.ListTransfers(ctx, query); err != nil {
			return nil, err
		}
		page, size = query.PageAfter, query.SizeAfter
		if size < 1 {
			// 无工程时不查库，仍要给出与 service 同口径的默认值供分页条渲染。
			page, size = pagination.NormalizePaging(query.Page, query.Size, 20, 200).Page,
				pagination.NormalizePaging(query.Page, query.Size, 20, 200).Size
		}
		if total, err = h.transfers.CountTransfers(ctx, query); err != nil {
			return nil, err
		}
	}
	pg := pagination.Page{Total: total, Page: page, Limit: size}
	pg.Base = reqparams.FilterBaseURL(inventoryTransfersPath, map[string]string{
		"project": selected, "status": query.Status, "keyword": query.Keyword,
	})

	warehouses, werr := h.warehouses(c, selected)
	if werr != nil {
		return nil, werr
	}
	return &inventorydto.TransferListPageResp{
		Warehouses:      warehouses,
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Rows:            list,
		FilterStatus:    query.Status,
		Keyword:         query.Keyword,
		StatusOptions:   transferStatusOptions(),
		ListQuery:       binding.ListQuery(c, inventoryTransferBackKeys...),
		Pagination:      pg,
	}, nil
}

// InventoryTransferDetailPage 渲染调拨单详情页（只读事实 + 状态）。
func (h *inventoryTransferPageHandle) InventoryTransferDetailPage(c *gin.Context) {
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
	detail, derr := h.transfers.GetTransfer(c.Request.Context(), req)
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

// InventoryTransferNewPage 渲染调拨单创建页。
func (h *inventoryTransferPageHandle) InventoryTransferNewPage(c *gin.Context) {
	query, err := binding.ParseQuery[inventorydto.ListTransferReq](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	projects, selected, warehouses, ok := h.transferPageWarehouses(c, query.ProjectID)
	if !ok {
		return
	}
	pageview.RenderPage(c, InventoryTransferNewPageTemplate, &inventorydto.TransferCreatePageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		ListQuery:       binding.ListQuery(c, inventoryTransferBackKeys...),
	})
}

// InventoryTransferActionPage 渲染调拨单审批 / 驳回 / 出货 / 签收动作页。
func (h *inventoryTransferPageHandle) InventoryTransferActionPage(c *gin.Context) {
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
	detail, derr := h.transfers.GetTransfer(c.Request.Context(), req)
	if derr != nil {
		inventoryFail(c, derr)
		return
	}
	pageview.RenderPage(c, InventoryTransferActionPageTemplate, &inventorydto.TransferActionPageResp{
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
func (h *inventoryTransferPageHandle) transferPageBasics(c *gin.Context, projectID string) (
	projects []projectcontract.ProjectResp, selected string, ok bool) {
	projects, err := h.projects.List(c.Request.Context())
	if err != nil {
		inventoryFail(c, err)
		return nil, "", false
	}
	selected = strings.TrimSpace(projectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	return projects, selected, true
}

// transferPageWarehouses 取工程上下文与该工程仓库。
func (h *inventoryTransferPageHandle) transferPageWarehouses(c *gin.Context, projectID string) (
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
func (h *inventoryTransferPageHandle) InventoryTransferDetail(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.GetTransferReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	res, err := h.transfers.GetTransfer(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *inventoryTransferPageHandle) CreateTransfer(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	// 明细行是真正的结构化输入：明确 JSON 请求（builder 收集行），输出仍是 Jet 片段。
	req, err := binding.ParseJSON[inventorydto.CreateTransferReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	_, err = h.transfers.CreateTransfer(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *inventoryTransferPageHandle) ShipTransfer(c *gin.Context) {
	runTransferWrite[inventorydto.TransferShipReq](c, nil, h.transfers.ShipTransfer, inventoryWriteOK)
}

func (h *inventoryTransferPageHandle) ReceiveTransfer(c *gin.Context) {
	runTransferWrite[inventorydto.TransferReceiveReq](c, nil, h.transfers.ReceiveTransfer, inventoryWriteOK)
}

func (h *inventoryTransferPageHandle) InventoryTransferStockOptions(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.TransferStockOptionReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.transfers.ListTransferStockOptions(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	response.Success(c, list)
}

func (h *inventoryTransferPageHandle) ApproveTransfer(c *gin.Context) {
	runTransferWrite[inventorydto.TransferApproveReq](c, transferApproveOperator, h.transfers.ApproveTransfer, inventoryWriteOK)
}

func (h *inventoryTransferPageHandle) RejectTransfer(c *gin.Context) {
	runTransferWrite[inventorydto.TransferRejectReq](c, transferRejectOperator, h.transfers.RejectTransfer, inventoryWriteOK)
}

func (h *inventoryTransferPageHandle) CancelTransfer(c *gin.Context) {
	runTransferWrite[inventorydto.TransferCancelReq](c, nil, h.transfers.CancelTransfer, inventoryWriteOK)
}

// transferOperatorOf 取审批人：身份只从会话取，不能由表单提交。
func transferOperatorOf(c *gin.Context) (int64, string) {
	return int64(builtin.CurrentUserID(c)), builtin.OperatorName(c)
}

func transferApproveOperator(c *gin.Context, req *inventorydto.TransferApproveReq) {
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
}

func transferRejectOperator(c *gin.Context, req *inventorydto.TransferRejectReq) {
	req.OperatorID, req.OperatorName = transferOperatorOf(c)
}

type inventoryTransferPageHandle struct {
	transfers inventoryTransferContract
	projects  projectcontract.ProjectService

	warehouses func(c *gin.Context, projectID string) ([]inventorydto.WarehouseRowResp, error)
}

func NewInventoryTransferPageHandle(transfers inventoryTransferContract,
	projects projectcontract.ProjectService,
	warehouseLister func(c *gin.Context, projectID string) ([]inventorydto.WarehouseRowResp, error)) *inventoryTransferPageHandle {
	return &inventoryTransferPageHandle{transfers: transfers, projects: projects, warehouses: warehouseLister}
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
	GetTransfer(ctx context.Context, req *inventorydto.GetTransferReq) (*inventorydto.TransferDetailResp, error)
	CreateTransfer(ctx context.Context, req *inventorydto.CreateTransferReq) (*inventorydto.TransferResp, error)
	ListTransferStockOptions(ctx context.Context, req *inventorydto.TransferStockOptionReq) ([]*inventorydto.TransferStockOptionResp, error)
	ApproveTransfer(ctx context.Context, req *inventorydto.TransferApproveReq) (*inventorydto.TransferResp, error)
	RejectTransfer(ctx context.Context, req *inventorydto.TransferRejectReq) (*inventorydto.TransferResp, error)
	ShipTransfer(ctx context.Context, req *inventorydto.TransferShipReq) (*inventorydto.TransferResp, error)
	ReceiveTransfer(ctx context.Context, req *inventorydto.TransferReceiveReq) (*inventorydto.TransferResp, error)
	CancelTransfer(ctx context.Context, req *inventorydto.TransferCancelReq) (*inventorydto.TransferResp, error)
}

func (h *inventoryTransferPageHandle) InventoryTransferListJSON(c *gin.Context) {
	req, err := binding.ParseQuery[inventorydto.ListTransferReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, err := h.transfers.ListTransfers(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	response.Success(c, list)
}

// runTransferWrite 是调拨单写端点的统一骨架：绑定表单 → 可选注入可信字段 →
// 调用 service → 统一成功出口。失败已由这里写出，控制器不再重复判断。
func runTransferWrite[F, R any](c *gin.Context,
	prepare func(*gin.Context, *F),
	call func(context.Context, *F) (R, error),
	success func(*gin.Context)) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[F](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}
	if prepare != nil {
		prepare(c, req)
	}
	if _, err := call(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	success(c)
}
