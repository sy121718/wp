package inventoryhttp

import (
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"net/http"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/web"
)

// InventoryReasonsPageTemplate 是变动原因字典列表页模板。
const InventoryReasonsPageTemplate = "admin/inventory/inventory_reasons.html"

// InventoryReasonNewPageTemplate 是变动原因新建抽屉模板。
const InventoryReasonNewPageTemplate = "admin/inventory/drawers/inventory_reason_new.html"

// InventoryReasonEditPageTemplate 是变动原因编辑抽屉模板。
const InventoryReasonEditPageTemplate = "admin/inventory/drawers/inventory_reason_edit.html"

// InventoryReasonsPage 渲染变动原因字典页。
func (h *Handle) InventoryReasonsPage(c *web.Ctx) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	query, qerr := binding.ParseQuery[inventorydto.ProjectPageQuery](c)
	if qerr != nil {
		pageview.FailParam(c, "inventory")
		return
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	reasons, err := h.listReasons(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	pageview.RenderPage(c, InventoryReasonsPageTemplate, &inventorydto.InventoryPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Reasons:         reasons,
		Directions:      directionOptions(),

		ListQuery: binding.ListQuery(c, inventoryReasonBackKeys...),
	})
}

// reasonFormPage 取工程上下文，供原因新建 / 编辑页共用。
func (h *Handle) reasonFormPage(c *web.Ctx) (*inventorydto.ReasonFormPageResp, string, string) {
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		inventoryFail(c, err)
		return nil, "", ""
	}
	query, qerr := binding.ParseQuery[inventorydto.ProjectPageQuery](c)
	if qerr != nil {
		pageview.FailParam(c, "inventory")
		return nil, "", ""
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	return &inventorydto.ReasonFormPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Directions:      directionOptions(),
		ListQuery:       binding.ListQuery(c, inventoryReasonBackKeys...),
	}, selected, strings.TrimSpace(query.ID)
}

// InventoryReasonNewPage 渲染变动原因新建页。
func (h *Handle) InventoryReasonNewPage(c *web.Ctx) {
	d, _, _ := h.reasonFormPage(c)
	if d == nil {
		return
	}
	pageview.RenderFragment(c, InventoryReasonNewPageTemplate, d)
}

// InventoryReasonEditPage 渲染变动原因编辑页：原因行由列表事实里挑出。
func (h *Handle) InventoryReasonEditPage(c *web.Ctx) {
	d, selected, id := h.reasonFormPage(c)
	if d == nil {
		return
	}
	if id == "" {
		pageview.FailParam(c, "inventory")
		return
	}
	rows, err := h.listReasons(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	for _, r := range rows {
		if r.ID == id {
			d.IsEdit = true
			d.HasRow = true
			d.Row = r
			pageview.RenderFragment(c, InventoryReasonEditPageTemplate, d)
			return
		}
	}
	inventoryFail(c, inventoryenums.Err(inventoryenums.ErrReasonNotFound))
}

func (h *Handle) InventoryReasonCreate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ReasonFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.svc.CreateReason(c.Request().Context(), form.CreateReq()); err != nil {
		h.reasonFormFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *Handle) InventoryReasonUpdate(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ReasonFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if _, err := h.svc.UpdateReason(c.Request().Context(), form.UpdateReq()); err != nil {
		h.reasonEditFormFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

// InventoryReasonDelete 删除自定义变动原因（列表页隐藏表单提交，成功后整页刷新）。
func (h *Handle) InventoryReasonDelete(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ReasonDeleteFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}
	if err := h.svc.DeleteReason(c.Request().Context(), form.DeleteReq()); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *Handle) InventoryReasonsBulkStatus(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ReasonBulkFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}

	if !form.ValidStatus() {
		inventoryFail(c, inventoryenums.Err(inventoryenums.ErrReasonStatusInvalid))
		return
	}
	req, err := form.BulkStatusRequest()
	if err != nil {
		inventoryFailMsg(c, inventoryBulkIDsMsg(c, err))
		return
	}
	if len(req.IDs) == 0 {
		inventoryFailMsg(c, inventoryBulkReasonNoneSelected)
		return
	}
	if err := h.svc.BulkUpdateReasonStatus(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, inventoryErrScene, err)
		return
	}
	inventoryWriteOK(c)
}

// InventoryReasonsBulkDelete 批量删除变动原因（列表页勾选栏删除入口）。
func (h *Handle) InventoryReasonsBulkDelete(c *web.Ctx) {
	form, err := binding.ParseForm[inventorydto.ReasonBulkDeleteFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, inventoryErrScene, err)
		return
	}
	req, err := form.BulkDeleteRequest()
	if err != nil {
		inventoryFailMsg(c, inventoryBulkIDsMsg(c, err))
		return
	}
	if len(req.IDs) == 0 {
		inventoryFailMsg(c, inventoryBulkReasonNoneSelected)
		return
	}
	if _, _, err := h.svc.BulkDeleteReasons(c.Request().Context(), req); err != nil {
		inventoryFail(c, err)
		return
	}
	inventoryWriteOK(c)
}

func (h *Handle) listReasons(c *web.Ctx, projectID string) (out []inventorydto.ReasonRowResp, err error) {
	ctx := c.Request().Context()
	out = []inventorydto.ReasonRowResp{}
	if projectID == "" {
		return out, nil
	}
	rows, err := h.svc.ListReasons(ctx, &inventorydto.ListReasonReq{
		ProjectID: projectID, IncludeDisabled: true,
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		// 原因名是文案：内置与自定义原因的 name 都是 i18n key（迁移 241 收口），
		// 文案真源只有 sys_i18n。这里原样交 key，由模板按请求语言取词。
		out = append(out, inventorydto.ReasonRowResp{
			ID: r.ID, Code: r.Code, Name: r.Name,
			Direction: r.Direction,
			IsBuiltin: r.IsBuiltin, Status: r.Status, Sort: r.Sort,
		})
	}
	return out, nil
}

func adjustReasonOptions(reasons []inventorydto.ReasonRowResp) (out []inventorydto.ReasonRowResp) {
	out = []inventorydto.ReasonRowResp{}
	for _, r := range reasons {
		if r.Status != inventoryenums.StatusActive {
			continue
		}
		if r.Direction != inventoryenums.DirectionAdjust && r.Direction != inventoryenums.DirectionOut &&
			r.Direction != inventoryenums.DirectionIn {
			continue
		}
		out = append(out, r)
	}
	return out
}

// directionOptions 只交值与顺序；标签由模板按请求语言取词。
func directionOptions() []inventorydto.OptionResp {
	return []inventorydto.OptionResp{
		{Value: inventoryenums.DirectionIn},
		{Value: inventoryenums.DirectionOut},
		{Value: inventoryenums.DirectionAdjust},
	}
}

// adjustDirectionOptions 只交值与顺序；标签由模板按请求语言取词。
//
// 入库（in）用于 SKU 工作台「入库」动作：service 的 ChangeStock 已支持 DirectionIn，
// 这条抽屉走的就是「三合一」的简化版（选方向 = 入库）。
func adjustDirectionOptions() []inventorydto.OptionResp {
	return []inventorydto.OptionResp{
		{Value: inventoryenums.DirectionIn},
		{Value: inventoryenums.DirectionAdjust},
		{Value: inventoryenums.DirectionOut},
	}
}

func (h *Handle) reasonFormFail(c *web.Ctx, err error) {

	if !isHXRequest(c) {
		inventoryFail(c, err)
		return
	}

	inventoryFail(c, err)
}

func (h *Handle) reasonEditFormFail(c *web.Ctx, err error) {

	if !isHXRequest(c) {
		inventoryFail(c, err)
		return
	}

	inventoryFail(c, err)
}
