package analyticshttp

import (
	"strings"

	"github.com/gin-gonic/gin"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// SEOPageTemplate 是 SEO 控制台的模板。
const SEOPageTemplate = "admin/analytics/seo.html"

type seoPageHandle struct {
	analytics analyticscontract.AnalyticsService
	projects  projectcontract.ProjectService
}

// NewSEOPageHandle 构造 SEO 控制台控制器。
func NewSEOPageHandle(analytics analyticscontract.AnalyticsService,
	projects projectcontract.ProjectService) *seoPageHandle {
	return &seoPageHandle{analytics: analytics, projects: projects}
}

// SEOPage 渲染 SEO 控制台。取数失败同样走 JSON 早退：站点列表读不出来时页面
// 说什么都不对（既不是「还没有站点」，也不是「热门路径为空」），直接给真实状态。
func (h *seoPageHandle) SEOPage(c *gin.Context) {
	query, err := binding.ParseQuery[analyticsdto.SEOPageQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}

	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		response.ErrorStatusAuto(c, analyticsErrScene, err)
		return
	}

	view := &analyticsdto.SEOPageResp{
		Menu:     "seo",
		Projects: projects,
		Paths:    []analyticsdto.PathCount{},
	}

	selected := strings.TrimSpace(query.Project)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	view.SelectedProject = selected

	if selected != "" && h.analytics != nil {
		summary, summaryErr := h.analytics.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID: selected,
			PathPage:  1,
			PathLimit: 10,
		})
		if summaryErr != nil {
			response.ErrorStatusAuto(c, analyticsErrScene, summaryErr)
			return
		}
		if summary != nil {
			view.Paths = summary.Paths
			view.HasPaths = len(summary.Paths) > 0
		}
	}

	pageview.RenderPage(c, SEOPageTemplate, view)
}
