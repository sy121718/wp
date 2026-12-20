package seohttp

import (
	"context"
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

type seoOpenAPIService interface {
	OpenAPIAudit(ctx context.Context, projectID string, runID int64) (*seodto.OpenAPIAuditResp, error)
	SyncSitemap(ctx context.Context, projectID, rawURL string, siteID ...string) error
}

var _ seoOpenAPIService = (*seoservice.Service)(nil)

type seoOpenAPIHandle struct {
	svc seoOpenAPIService
}

func (h *seoOpenAPIHandle) Audit(c *web.Ctx) {
	q, err := binding.ParseQuery[seodto.OpenAPIAuditQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &q.ProjectID) {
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
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if mw.IsDryRun(c) {
		response.Success(c, response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would sync sitemap %s for project %s site %s", req.URL, req.ProjectID, req.SiteID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "siteId": req.SiteID, "url": req.URL},
		})
		return
	}
	if err := h.svc.SyncSitemap(c.Request().Context(), req.ProjectID, req.URL, req.SiteID); err != nil {
		response.OpenAPIErrorAuto(c, "seo.write", err)
		return
	}
	response.Success(c, map[string]any{"projectId": req.ProjectID, "siteId": req.SiteID, "url": req.URL, "synced": true})
}
