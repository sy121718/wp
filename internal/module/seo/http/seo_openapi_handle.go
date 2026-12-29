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

type seoOpenAPIHandle struct {
	openAPIResearch func(ctx context.Context, q *seodto.OpenAPIResearchQuery) (*seodto.OpenAPIResearchResp, error)
	openAPIAudit    func(ctx context.Context, projectID string, runID int64) (*seodto.OpenAPIAuditResp, error)
	syncSitemap     func(ctx context.Context, projectID, rawURL string, siteID ...string) error
}

func newSEOOpenAPIHandle(svc *seoservice.Service) *seoOpenAPIHandle {
	return &seoOpenAPIHandle{
		openAPIResearch: svc.OpenAPIResearch,
		openAPIAudit:    svc.OpenAPIAudit,
		syncSitemap:     svc.SyncSitemap,
	}
}

func (h *seoOpenAPIHandle) Audit(c *web.Ctx) (any, error) {
	q, err := binding.Query[seodto.OpenAPIAuditQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.openAPIAudit(c.Context(), q.ProjectID, q.Run)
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
	if err := h.syncSitemap(c.Context(), req.ProjectID, req.URL, req.SiteID); err != nil {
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
	return h.openAPIResearch(c.Context(), q)
}
