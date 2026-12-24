package analyticshttp

import (
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsservice "go_wp/internal/module/analytics/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// SEOPage 渲染工程热门路径及可选体检站点。
func (h *Handle) SEOPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[analyticsdto.SEOPageQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()
	overview, err := analyticsservice.LoadSEOOverview(ctx, query.Project, h.projects, h.sites, h.svc)
	if err != nil {
		return nil, err
	}

	return overview, nil
}
