package analyticshttp

import (
	analyticsdto "go_wp/internal/module/analytics/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

func (h *Handle) OpenAPISummary(c *web.Ctx) (any, error) {
	req, err := binding.Query[analyticsdto.SummaryReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.LoadSummary(c.Context(), req)
}
