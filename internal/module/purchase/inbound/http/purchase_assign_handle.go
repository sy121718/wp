package purchasehttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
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
func (h *Handle) myPurchaseIDs(c *web.Ctx) ([]string, error) {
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
	return h.assignments.VisibleRecordIDs(c.Request().Context(), purchaseAssignModule, uid, roles)
}

// PurchaseAssignForm 渲染采购单分配抽屉。
func (h *Handle) PurchaseAssignForm(c *web.Ctx) (any, error) {
	query, err := binding.Query[purchasedto.PurchaseAssignQueryReq](c)
	if err != nil {
		return nil, err
	}

	projectID := strings.TrimSpace(query.ProjectID)
	recordID := strings.TrimSpace(query.RecordID)
	if projectID == "" || recordID == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.GetPurchaseOrder(ctx, &purchasedto.GetPurchaseOrderReq{
		ID: recordID, ProjectID: projectID,
	})
	if err != nil {
		return nil, err
	}

	view := &assignment.FormView{
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  recordID,
	}

	subjects, err := h.assignments.Subjects(ctx, purchaseAssignModule, recordID)
	if err != nil {
		return nil, err
	}

	checked := assignment.Checked(subjects)

	catalog, err := h.assignables.AssignableSubjects(ctx)
	if err != nil {
		return nil, err
	}

	view.Admins, view.Roles = assignment.FillOptions(catalog, checked)

	return view, nil
}

// PurchaseAssignSave 整体替换采购单的分配。
func (h *Handle) PurchaseAssignSave(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.PurchaseAssignFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	if projectID == "" || recordID == "" {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	_, err = h.svc.GetPurchaseOrder(ctx, &purchasedto.GetPurchaseOrderReq{
		ID: recordID, ProjectID: projectID,
	})
	if err != nil {
		return err
	}

	err = h.assignments.Replace(ctx, purchaseAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c))
	if err != nil {
		return err
	}

	return nil
}
