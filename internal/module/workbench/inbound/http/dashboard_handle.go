package workbenchhttp

import (
	"net/http"

	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const DashboardPageTemplate = "admin/dashboard"

type dashboardResult workbenchdto.DashboardPageResp

func (d dashboardResult) PageStatus() int {
	if d.Overview != nil && len(d.Overview.FailedBlocks) > 0 {
		return http.StatusInternalServerError
	}
	return http.StatusOK
}
func (dashboardResult) PageNoStore() bool { return true }

func (h *Handle) Dashboard(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[workbenchdto.DashboardQueryReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	data, err := h.dashboard.Overview(c.Request().Context(), q, workbenchservice.DashboardAccess{
		Orders:    pageview.CanAccess(c, "/admin/orders/overview"),
		Customers: pageview.CanAccess(c, "/api/customer/list"),
		Analytics: pageview.CanAccess(c, "/api/analytics/summary"),
	})
	if err != nil {
		return nil, err
	}
	return c.View(DashboardPageTemplate, &dashboardResult{Title: workbenchenums.MsgDashboardTitle, Overview: data}), nil
}
