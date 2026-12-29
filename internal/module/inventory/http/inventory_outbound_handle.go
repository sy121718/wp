package inventoryhttp

import (
	"context"
	inventoryservice "go_wp/internal/module/inventory/service"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// 阶段 E：仓库「待出库」「退货入库」页面与宽抽屉。

// PendingOutboundPage 渲染待出库单页。

// 两个列表页的 URL 基址：分页链接要落在自己的页面上，不跨页跳。
const outboundPath = "/admin/inventory/outbound"

const returnInboundPath = "/admin/inventory/return-inbound"

type inventoryOutboundHandle struct {
	warehouse        warehouseActions
	svc              *inventoryservice.Service
	getOutboundOrder func(ctx context.Context, req *inventorydto.OutboundOrderIDReq) (*inventorydto.OutboundOrderResp, error)
	projects         projectcontract.ProjectLister
}

// PendingOutboundPage 渲染仓库待出库页。
func (h *inventoryOutboundHandle) PendingOutboundPage(c *web.Ctx) (any, error) {
	return h.loadList(c, true)
}

// ReturnInboundPage 渲染退货入库页。
func (h *inventoryOutboundHandle) ReturnInboundPage(c *web.Ctx) (any, error) {
	return h.loadList(c, false)
}

// loadList 列表页统一装配。
func (h *inventoryOutboundHandle) loadList(c *web.Ctx, outbound bool) (*inventorydto.OutboundOrderPageResp, error) {
	q, err := binding.Query[inventorydto.OutboundOrderQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	list, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(q.ProjectID, list)
	// 服务层按工程读数据：必须把规范化后的工程回填进查询，否则列表按空工程拿到空结果。
	q.ProjectID = selected
	if outbound && q.Status == "" {
		q.Status = "pending"
	}
	var res *inventorydto.OutboundOrderPageResp
	if outbound {
		res, err = h.svc.ListOutboundOrders(ctx, q)
	} else {
		res, err = h.svc.ListReturnInboundOrders(ctx, q)
	}
	if err != nil {
		return nil, err
	}
	res.Projects, res.SelectedProject = list, selected
	res.StatusOptions = outboundStatusOptions(outbound)
	res.Warehouses = warehouseOptionsOf(h.warehouses(c, selected))
	return res, nil
}

// outboundStatusOptions 只交值：标签由模板按请求语言取词。
func outboundStatusOptions(outbound bool) []inventorydto.OutboundOptionResp {
	if outbound {
		return []inventorydto.OutboundOptionResp{{Value: ""}, {Value: "pending"}, {Value: "shipped"}}
	}
	return []inventorydto.OutboundOptionResp{{Value: ""}, {Value: "pending"}, {Value: "received"}}
}

// warehouseOptionsOf 把仓库实体压成下拉项（抽屉里只用 id/名称）。
func warehouseOptionsOf(list []*inventorydto.WarehouseResp) []inventorydto.OutboundOptionResp {
	out := make([]inventorydto.OutboundOptionResp, 0, len(list))
	for _, w := range list {
		if w == nil || w.ID == "" {
			continue
		}
		out = append(out, inventorydto.OutboundOptionResp{Value: w.ID, Label: w.Name})
	}
	return out
}

// OutboundShipForm 渲染发包宽抽屉。
func (h *inventoryOutboundHandle) OutboundShipForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.getOutboundOrder(c.Context(), q)
	if err != nil {
		return nil, err
	}
	return &inventorydto.OutboundFormResp{
		SelectedProject: q.ProjectID, Outbound: detail, Warehouses: h.warehouses(c, q.ProjectID),
	}, nil
}

// OutboundDetailForm 渲染已办结单据的只读详情抽屉：
// 发包/验收动作只对 pending 出现，办结后仍需能回看单号、承运、凭证、批次消耗明细与冲销状态。
func (h *inventoryOutboundHandle) OutboundDetailForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.getOutboundOrder(c.Context(), q)
	if err != nil {
		return nil, err
	}
	resp := &inventorydto.OutboundFormResp{
		SelectedProject: q.ProjectID, Outbound: detail,
	}

	allocs, adjs, isReversed, canReverse, berr := h.svc.OutboundBatchDetail(c.Context(), q.ProjectID, detail.ID, detail.Status)
	if berr != nil {
		return nil, berr
	}
	resp.BatchAllocations = allocs
	resp.CostAdjustments = adjs
	resp.IsReversed = isReversed
	resp.CanReverse = canReverse
	return resp, nil
}

// ReverseOutbound 对已发包且未冲销的出库单执行发货冲销（Action 协议）。
func (h *inventoryOutboundHandle) ReverseOutbound(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReverseOutboundReq](c)
	if err != nil {
		return err
	}

	form.OperatorID, form.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)
	_, err = h.svc.ReverseOutbound(c.Context(), form)
	return err
}

// ReturnInboundDetailForm 退货入库单只读详情。
func (h *inventoryOutboundHandle) ReturnInboundDetailForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetReturnInboundOrder(c.Context(), q)
}

// ShipOutbound 提交发包（必带凭证）。
func (h *inventoryOutboundHandle) ShipOutbound(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ShipOutboundReq](c)
	if err != nil {
		return err
	}

	form.AttachmentIDs = append(form.AttachmentIDs, parseIDList(form.VouchersText)...)
	form.OperatorID, form.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)

	_, err = h.svc.ShipOutbound(c.Context(), form)
	return err
}

// ReturnInboundReceiveForm 渲染退货验货宽抽屉。
func (h *inventoryOutboundHandle) ReturnInboundReceiveForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		return nil, err
	}
	detail, err := h.svc.GetReturnInboundOrder(c.Context(), q)
	if err != nil {
		return nil, err
	}
	return &inventorydto.ReturnInboundFormResp{
		SelectedProject: q.ProjectID, Inbound: detail, Warehouses: h.warehouses(c, q.ProjectID),
	}, nil
}

// ReceiveReturnInbound 提交退货验货。
func (h *inventoryOutboundHandle) ReceiveReturnInbound(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReceiveReturnInboundReq](c)
	if err != nil {
		return err
	}
	if len(form.LineItemID) == 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}

	form.AttachmentIDs = append(form.AttachmentIDs, parseIDList(form.VouchersText)...)
	form.OperatorID, form.OperatorName = builtin.CurrentUserIDText(c), builtin.OperatorName(c)

	_, err = h.svc.ReceiveReturnInbound(c.Context(), form)
	return err
}

// parseIDList 解析逗号分隔的整数 ID（抽屉里的凭证输入）。
func parseIDList(raw string) []int64 {
	out := []int64{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// warehouses 读可落仓列表（发包选实发仓、退货选落仓），供抽屉渲染下拉。
func (h *inventoryOutboundHandle) warehouses(c *web.Ctx, projectID string) []*inventorydto.WarehouseResp {
	list, err := h.warehouse.ListWarehouses(c.Context(), &inventorydto.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return nil
	}
	return list
}
