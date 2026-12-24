package orderhttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// OrderAssignFormTemplate 是通用分配抽屉的公共模板。
const OrderAssignFormTemplate = "admin/order/drawers/order_assign_form.html"

const orderAssignModule = "order"

// OrderAssignForm 渲染订单分配抽屉：当前分配 + 管理员/角色候选。
func (h *Handle) OrderAssignForm(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[orderdto.OrderAssignQuery](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(query.ProjectID)
	orderID := orderQueryID(query.OrderID)
	if projectID == "" || orderID == 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	det, err := h.svc.GetOrder(c.Request().Context(), &orderdto.GetOrderReq{
		ProjectID: projectID, OrderID: orderID,
	})
	if err != nil {
		return nil, err
	}
	if det == nil || det.Head == nil {
		return nil, facing.WithStatus(orderenums.Err(orderenums.ErrOrderNotFound), http.StatusNotFound)
	}

	view := &assignment.FormView{
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  strconv.FormatUint(orderID, 10),
	}
	subjects, serr := h.assignments.Subjects(c.Request().Context(), orderAssignModule, view.RecordID)
	if serr != nil {
		view.LoadErr = orderFacingError(c, serr)
	}
	checked := assignment.Checked(subjects)
	catalog, cerr := h.assignables.AssignableSubjects(c.Request().Context())
	if cerr != nil {
		view.LoadErr = firstNonEmpty(view.LoadErr, orderFacingError(c, cerr))
	}
	view.Admins, view.Roles = assignment.FillOptions(catalog, checked)
	return c.Fragment(OrderAssignFormTemplate, view), nil
}

// OrderAssignSave 整体替换一条订单的分配；空集合等于取消全部分配。
func (h *Handle) OrderAssignSave(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.OrderAssignFormReq](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	orderID, perr := strconv.ParseUint(recordID, 10, 64)
	if projectID == "" || perr != nil || orderID == 0 {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	det, err := h.svc.GetOrder(c.Request().Context(), &orderdto.GetOrderReq{
		ProjectID: projectID, OrderID: orderID,
	})
	if err != nil {
		return nil, err
	}
	if det == nil || det.Head == nil {
		return nil, orderenums.Err(orderenums.ErrOrderNotFound)
	}
	if err := h.assignments.Replace(c.Request().Context(), orderAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes), builtin.CurrentUserID(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
