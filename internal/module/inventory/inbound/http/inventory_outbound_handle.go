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
	pageview "go_wp/pkg/view"
)

// 阶段 E：仓库「待出库」「退货入库」页面与宽抽屉。

const outboundPageTemplate = "admin/inventory/inventory_outbound.html"

const returnInboundPageTemplate = "admin/inventory/inventory_return_inbound.html"

const outboundShipFormTemplate = "admin/inventory/drawers/inventory_outbound_ship.html"

const returnInboundReceiveFormTemplate = "admin/inventory/drawers/inventory_return_inbound_receive.html"

type inventoryOutboundHandle struct {
	svc      inventorycontract.InventoryService
	projects projectcontract.ProjectLister
}

// PendingOutboundPage 渲染仓库待出库页。
func (h *inventoryOutboundHandle) PendingOutboundPage(c *gin.Context) {
	h.renderList(c, outboundPageTemplate, true)
}

// ReturnInboundPage 渲染退货入库页。
func (h *inventoryOutboundHandle) ReturnInboundPage(c *gin.Context) {
	h.renderList(c, returnInboundPageTemplate, false)
}

// renderList 列表页统一装配。
func (h *inventoryOutboundHandle) renderList(c *gin.Context, tpl string, outbound bool) {
	q, err := binding.ParseQuery[inventorydto.OutboundOrderQuery](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	list, serr := h.projects.List(c.Request.Context())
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
			return h.svc.ListOutboundOrders(c.Request.Context(), q)
		}
		return h.svc.ListReturnInboundOrders(c.Request.Context(), q)
	})()
	if lerr != nil {
		pageview.FailScene(c, "inventory", lerr)
		return
	}
	res.Projects, res.SelectedProject = list, selected
	pageview.RenderPage(c, tpl, res)
}

// OutboundShipForm 渲染发包宽抽屉。
func (h *inventoryOutboundHandle) OutboundShipForm(c *gin.Context) {
	q, err := binding.ParseQuery[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	detail, derr := h.svc.GetOutboundOrder(c.Request.Context(), q)
	if derr != nil {
		pageview.FailScene(c, "inventory", derr)
		return
	}
	pageview.RenderFragment(c, outboundShipFormTemplate, &inventorydto.OutboundFormResp{
		SelectedProject: q.ProjectID, Outbound: detail, Warehouses: h.warehouses(c, q.ProjectID),
	})
}

// ShipOutbound 提交发包（必带凭证）。
func (h *inventoryOutboundHandle) ShipOutbound(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.ShipOutboundReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	form.AttachmentIDs = append(form.AttachmentIDs, parseIDList(form.VouchersText)...)
	if _, serr := h.svc.ShipOutbound(c.Request.Context(), form); serr != nil {
		pageview.FailScene(c, "inventory", serr)
		return
	}
	pageview.Success(c)
}

// ReturnInboundReceiveForm 渲染退货验货宽抽屉。
func (h *inventoryOutboundHandle) ReturnInboundReceiveForm(c *gin.Context) {
	q, err := binding.ParseQuery[inventorydto.OutboundOrderIDReq](c)
	if err != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	detail, derr := h.svc.GetReturnInboundOrder(c.Request.Context(), q)
	if derr != nil {
		pageview.FailScene(c, "inventory", derr)
		return
	}
	pageview.RenderFragment(c, returnInboundReceiveFormTemplate, &inventorydto.ReturnInboundFormResp{
		SelectedProject: q.ProjectID, Inbound: detail, Warehouses: h.warehouses(c, q.ProjectID),
	})
}

// ReceiveReturnInbound 提交退货验货。
func (h *inventoryOutboundHandle) ReceiveReturnInbound(c *gin.Context) {
	form, err := binding.ParseForm[inventorydto.ReceiveReturnInboundReq](c)
	if err != nil || len(form.LineItemID) == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "inventory", inventoryenums.Err(inventoryenums.ErrInvalidParam))
		return
	}
	form.AttachmentIDs = append(form.AttachmentIDs, parseIDList(form.VouchersText)...)
	if _, serr := h.svc.ReceiveReturnInbound(c.Request.Context(), form); serr != nil {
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
func (h *inventoryOutboundHandle) warehouses(c *gin.Context, projectID string) []*inventorydto.WarehouseResp {
	list, err := h.svc.ListWarehouses(c.Request.Context(), &inventorydto.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return nil
	}
	return list
}
