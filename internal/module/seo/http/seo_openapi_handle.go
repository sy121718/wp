package seohttp

import (
	"context"
	"fmt"

	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type seoOpenAPIService interface {
	OpenAPIResearch(context.Context, *seodto.OpenAPIResearchQuery) (*seodto.OpenAPIResearchResp, error)
	OpenAPIAudit(ctx context.Context, projectID string, runID int64) (*seodto.OpenAPIAuditResp, error)
	SyncSitemap(ctx context.Context, projectID, rawURL string, siteID ...string) error
}

var _ seoOpenAPIService = (*seoservice.Service)(nil)

type seoOpenAPIHandle struct {
	svc seoOpenAPIService
}

func (h *seoOpenAPIHandle) Audit(c *web.Ctx) (any, error) {
	q, err := binding.Query[seodto.OpenAPIAuditQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.OpenAPIAudit(c.Context(), q.ProjectID, q.Run)
}

func (h *seoOpenAPIHandle) SyncSitemap(c *web.Ctx) (any, error) {
	req, err := binding.JSON[seodto.OpenAPISitemapSyncReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	if mw.IsDryRun(c) {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would sync sitemap %s for project %s site %s", req.URL, req.ProjectID, req.SiteID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "siteId": req.SiteID, "url": req.URL},
		}, nil
	}
	if err := h.svc.SyncSitemap(c.Context(), req.ProjectID, req.URL, req.SiteID); err != nil {
		return nil, err
	}
	return map[string]any{"projectId": req.ProjectID, "siteId": req.SiteID, "url": req.URL, "synced": true}, nil
}

func (h *seoOpenAPIHandle) Research(c *web.Ctx) (any, error) {
	q, err := binding.Query[seodto.OpenAPIResearchQuery](c)
	if err != nil {
		return nil, err
	}
	if err = mw.RequireDelegateScope(c, q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.OpenAPIResearch(c.Context(), q)
}
