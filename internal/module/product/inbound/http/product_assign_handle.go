package producthttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/casbin"
	pageview "go_wp/pkg/view"
)

const (
	productAssignModule = "product"
	// ProductAssignFormTemplate 是通用分配抽屉的公共模板。
	ProductAssignFormTemplate = "admin/product/drawers/product_assign_form.html"
)

func productBasePath(mineOnly bool) string {
	if mineOnly {
		return "/admin/my/products"
	}
	return "/admin/products"
}

// myProductIDs 返回分配给我或我的角色的商品 id。
func (h *ProductPageHandle) myProductIDs(c *gin.Context) ([]string, error) {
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
	return h.assignments.VisibleRecordIDs(c.Request.Context(), productAssignModule, uid, roles)
}

// ProductAssignForm 渲染商品分配抽屉。
func (h *ProductPageHandle) ProductAssignForm(c *gin.Context) {
	query, err := binding.ParseQuery[productdto.ProductAssignQueryReq](c)
	if err != nil {
		pageview.FailParam(c, productErrScene)
		return
	}
	projectID := strings.TrimSpace(query.ProjectID)
	recordID := strings.TrimSpace(query.RecordID)
	if projectID == "" || recordID == "" {
		pageview.FailParam(c, productErrScene)
		return
	}
	product, gerr := h.products.Get(c.Request.Context(), &productdto.GetReq{ProjectID: projectID, ID: recordID})
	if gerr != nil {
		pageview.FailScene(c, productErrScene, gerr)
		return
	}
	if product == nil {
		pageview.FailStatus(c, http.StatusNotFound, productErrScene,
			productenums.Err(productenums.ErrNotFound))
		return
	}
	view := &assignment.FormView{
		Action:    "/admin/products/assign",
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  recordID,
	}
	subjects, serr := h.assignments.Subjects(c.Request.Context(), productAssignModule, recordID)
	if serr != nil {
		pageview.FailScene(c, productErrScene, serr)
		return
	}
	checked := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		checked[sub.Type+"\x00"+sub.Key] = true
	}
	catalog, cerr := h.assignables.AssignableSubjects(c.Request.Context())
	if cerr != nil {
		pageview.FailScene(c, productErrScene, cerr)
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
	pageview.RenderFragment(c, ProductAssignFormTemplate, view)
}

// ProductAssignSave 整体替换商品的分配。
func (h *ProductPageHandle) ProductAssignSave(c *gin.Context) {
	form, err := binding.ParseForm[productdto.ProductAssignFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene,
			productenums.Err(productenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	if projectID == "" || recordID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, productErrScene,
			productenums.Err(productenums.ErrInvalidParam))
		return
	}
	if _, gerr := h.products.Get(c.Request.Context(), &productdto.GetReq{ProjectID: projectID, ID: recordID}); gerr != nil {
		pageview.FailScene(c, productErrScene, gerr)
		return
	}
	if err := h.assignments.Replace(c.Request.Context(), productAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes), builtin.CurrentUserID(c)); err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.Success(c)
}
