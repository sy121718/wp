package purchasehttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/casbin"
	pageview "go_wp/pkg/view"
)

const (
	purchaseAssignModule = "purchase"
	// PurchaseAssignFormTemplate 是采购单分配抽屉：模块表单外壳 + 公共字段片段。
	PurchaseAssignFormTemplate = "admin/purchase/drawers/purchase_assign_form.html"
)

func purchaseListPath(mineOnly bool) string {
	if mineOnly {
		return "/admin/my/purchases"
	}
	return purchasesPath
}

// myPurchaseIDs 返回分配给我或我的角色的采购单 id。
func (h *purchasePageHandle) myPurchaseIDs(c *gin.Context) ([]string, error) {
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
	return h.assignments.VisibleRecordIDs(c.Request.Context(), purchaseAssignModule, uid, roles)
}

// PurchaseAssignForm 渲染采购单分配抽屉。
func (h *purchasePageHandle) PurchaseAssignForm(c *gin.Context) {
	query, err := binding.ParseQuery[purchasedto.PurchaseAssignQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	projectID := strings.TrimSpace(query.ProjectID)
	recordID := strings.TrimSpace(query.RecordID)
	if projectID == "" || recordID == "" {
		pageview.FailParam(c, "purchase")
		return
	}
	if _, gerr := h.purchase.GetPurchaseOrder(c.Request.Context(), &purchasedto.GetPurchaseOrderReq{
		ID: recordID, ProjectID: projectID,
	}); gerr != nil {
		pageview.FailScene(c, "purchase", gerr)
		return
	}
	view := &assignment.FormView{
		Action:    "/admin/inventory/purchases/assign",
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  recordID,
	}
	subjects, serr := h.assignments.Subjects(c.Request.Context(), purchaseAssignModule, recordID)
	if serr != nil {
		pageview.FailScene(c, "purchase", serr)
		return
	}
	checked := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		checked[sub.Type+"\x00"+sub.Key] = true
	}
	catalog, cerr := h.assignables.AssignableSubjects(c.Request.Context())
	if cerr != nil {
		pageview.FailScene(c, "purchase", cerr)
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
	pageview.RenderFragment(c, PurchaseAssignFormTemplate, view)
}

// PurchaseAssignSave 整体替换采购单的分配。
func (h *purchasePageHandle) PurchaseAssignSave(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.PurchaseAssignFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "purchase",
			purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	if projectID == "" || recordID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, "purchase",
			purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if _, gerr := h.purchase.GetPurchaseOrder(c.Request.Context(), &purchasedto.GetPurchaseOrderReq{
		ID: recordID, ProjectID: projectID,
	}); gerr != nil {
		pageview.FailScene(c, "purchase", gerr)
		return
	}
	if err := h.assignments.Replace(c.Request.Context(), purchaseAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c)); err != nil {
		pageview.FailScene(c, "purchase", err)
		return
	}
	pageview.Success(c)
}
