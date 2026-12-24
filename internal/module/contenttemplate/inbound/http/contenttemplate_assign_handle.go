package contenttemplatehttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

const (
	contentTemplateAssignModule = "content_template"
	// ContentTemplateAssignFormTemplate 是内容模板分配抽屉：模块表单外壳 + 公共字段片段。
	ContentTemplateAssignFormTemplate = "admin/contenttemplate/drawers/content_template_assign_form.html"
)

func contentTemplateListPath(mineOnly bool) string {
	if mineOnly {
		return "/admin/my/content-templates"
	}
	return contentTemplatesListPath
}

// myContentTemplateIDs 返回分配给我或我的角色的内容模板 id。
func (h *Handle) myContentTemplateIDs(c *web.Ctx) ([]string, error) {
	if h.assignments == nil {
		return []string{}, nil
	}
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return []string{}, nil
	}
	roles, err := actor.RoleCodes(c.Request().Context(), strconv.FormatUint(uid, 10))
	if err != nil {
		return nil, err
	}
	return h.assignments.VisibleRecordIDs(c.Request().Context(), contentTemplateAssignModule, uid, roles)
}

// ContentTemplateAssignForm 渲染内容模板分配抽屉。
func (h *Handle) ContentTemplateAssignForm(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[contenttemplatedto.ContentTemplateAssignQueryReq](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(query.ProjectID)
	recordID := strings.TrimSpace(query.RecordID)
	if projectID == "" || recordID == "" {
		return nil, facing.WithStatus(facing.New(contenttemplateenums.ErrInvalidParam), http.StatusBadRequest)
	}
	tpl, gerr := h.svc.Get(c.Request().Context(), &contenttemplatedto.GetReq{ID: recordID, ProjectID: projectID})
	if gerr != nil {
		return nil, gerr
	}
	if tpl == nil {
		return nil, facing.WithStatus(contenttemplateenums.Err(contenttemplateenums.ErrNotFound), http.StatusNotFound)
	}
	view := &assignment.FormView{
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  recordID,
	}
	subjects, serr := h.assignments.Subjects(c.Request().Context(), contentTemplateAssignModule, recordID)
	if serr != nil {
		return nil, serr
	}
	checked := assignment.Checked(subjects)
	catalog, cerr := h.assignables.AssignableSubjects(c.Request().Context())
	if cerr != nil {
		return nil, cerr
	}
	view.Admins, view.Roles = assignment.FillOptions(catalog, checked)
	return c.Fragment(ContentTemplateAssignFormTemplate, view), nil
}

// ContentTemplateAssignSave 整体替换内容模板的分配。
func (h *Handle) ContentTemplateAssignSave(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contenttemplatedto.ContentTemplateAssignFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(facing.New(contenttemplateenums.ErrInvalidParam), http.StatusBadRequest)
	}
	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	if projectID == "" || recordID == "" {
		return nil, facing.WithStatus(facing.New(contenttemplateenums.ErrInvalidParam), http.StatusBadRequest)
	}
	tpl, gerr := h.svc.Get(c.Request().Context(), &contenttemplatedto.GetReq{ID: recordID, ProjectID: projectID})
	if gerr != nil {
		return nil, gerr
	}
	if tpl == nil {
		return nil, facing.WithStatus(contenttemplateenums.Err(contenttemplateenums.ErrNotFound), http.StatusNotFound)
	}
	if err := h.assignments.Replace(c.Request().Context(), contentTemplateAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
