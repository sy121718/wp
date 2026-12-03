package contenttemplatehttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/casbin"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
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
func (h *contentTemplatePageHandle) myContentTemplateIDs(c *gin.Context) ([]string, error) {
	if h.assignments == nil {
		return []string{}, nil
	}
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return []string{}, nil
	}
	roles, err := casbin.GetRoleCodesByUserID(strconv.FormatUint(uid, 10))
	if err != nil {
		return nil, err
	}
	return h.assignments.VisibleRecordIDs(c.Request.Context(), contentTemplateAssignModule, uid, roles)
}

// ContentTemplateAssignForm 渲染内容模板分配抽屉。
func (h *contentTemplatePageHandle) ContentTemplateAssignForm(c *gin.Context) {
	query, err := binding.ParseQuery[contenttemplatedto.ContentTemplateAssignQueryReq](c)
	if err != nil {
		pageview.FailParam(c, contentTemplateErrScene)
		return
	}
	projectID := strings.TrimSpace(query.ProjectID)
	recordID := strings.TrimSpace(query.RecordID)
	if projectID == "" || recordID == "" {
		pageview.FailParam(c, contentTemplateErrScene)
		return
	}
	tpl, gerr := h.templates.Get(c.Request.Context(), &contenttemplatedto.GetReq{ID: recordID})
	if gerr != nil {
		pageview.FailScene(c, contentTemplateErrScene, gerr)
		return
	}
	if tpl == nil {
		pageview.FailStatus(c, http.StatusNotFound, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrNotFound))
		return
	}
	view := &assignment.FormView{
		Action:    "/admin/content-templates/assign",
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  recordID,
	}
	subjects, serr := h.assignments.Subjects(c.Request.Context(), contentTemplateAssignModule, recordID)
	if serr != nil {
		pageview.FailScene(c, contentTemplateErrScene, serr)
		return
	}
	checked := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		checked[sub.Type+"\x00"+sub.Key] = true
	}
	catalog, cerr := h.assignables.AssignableSubjects(c.Request.Context())
	if cerr != nil {
		pageview.FailScene(c, contentTemplateErrScene, cerr)
		return
	}
	for _, item := range catalog {
		opt := assignment.Option{Type: item.Type, Key: item.Key, Label: item.Label}
		opt.Checked = checked[item.Type+"\x00"+item.Key]
		switch item.Type {
		case assignment.SubjectAdmin:
			view.Admins = append(view.Admins, opt)
		case assignment.SubjectRole:
			view.Roles = append(view.Roles, opt)
		}
	}
	pageview.RenderFragment(c, ContentTemplateAssignFormTemplate, view)
}

// ContentTemplateAssignSave 整体替换内容模板的分配。
func (h *contentTemplatePageHandle) ContentTemplateAssignSave(c *gin.Context) {
	form, err := binding.ParseForm[contenttemplatedto.ContentTemplateAssignFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			facing.New(contenttemplateenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	if projectID == "" || recordID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			facing.New(contenttemplateenums.ErrInvalidParam))
		return
	}
	tpl, gerr := h.templates.Get(c.Request.Context(), &contenttemplatedto.GetReq{ID: recordID})
	if gerr != nil {
		pageview.FailScene(c, contentTemplateErrScene, gerr)
		return
	}
	if tpl == nil {
		pageview.FailStatus(c, http.StatusNotFound, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrNotFound))
		return
	}
	if err := h.assignments.Replace(c.Request.Context(), contentTemplateAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c)); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}
