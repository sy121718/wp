package analyticshttp

import (
	"net/http"
	"strings"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type analyticsOpenAPIHandle struct {
	svc analyticscontract.AnalyticsService
}

func (h *analyticsOpenAPIHandle) Summary(c *web.Ctx) {
	req, err := binding.ParseQuery[analyticsdto.SummaryReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if scope := mw.OpenAPIProjectScope(c); scope != "" {
		if strings.TrimSpace(req.ProjectID) == "" {
			req.ProjectID = scope
		} else if !mw.OpenAPIProjectAllowed(c, req.ProjectID) {
			response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
			return
		}
	}
	res, err := h.svc.Summary(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, analyticsErrScene, err)
		return
	}
	response.Success(c, res)
}
