package workbenchhttp

import (
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type dashboardResult workbenchdto.DashboardPageResp

func (d dashboardResult) PageStatus() int {
	if d.Overview != nil && len(d.Overview.FailedBlocks) > 0 {
		return http.StatusInternalServerError
	}
	return http.StatusOK
}
func (dashboardResult) PageNoStore() bool { return true }

// resolveHomeTab 按任务书 3.1 优先级决定首页双标签落点：
// 显式合法且有权的深链 > 个人偏好 > 系统设置 > 出厂概览。
func resolveHomeTab(explicitTab, taskID, personalPref, systemDefault, lastTab string, canUseAI bool) (active string, forbidden bool) {
	explicitTab = strings.ToLower(strings.TrimSpace(explicitTab))
	taskID = strings.TrimSpace(taskID)
	if explicitTab == "ai" || taskID != "" {
		if !canUseAI {
			return "", true
		}
		return "ai", false
	}
	if explicitTab == "overview" {
		return "overview", false
	}
	mode := strings.TrimSpace(personalPref)
	if mode == "" || mode == "system" {
		mode = strings.TrimSpace(systemDefault)
	}
	if mode == "last" {
		if lastTab == "ai" && canUseAI {
			return "ai", false
		}
		return "overview", false
	}
	if mode == "ai" && canUseAI {
		return "ai", false
	}
	return "overview", false
}

func (h *Handle) Dashboard(c *web.Ctx) (any, error) {
	q, err := binding.Query[workbenchdto.DashboardQueryReq](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	canUseAI := pageview.CanAccess(c, "/api/ai/chat", http.MethodPost)

	systemDefault := "overview"
	if h.aiConfig != nil {
		if defs, derr := h.aiConfig.AIWorkbenchDefaults(ctx); derr == nil && defs.DefaultHomeTab != "" {
			systemDefault = defs.DefaultHomeTab
		}
	}
	personalPref := "system"
	lastTab := ""
	projectID := strings.TrimSpace(q.Project)
	siteID := strings.TrimSpace(q.Site)
	if h.homePrefs != nil {
		if uid := builtin.CurrentUserID(c); uid > 0 {
			if hp, herr := h.homePrefs.GetHomeTabPref(ctx, uid); herr == nil {
				if hp.Pref != "" {
					personalPref = hp.Pref
				}
				lastTab = hp.LastByScope[projectID+":"+siteID]
			}
		}
	}
	activeTab, forbidden := resolveHomeTab(q.Tab, q.Task, personalPref, systemDefault, lastTab, canUseAI)
	if forbidden {
		return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}

	data, err := h.dashboard.Overview(ctx, q, workbenchservice.DashboardAccess{
		Orders:    pageview.CanAccess(c, "/admin/orders/overview"),
		Customers: pageview.CanAccess(c, "/api/customer/list"),
		Analytics: pageview.CanAccess(c, "/api/analytics/summary"),
	})
	if err != nil {
		return nil, err
	}
	return &dashboardResult{
		Title:            workbenchenums.MsgDashboardTitle,
		Overview:         data,
		ActiveHomeTab:    activeTab,
		CanUseAI:         canUseAI,
		HomeTabPref:      personalPref,
		SystemDefaultTab: systemDefault,
		InitialTaskID:    strings.TrimSpace(q.Task),
		ActiveProjectID:  projectID,
		ActiveSiteID:     siteID,
	}, nil
}

// OpenOverview 沿用后台对应权限，同时核验代调令牌的 scope。
func (h *Handle) OpenOverview(c *web.Ctx) {
	req, e := binding.ParseQuery[workbenchdto.MetricsQuery](c)
	if e != nil {
		response.OpenAPIBindError(c, e)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, 403, enums.ErrPermissionDenied, "", nil)
		return
	}
	access := workbenchservice.DashboardAccess{
		Orders:    mw.OpenAPIRouteAllowed(c, web.APIRoute{Pattern: "/admin/orders/overview", Method: http.MethodGet}),
		Customers: mw.OpenAPIRouteAllowed(c, web.APIRoute{Pattern: "/api/customer/list", Method: http.MethodGet}),
		Analytics: mw.OpenAPIRouteAllowed(c, web.APIRoute{Pattern: "/api/analytics/summary", Method: http.MethodGet}),
	}
	data, e := h.dashboard.Metrics(c.Request().Context(), req, access)
	if e != nil {
		response.OpenAPIErrorAuto(c, "overview", e)
		return
	}
	response.Success(c, data)
}
