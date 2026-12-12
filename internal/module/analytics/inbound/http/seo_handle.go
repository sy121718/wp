package analyticshttp

import (
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// SEOPageTemplate 是 SEO 控制台的模板。
const SEOPageTemplate = "admin/analytics/seo.html"

// SEOPage 渲染 SEO 控制台。取数失败同样走 JSON 早退：站点列表读不出来时页面
// 说什么都不对（既不是「还没有站点」，也不是「热门路径为空」），直接给真实状态。
func (h *Handle) SEOPage(c *web.Ctx) {
	query, err := binding.ParseQuery[analyticsdto.SEOPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "analytics")
		return
	}

	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		pageview.FailScene(c, analyticsErrScene, err)
		return
	}

	view := &analyticsdto.SEOPageResp{
		Projects: projects,
		Paths:    []analyticsdto.PathCount{},
	}

	selected := projectcontract.PickSelected(query.Project, projects)
	view.SelectedProject = selected

	if selected != "" && h.svc != nil {
		summary, summaryErr := h.svc.Summary(ctx, &analyticscontract.SummaryReq{
			ProjectID: selected,
			PathPage:  1,
			PathLimit: 10,
		})
		if summaryErr != nil {
			pageview.FailScene(c, analyticsErrScene, summaryErr)
			return
		}
		if summary != nil {
			paths := make([]analyticsdto.PathCount, len(summary.Paths))
			copy(paths, summary.Paths)
			var maxViews int64
			for _, p := range paths {
				if p.Views > maxViews {
					maxViews = p.Views
				}
			}
			for i := range paths {
				paths[i].SharePct = utils.ShareBarWidth(float64(paths[i].Views), float64(maxViews))
			}
			view.Paths = paths
			view.HasPaths = len(paths) > 0
		}
	}

	pageview.RenderPage(c, SEOPageTemplate, view)
}
