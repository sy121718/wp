package inventoryhttp

import (
	"context"
	"strings"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

type reasonActions interface {
	EditableReason(ctx context.Context, project, id string) (*inventorydto.ReasonResp, error)
	ListReasons(ctx context.Context, req *inventorydto.ListReasonReq) (list []*inventorydto.ReasonResp, err error)
	CreateReason(ctx context.Context, req *inventorydto.CreateReasonReq) (res *inventorydto.ReasonResp, err error)
	UpdateReason(ctx context.Context, req *inventorydto.UpdateReasonReq) (res *inventorydto.ReasonResp, err error)
	BulkUpdateReasonStatus(ctx context.Context, req *inventorydto.BulkReasonStatusReq) error
	BulkDeleteReasons(ctx context.Context, req *inventorydto.DeleteReasonsReq) error
}

func (h *Handle) InventoryReasonsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[inventorydto.ProjectPageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	data := &inventorydto.ReasonsPageResp{
		Projects: utils.AnySlice(projects), SelectedProject: selected,
		ListQuery: query.ListQuery,
	}
	if selected != "" {
		reasons, err := h.reason.ListReasons(ctx, &inventorydto.ListReasonReq{ProjectID: selected, IncludeDisabled: true})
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
	projects, err := h.projects.List(c.Context())
	if err != nil {
		return nil, "", err
	}
	return &inventorydto.ReasonFormPageResp{
		SelectedProject: projectcontract.PickSelected(query.Project, projects),
		ListQuery:       query.ListQuery,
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
		return nil, enums.Err(enums.ErrInvalidParams)
	}
	row, err := h.reason.EditableReason(c.Context(), data.SelectedProject, id)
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

	_, err = h.reason.CreateReason(c.Context(), form.CreateReq())
	return err
}

func (h *Handle) InventoryReasonUpdate(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReasonFormReq](c)
	if err != nil {
		return err
	}

	_, err = h.reason.UpdateReason(c.Context(), form.UpdateReq())
	return err
}

func (h *Handle) InventoryReasonDelete(c *web.Ctx) error {
	form, err := binding.Form[inventorydto.ReasonDeleteFormReq](c)
	if err != nil {
		return err
	}

	return h.svc.DeleteReason(c.Context(), form.DeleteReq())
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

	return h.reason.BulkUpdateReasonStatus(c.Context(), req)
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

	return h.reason.BulkDeleteReasons(c.Context(), req)
}

func (h *Handle) listReasons(c *web.Ctx, projectID string) (out []inventorydto.ReasonRowResp, err error) {
	out = []inventorydto.ReasonRowResp{}
	if projectID == "" {
		return out, nil
	}
	rows, err := h.reason.ListReasons(c.Context(), &inventorydto.ListReasonReq{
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

// directionOptions 只交值与顺序；标签由模板按请求语言取词。
func directionOptions() []inventorydto.OptionResp {
	return []inventorydto.OptionResp{
		{Value: inventoryenums.DirectionIn},
		{Value: inventoryenums.DirectionOut},
		{Value: inventoryenums.DirectionAdjust},
	}
}
