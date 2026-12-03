package orderhttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// OrderAssignFormTemplate 是通用分配抽屉的公共模板。
const OrderAssignFormTemplate = "admin/order/drawers/order_assign_form.html"

const orderAssignModule = "order"

// OrderAssignForm 渲染订单分配抽屉：当前分配 + 管理员/角色候选。
func (h *orderPageHandle) OrderAssignForm(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.OrderAssignQuery](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	projectID := strings.TrimSpace(query.ProjectID)
	orderID := orderQueryID(query.OrderID)
	if projectID == "" || orderID == 0 {
		pageview.FailParam(c, orderErrScene)
		return
	}
	det, gerr := h.orders.GetOrder(c.Request.Context(), &orderdto.GetOrderReq{
		ProjectID: projectID, OrderID: orderID,
	})
	if gerr != nil {
		pageview.FailScene(c, orderErrScene, gerr)
		return
	}
	if det == nil || det.Head == nil {
		pageview.FailStatus(c, http.StatusNotFound, orderErrScene,
			orderenums.Err(orderenums.ErrOrderNotFound))
		return
	}

	view := &assignment.FormView{
		Action:    "/admin/orders/assign",
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  strconv.FormatUint(orderID, 10),
	}
	subjects, serr := h.assignments.Subjects(c.Request.Context(), orderAssignModule, view.RecordID)
	if serr != nil {
		view.LoadErr = orderFacingError(c, serr)
	}
	checked := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		checked[sub.Type+"\x00"+sub.Key] = true
	}
	catalog, cerr := h.assignables.AssignableSubjects(c.Request.Context())
	if cerr != nil {
		view.LoadErr = firstNonEmpty(view.LoadErr, orderFacingError(c, cerr))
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
	pageview.RenderFragment(c, OrderAssignFormTemplate, view)
}

// OrderAssignSave 整体替换一条订单的分配；空集合等于取消全部分配。
func (h *orderPageHandle) OrderAssignSave(c *gin.Context) {
	form, err := binding.ParseForm[orderdto.OrderAssignFormReq](c)
	if err != nil {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	orderID, perr := strconv.ParseUint(recordID, 10, 64)
	if projectID == "" || perr != nil || orderID == 0 {
		orderWriteBadInput(c, orderenums.ErrInvalidParam)
		return
	}
	det, gerr := h.orders.GetOrder(c.Request.Context(), &orderdto.GetOrderReq{
		ProjectID: projectID, OrderID: orderID,
	})
	if gerr != nil {
		orderWriteFail(c, gerr)
		return
	}
	if det == nil || det.Head == nil {
		orderWriteFail(c, orderenums.Err(orderenums.ErrOrderNotFound))
		return
	}
	if err := h.assignments.Replace(c.Request.Context(), orderAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes), builtin.CurrentUserID(c)); err != nil {
		orderWriteFail(c, err)
		return
	}
	pageview.Success(c)
}
