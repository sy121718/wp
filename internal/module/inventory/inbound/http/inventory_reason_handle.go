package inventoryhttp

import (
	"net/http"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

func (h *Handle) InventoryReasonsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.ProjectPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	data := &inventorydto.ReasonsPageResp{
		Projects: utils.AnySlice(projects), SelectedProject: selected,
		ListQuery: binding.ListQuery(c, inventoryReasonBackKeys...),
	}
	if selected != "" {
		reasons, err := h.svc.ListReasons(ctx, &inventorydto.ListReasonReq{ProjectID: selected, IncludeDisabled: true})
		if err != nil {
			return nil, err
		}
		data.Reasons = reasons
	}
	return data, nil
}

func (h *Handle) reasonFormPage(c *web.Ctx) (*inventorydto.ReasonFormPageResp, string, error) {
	query, err := binding.Query[inventorydto.ProjectPageQuery](c)
	if err != nil {
		return nil, "", err
	}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		return nil, "", err
	}
	return &inventorydto.ReasonFormPageResp{
		SelectedProject: projectcontract.PickSelected(query.Project, projects),
		ListQuery:       binding.ListQuery(c, inventoryReasonBackKeys...),
	}, strings.TrimSpace(query.ID), nil
}

func (h *Handle) InventoryReasonNewPage(c *web.Ctx) (any, error) {
	data, _, err := h.reasonFormPage(c)
	if err != nil {
		return nil, err
	}
	data.Directions = directionOptions()
	return data, nil
}

func (h *Handle) InventoryReasonEditPage(c *web.Ctx) (any, error) {
	data, id, err := h.reasonFormPage(c)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	row, err := h.svc.EditableReason(ctx, data.SelectedProject, id)
	if err != nil {
		return nil, err
	}
	data.Row = row
	return data, nil
}

func (h *Handle) InventoryReasonCreate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReasonFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	_, err = h.svc.CreateReason(ctx, form.CreateReq())
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryReasonUpdate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReasonFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	_, err = h.svc.UpdateReason(ctx, form.UpdateReq())
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryReasonDelete(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReasonDeleteFormReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	err = h.svc.DeleteReason(ctx, form.DeleteReq())
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryReasonsBulkStatus(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReasonBulkFormReq](c)
	if err != nil {
		return err
	}

	req, err := form.BulkStatusRequest()
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	err = h.svc.BulkUpdateReasonStatus(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) InventoryReasonsBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReasonBulkDeleteFormReq](c)
	if err != nil {
		return err
	}

	req, err := form.BulkDeleteRequest()
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	err = h.svc.BulkDeleteReasons(ctx, req)
	if err != nil {
		return err
	}

	return nil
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
