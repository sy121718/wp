package carthttp

import (
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	cartdto "go_wp/internal/module/cart/dto"
	cartservice "go_wp/internal/module/cart/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// CartAdminHandle 是购物车模块的后台页面处理器（弃购购物车列表）。
type CartAdminHandle struct {
	svc      *cartservice.Service
	projects projectcontract.ProjectLister
}

func (h *CartAdminHandle) projectList(c *web.Ctx) []projectcontract.ProjectResp {
	if h.projects == nil {
		return nil
	}
	list, err := h.projects.List(c.Context())
	if err != nil {
		return nil
	}
	return list
}

func currentOperatorID(c *web.Ctx) string {
	return strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10)
}

// AbandonedCartsPage 渲染后台「弃购购物车」列表页。
func (h *CartAdminHandle) AbandonedCartsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[cartdto.AbandonedCartsQuery](c)
	if err != nil {
		return nil, err
	}
	return c.Respond(h.svc.AbandonedCartsPageData(c.Context(), h.projectList(c), q))
}

// CartSettingsSave 保存购物车/弃购设置（追踪开关、判定分钟）。
func (h *CartAdminHandle) CartSettingsSave(c *web.Ctx) error {
	form, err := binding.Form[cartdto.CartSettingsFormReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveCartSettingsFromForm(c.Context(), form, currentOperatorID(c), builtin.OperatorName(c))
}

// RecoveryCoupon 为一条弃购快照生成召回优惠券（已有券码时幂等返回）。
func (h *CartAdminHandle) RecoveryCoupon(c *web.Ctx) error {
	form, err := binding.Form[cartdto.CartRecoveryCouponReq](c)
	if err != nil {
		return err
	}
	_, err = h.svc.CreateRecoveryCoupon(c.Context(), strings.TrimSpace(form.ProjectID),
		strings.TrimSpace(form.SnapshotID), uint64(builtin.CurrentUserID(c)), builtin.OperatorName(c))
	return err
}

// RecoveryEmail 给一条弃购快照发送挽回邮件。
func (h *CartAdminHandle) RecoveryEmail(c *web.Ctx) error {
	form, err := binding.Form[cartdto.CartRecoveryCouponReq](c)
	if err != nil {
		return err
	}
	return h.svc.SendRecoveryEmailFromForm(c.Context(), form, uint64(builtin.CurrentUserID(c)), h.projectList(c))
}
