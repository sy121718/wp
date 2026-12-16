package seohttp

import (
	"fmt"
	"net/http"

	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type seoOpenAPIHandle struct {
	svc *seoservice.Service
}

func (h *seoOpenAPIHandle) Audit(c *web.Ctx) {
	q, err := binding.ParseQuery[seodto.OpenAPIAuditQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIProjectAllowed(c, q.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.OpenAPIAudit(c.Request().Context(), q.ProjectID, q.Run)
	if err != nil {
		response.OpenAPIErrorAuto(c, "seo", err)
		return
	}
	response.Success(c, res)
}

func (h *seoOpenAPIHandle) SyncSitemap(c *web.Ctx) {
	req, err := binding.ParseJSON[seodto.OpenAPISitemapSyncReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIProjectAllowed(c, req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if mw.IsDryRun(c) {
		response.Success(c, response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would sync sitemap %s for project %s", req.URL, req.ProjectID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "url": req.URL},
		})
		return
	}
	if err := h.svc.SyncSitemap(c.Request().Context(), req.ProjectID, req.URL); err != nil {
		response.OpenAPIErrorAuto(c, "seo.write", err)
		return
	}
	response.Success(c, map[string]any{"projectId": req.ProjectID, "url": req.URL, "synced": true})
}
