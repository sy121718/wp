package analyticshttp

import (
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsservice "go_wp/internal/module/analytics/service"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// SEOPageTemplate 是 SEO 控制台的模板。
const SEOPageTemplate = "admin/analytics/seo.html"

// SEOPage 渲染工程热门路径及可选体检站点。
func (h *Handle) SEOPage(c *web.Ctx) {
	query, err := binding.Query[analyticsdto.SEOPageQuery](c)
	if err != nil {
		pageview.FailScene(c, analyticsErrScene, err)
		return
	}
	overview, err := analyticsservice.LoadSEOOverview(c.Request().Context(), query.Project, h.projects, h.sites, h.svc)
	if err != nil {
		pageview.FailScene(c, analyticsErrScene, err)
		return
	}
	pageview.RenderPage(c, SEOPageTemplate, overview)
}
