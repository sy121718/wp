package carthttp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	cartservice "go_wp/internal/module/cart/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// CartAdminHandle 是购物车模块的后台页面处理器（弃购购物车列表）。
type CartAdminHandle struct {
	svc      *cartservice.Service
	projects projectcontract.ProjectLister
}

// AbandonedCartsPage 渲染后台「弃购购物车」列表页。
func (h *CartAdminHandle) AbandonedCartsPage(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	q, err := binding.Query[cartdto.AbandonedCartsQuery](c)
	if err != nil {
		return nil, err
	}
	var projects []projectcontract.ProjectResp
	if h.projects != nil {
		if list, lerr := h.projects.List(ctx); lerr == nil {
			projects = list
		}
	}
	selected := strings.TrimSpace(q.Project)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	res, lerr := h.svc.ListAbandonedCarts(ctx, selected, q.Status, q.Page, 20)
	if lerr != nil {
		return nil, lerr
	}
	settings, serr := h.svc.GetCartSettings(ctx, selected)
	if serr != nil {
		settings = &cartdto.CartSettingsResp{TrackingEnabled: true, AbandonAfterMinutes: 60}
	}
	stats := map[string]int64{}
	for _, st := range []string{"active", "abandoned", "completed"} {
		if r, serr := h.svc.ListAbandonedCarts(ctx, selected, st, 1, 1); serr == nil && r != nil {
			stats[st] = r.Total
		}
	}
	return c.View("admin/cart/abandoned_carts.html", web.Data{
		"Projects": projects, "SelectedProject": selected,
		"Rows": res.Rows, "Total": res.Total, "Page": res.Page, "Limit": res.Limit, "Status": res.Status,
		"Settings": settings, "TemplateOptions": h.svc.RecoveryTemplateOptions(ctx), "Stats": stats,
	}), nil
}

// AbandonedCartsPath 返回带当前筛选的分页链接（模板拼 query）。
func AbandonedCartsPath(project, status string) string {
	v := url.Values{}
	if project != "" {
		v.Set("project", project)
	}
	if status != "" {
		v.Set("status", status)
	}
	if len(v) == 0 {
		return "/admin/cart/abandoned"
	}
	return "/admin/cart/abandoned?" + v.Encode()
}

var _ = strconv.Itoa

// CartSettingsSave 保存购物车/弃购设置（追踪开关、判定分钟）。
func (h *CartAdminHandle) CartSettingsSave(c *web.Ctx) {
	form, err := binding.ParseForm[cartdto.CartSettingsFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "cart", cartenums.Err(cartenums.ErrInvalidParam))
		return
	}
	size, aerr := strconv.Atoi(strings.TrimSpace(form.AbandonAfterMinutes))
	if aerr != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "cart", cartenums.Err(cartenums.ErrInvalidParam))
		return
	}
	amount, _ := strconv.Atoi(strings.TrimSpace(form.RecoveryCouponAmount))
	days, _ := strconv.Atoi(strings.TrimSpace(form.RecoveryCouponExpireDays))
	in := &cartdto.CartSettingsResp{
		TrackingEnabled: form.TrackingEnabled == "1", AbandonAfterMinutes: size,
		RecoveryEnabled: form.RecoveryEnabled == "1", RecoveryCouponEnabled: form.RecoveryCouponEnabled == "1",
		RecoveryCouponType: strings.TrimSpace(form.RecoveryCouponType),
		RecoveryCouponAmount: amount, RecoveryCouponExpireDays: days,
		RecoveryEmailEnabled: form.RecoveryEmailEnabled == "1",
		RecoveryEmailTemplateKey: strings.TrimSpace(form.RecoveryEmailTemplateKey),
	}
	if serr := h.svc.SaveCartSettings(c.Request().Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); serr != nil {
		pageview.FailScene(c, "cart", serr)
		return
	}
	pageview.Success(c)
}

// RecoveryCoupon 为一条弃购快照生成召回优惠券（已有券码时幂等返回）。
func (h *CartAdminHandle) RecoveryCoupon(c *web.Ctx) {
	form, err := binding.ParseForm[cartdto.CartRecoveryCouponReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "cart", cartenums.Err(cartenums.ErrInvalidParam))
		return
	}
	if _, cerr := h.svc.CreateRecoveryCoupon(c.Request().Context(), strings.TrimSpace(form.ProjectID),
		strings.TrimSpace(form.SnapshotID), uint64(builtin.CurrentUserID(c)), builtin.OperatorName(c)); cerr != nil {
		pageview.FailScene(c, "cart", cerr)
		return
	}
	pageview.Success(c)
}

// RecoveryEmail 给一条弃购快照发送挽回邮件。
func (h *CartAdminHandle) RecoveryEmail(c *web.Ctx) {
	form, err := binding.ParseForm[cartdto.CartRecoveryCouponReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "cart", cartenums.Err(cartenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	siteName := ""
	if h.projects != nil {
		if list, lerr := h.projects.List(c.Request().Context()); lerr == nil {
			for _, p := range list {
				if p.ID == projectID {
					siteName = p.Name
					break
				}
			}
		}
	}
	if cerr := h.svc.SendRecoveryEmail(c.Request().Context(), projectID,
		strings.TrimSpace(form.SnapshotID), uint64(builtin.CurrentUserID(c)), siteName); cerr != nil {
		pageview.FailScene(c, "cart", cerr)
		return
	}
	pageview.Success(c)
}
