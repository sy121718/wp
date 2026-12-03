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
	"go_wp/pkg/casbin"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
)

const (
	couponAssignModule = "coupon"
	// CouponAssignFormTemplate 是优惠码分配抽屉：模块表单外壳 + 公共字段片段。
	CouponAssignFormTemplate = "admin/order/drawers/coupon_assign_form.html"
)

func couponBasePath(mineOnly bool) string {
	if mineOnly {
		return "/admin/my/coupons"
	}
	return "/admin/coupons"
}

// myCouponIDs 返回分配给我或我的角色的优惠码 id。
func (h *couponPageHandle) myCouponIDs(c *gin.Context) ([]uint64, error) {
	if h.assignments == nil {
		return []uint64{}, nil
	}
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return []uint64{}, nil
	}
	roles, err := casbin.GetRoleCodesByUserID(strconv.FormatUint(uid, 10))
	if err != nil {
		return nil, err
	}
	keys, err := h.assignments.VisibleRecordIDs(c.Request.Context(), couponAssignModule, uid, roles)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(keys))
	for _, key := range keys {
		if id, perr := strconv.ParseUint(key, 10, 64); perr == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// CouponAssignForm 渲染优惠码分配抽屉。
func (h *couponPageHandle) CouponAssignForm(c *gin.Context) {
	query, err := binding.ParseQuery[orderdto.CouponAssignQueryReq](c)
	if err != nil {
		pageview.FailParam(c, orderErrScene)
		return
	}
	projectID := strings.TrimSpace(query.ProjectID)
	couponID := orderQueryID(query.RecordID)
	if projectID == "" || couponID == 0 {
		pageview.FailParam(c, orderErrScene)
		return
	}
	cp, gerr := h.orders.GetCoupon(c.Request.Context(), couponID)
	if gerr != nil {
		pageview.FailScene(c, orderErrScene, gerr)
		return
	}
	if cp == nil || cp.ProjectID != projectID {
		pageview.FailStatus(c, http.StatusNotFound, orderErrScene,
			facing.New(orderenums.ErrCouponNotFound))
		return
	}
	recordID := strconv.FormatUint(couponID, 10)
	view := &assignment.FormView{
		Action:    "/admin/coupons/assign",
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  recordID,
	}
	subjects, serr := h.assignments.Subjects(c.Request.Context(), couponAssignModule, recordID)
	if serr != nil {
		pageview.FailScene(c, orderErrScene, serr)
		return
	}
	checked := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		checked[sub.Type+"\x00"+sub.Key] = true
	}
	catalog, cerr := h.assignables.AssignableSubjects(c.Request.Context())
	if cerr != nil {
		pageview.FailScene(c, orderErrScene, cerr)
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
	pageview.RenderFragment(c, CouponAssignFormTemplate, view)
}

// CouponAssignSave 整体替换优惠码的分配。
func (h *couponPageHandle) CouponAssignSave(c *gin.Context) {
	form, err := binding.ParseForm[orderdto.CouponAssignFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene,
			facing.New(orderenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	couponID := orderQueryID(form.RecordID)
	if projectID == "" || couponID == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, orderErrScene,
			facing.New(orderenums.ErrInvalidParam))
		return
	}
	cp, gerr := h.orders.GetCoupon(c.Request.Context(), couponID)
	if gerr != nil {
		pageview.FailScene(c, orderErrScene, gerr)
		return
	}
	if cp == nil || cp.ProjectID != projectID {
		pageview.FailStatus(c, http.StatusNotFound, orderErrScene,
			facing.New(orderenums.ErrCouponNotFound))
		return
	}
	if err := h.assignments.Replace(c.Request.Context(), couponAssignModule,
		strconv.FormatUint(couponID, 10), assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes),
		builtin.CurrentUserID(c)); err != nil {
		pageview.FailScene(c, orderErrScene, err)
		return
	}
	pageview.Success(c)
}
