package inventoryhttp

import (
	"net/http"
	"strings"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

// 阶段 E：仓库「待出库」「退货入库」页面与宽抽屉。

const outboundPageTemplate = "admin/inventory/inventory_outbound.html"

const returnInboundPageTemplate = "admin/inventory/inventory_return_inbound.html"

// 两个列表页的 URL 基址：分页链接要落在自己的页面上，不跨页跳。
const outboundPath = "/admin/inventory/outbound"

const returnInboundPath = "/admin/inventory/return-inbound"

const outboundShipFormTemplate = "admin/inventory/drawers/inventory_outbound_ship.html"

const returnInboundReceiveFormTemplate = "admin/inventory/drawers/inventory_return_inbound_receive.html"

const outboundDetailTemplate = "admin/inventory/drawers/inventory_outbound_detail.html"

type inventoryOutboundHandle struct {
	svc      inventorycontract.InventoryService
	projects projectcontract.ProjectLister
}

// PendingOutboundPage 渲染仓库待出库页。
func (h *inventoryOutboundHandle) PendingOutboundPage(c *web.Ctx) {
	h.renderList(c, outboundPageTemplate, true)
}

// ReturnInboundPage 渲染退货入库页。
func (h *inventoryOutboundHandle) ReturnInboundPage(c *web.Ctx) {
	h.renderList(c, returnInboundPageTemplate, false)
}

// renderList 列表页统一装配。
func (h *inventoryOutboundHandle) renderList(c *web.Ctx, tpl string, outbound bool) {
	q, err := binding.ParseQuery[inventorydto.OutboundOrderQuery](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, serr := h.projects.List(c.Request().Context())
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "inventory", serr)
		return
	}
	selected := projectcontract.PickSelected(q.ProjectID, list)
	// 服务层按工程读数据：必须把规范化后的工程回填进查询，否则列表按空工程拿到空结果。
	q.ProjectID = selected
	if outbound {
		if q.Status == "" {
			q.Status = "pending"
		}
	}
	res, lerr := (func() (*inventorydto.OutboundOrderPageResp, error) {
		if outbound {
			return h.svc.ListOutboundOrders(c.Request().Context(), q)
		}
		return h.svc.ListReturnInboundOrders(c.Request().Context(), q)
	})()
	if lerr != nil {
		pageview.FailScene(c, "inventory", lerr)
		return
	}
	res.Projects, res.SelectedProject = list, selected
	res.StatusOptions = outboundStatusOptions(outbound)
	res.Warehouses = warehouseOptionsOf(h.warehouses(c, selected))
	res.Pagination = outboundPagination(c, tpl, res)
	res.FilterQuery = res.Pagination.Base
	pageview.RenderPage(c, tpl, res)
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

// outboundPagination 造分页事实：Base 里保留当前筛选，翻页不丢条件。
func outboundPagination(c *web.Ctx, tpl string, res *inventorydto.OutboundOrderPageResp) pagination.Page {
	page, limit := res.Page, res.Size
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	base := outboundPath
	if strings.Contains(tpl, "return_inbound") {
		base = returnInboundPath
	}
	pg := pagination.Page{Total: res.Total, Page: page, Limit: limit}
	pg.Base = reqparams.FilterBaseURL(base, map[string]string{
		"projectId":   res.SelectedProject,
		"status":      res.Status,
		"keyword":     res.Keyword,
		"warehouseId": res.WarehouseID,
	})
	return pg
}

// OutboundShipForm 渲染发包宽抽屉。
func (h *inventoryOutboundHandle) OutboundShipForm(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	detail, derr := h.svc.GetOutboundOrder(c.Request().Context(), q)
	if derr != nil {
		pageview.FailScene(c, "inventory", derr)
		return
	}
	pageview.RenderFragment(c, outboundShipFormTemplate, &inventorydto.OutboundFormResp{
		SelectedProject: q.ProjectID, Outbound: detail, Warehouses: h.warehouses(c, q.ProjectID),
	})
}

// OutboundDetailForm 渲染已办结单据的只读详情抽屉：
// 发包/验收动作只对 pending 出现，办结后仍需能回看单号、承运、运单与凭证。
func (h *inventoryOutboundHandle) OutboundDetailForm(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	detail, derr := h.svc.GetOutboundOrder(c.Request().Context(), q)
	if derr != nil {
		pageview.FailScene(c, "inventory", derr)
		return
	}
	pageview.RenderFragment(c, outboundDetailTemplate, &inventorydto.OutboundFormResp{
		SelectedProject: q.ProjectID, Outbound: detail,
	})
}

// ShipOutbound 提交发包（必带凭证）。
func (h *inventoryOutboundHandle) ShipOutbound(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ShipOutboundReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	form.AttachmentIDs = append(form.AttachmentIDs, parseIDList(form.VouchersText)...)
	if _, serr := h.svc.ShipOutbound(c.Request().Context(), form); serr != nil {
		pageview.FailScene(c, "inventory", serr)
		return
	}
	pageview.Success(c)
}

// ReturnInboundReceiveForm 渲染退货验货宽抽屉。
func (h *inventoryOutboundHandle) ReturnInboundReceiveForm(c *web.Ctx) {
	q, err := binding.ParseQuery[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	detail, derr := h.svc.GetReturnInboundOrder(c.Request().Context(), q)
	if derr != nil {
		pageview.FailScene(c, "inventory", derr)
		return
	}
	pageview.RenderFragment(c, returnInboundReceiveFormTemplate, &inventorydto.ReturnInboundFormResp{
		SelectedProject: q.ProjectID, Inbound: detail, Warehouses: h.warehouses(c, q.ProjectID),
	})
}

// ReceiveReturnInbound 提交退货验货。
func (h *inventoryOutboundHandle) ReceiveReturnInbound(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ReceiveReturnInboundReq](c)
	if err != nil || len(form.LineItemID) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	form.AttachmentIDs = append(form.AttachmentIDs, parseIDList(form.VouchersText)...)
	if _, serr := h.svc.ReceiveReturnInbound(c.Request().Context(), form); serr != nil {
		pageview.FailScene(c, "inventory", serr)
		return
	}
	pageview.Success(c)
}

// parseIDList 解析逗号分隔的整数 ID（抽屉里的凭证输入）。
func parseIDList(raw string) []int64 {
	out := []int64{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n := int64(0)
		ok := true
		for _, r := range part {
			if r < '0' || r > '9' {
				ok = false
				break
			}
			n = n*10 + int64(r-'0')
		}
		if ok && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// warehouses 读可落仓列表（发包选实发仓、退货选落仓），供抽屉渲染下拉。
func (h *inventoryOutboundHandle) warehouses(c *web.Ctx, projectID string) []*inventorydto.WarehouseResp {
	list, err := h.svc.ListWarehouses(c.Request().Context(), &inventorydto.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return nil
	}
	return list
}
