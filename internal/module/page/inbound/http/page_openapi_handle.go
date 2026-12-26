package pagehttp

import (
	"context"
	"fmt"
	"strings"

	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type pageOpenAPIHandle struct {
	svc *pageservice.Service
}

func (h *pageOpenAPIHandle) ListPages(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.ListReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.List(c.Context(), req)
}

func (h *pageOpenAPIHandle) GetPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[pagedto.OpenAPIPageProjectQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.Detail(c.Context(), &pagedto.DetailReq{ProjectID: q.ProjectID, ID: strings.TrimSpace(c.Param("id"))})
}

func (h *pageOpenAPIHandle) execCreatePage(ctx context.Context, req *pagedto.CreateReq, dryRun bool) (any, error) {
	if dryRun {
		vresp, verr := h.svc.ValidateCandidate(ctx, &pagedto.ValidateCandidateReq{
			ProjectID: req.ProjectID, SiteID: req.SiteID, DraftPath: req.DraftPath, Document: req.DraftDocument,
		})
		if verr != nil {
			return nil, verr
		}
		var warnings []string
		for _, iss := range vresp.Issues {
			warnings = append(warnings, fmt.Sprintf("[%s] %s (%s): %s", iss.Code, iss.NodeID, iss.Field, iss.Message))
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would create page %s (%s)", req.DraftPath, req.Kind),
			WouldAffectCount: 1,
			Warnings:         warnings,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "siteId": req.SiteID, "kind": req.Kind, "draftPath": req.DraftPath, "valid": vresp.Valid, "issues": vresp.Issues},
		}, nil
	}
	return h.svc.Create(ctx, req)
}

func (h *pageOpenAPIHandle) ValidateCandidate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.ValidateCandidateReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ValidateCandidate(c.Context(), req)
}

func (h *pageOpenAPIHandle) ApplySelectionCandidate(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.SelectionPatchReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ApplySelectionCandidate(c.Context(), req)
}

func (h *pageOpenAPIHandle) CreatePage(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execCreatePage(c.Context(), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) execUpdatePage(ctx context.Context, id string, req *pagedto.OpenAPIPagePatchReq, dryRun bool) (any, error) {
	if req.ProjectID != "" {
		current, err := h.svc.Detail(ctx, &pagedto.DetailReq{ProjectID: req.ProjectID, ID: id})
		if err != nil {
			return nil, err
		}
		if dryRun {
			if current.DraftVersion != req.ExpectedVersion {
				return nil, pageservice.ErrDraftVersionConflict
			}
			return response.DryRunResult{
				DryRun:           true,
				Summary:          fmt.Sprintf("Would update page %s at v%d", req.DraftPath, current.DraftVersion),
				WouldAffectCount: 1,
				DiffPreview:      map[string]any{"id": id, "draftPath": req.DraftPath, "expectedVersion": req.ExpectedVersion},
				PreviewURL:       fmt.Sprintf("/workbench?projectId=%s&pageId=%s", req.ProjectID, id),
			}, nil
		}
	} else if dryRun {
		current, err := h.svc.Detail(ctx, &pagedto.DetailReq{ProjectID: req.ProjectID, ID: id})
		if err != nil {
			return nil, err
		}
		if current.DraftVersion != req.ExpectedVersion {
			return nil, pageservice.ErrDraftVersionConflict
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would update page %s at v%d", req.DraftPath, current.DraftVersion),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": id, "draftPath": req.DraftPath, "expectedVersion": req.ExpectedVersion},
			PreviewURL:       fmt.Sprintf("/workbench?projectId=%s&pageId=%s", req.ProjectID, id),
		}, nil
	}
	return h.svc.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID: id, ExpectedVersion: req.ExpectedVersion, DraftPath: req.DraftPath, DraftDocument: req.DraftDocument,
	})
}

func (h *pageOpenAPIHandle) UpdatePage(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.OpenAPIPagePatchReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execUpdatePage(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) execDeletePage(ctx context.Context, projectID, id string, dryRun bool) (any, error) {
	if projectID != "" || dryRun {
		current, err := h.svc.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: id})
		if err != nil {
			return nil, err
		}
		if dryRun {
			return response.DryRunResult{
				DryRun:           true,
				Summary:          fmt.Sprintf("Would delete page %s (%s)", current.DraftPath, current.ID),
				WouldAffectCount: 1,
				DiffPreview:      map[string]any{"id": current.ID, "draftPath": current.DraftPath},
			}, nil
		}
	}
	if err := h.svc.Delete(ctx, &pagedto.DeleteReq{ID: id}); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "deleted": true}, nil
}

func (h *pageOpenAPIHandle) DeletePage(c *web.Ctx) (any, error) {
	q, err := binding.Query[pagedto.OpenAPIPageProjectQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.execDeletePage(c.Context(), q.ProjectID, strings.TrimSpace(c.Param("id")), mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) execBuildPage(ctx context.Context, id string, req *pagedto.OpenAPIPageBuildReq, dryRun bool) (any, error) {
	if h.svc != nil && req.ProjectID != "" {
		if _, err := h.svc.Detail(ctx, &pagedto.DetailReq{ProjectID: req.ProjectID, ID: id}); err != nil {
			return nil, err
		}
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would build page %s (lang=%q)", id, req.Lang),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"pageId": id, "lang": req.Lang, "expectedVersion": req.ExpectedVersion},
			PreviewURL:       fmt.Sprintf("/workbench?projectId=%s&pageId=%s", req.ProjectID, id),
		}, nil
	}
	return h.svc.Build(ctx, &pagedto.BuildReq{ID: id, ExpectedVersion: req.ExpectedVersion, Lang: req.Lang})
}

func (h *pageOpenAPIHandle) BuildPage(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.OpenAPIPageBuildReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execBuildPage(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) execPublishPage(ctx context.Context, id string, req *pagedto.OpenAPIPagePublishReq, dryRun bool) (any, error) {
	if h.svc != nil && req.ProjectID != "" {
		if _, err := h.svc.Detail(ctx, &pagedto.DetailReq{ProjectID: req.ProjectID, ID: id}); err != nil {
			return nil, err
		}
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would publish page %s (allLangs=%v, lang=%q)", id, req.AllLangs, req.Lang),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"pageId": id, "lang": req.Lang, "allLangs": req.AllLangs},
			PreviewURL:       fmt.Sprintf("/workbench?projectId=%s&pageId=%s", req.ProjectID, id),
		}, nil
	}
	if req.AllLangs {
		return h.svc.PublishAllLanguages(ctx, &pagedto.PublishReq{ID: id, Lang: req.Lang, AllLangs: true})
	}
	return h.svc.Publish(ctx, &pagedto.PublishReq{ID: id, Lang: req.Lang, AllLangs: req.AllLangs})
}

func (h *pageOpenAPIHandle) PublishPage(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.OpenAPIPagePublishReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execPublishPage(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) execRollbackPage(ctx context.Context, id string, req *pagedto.OpenAPIPageRollbackReq, dryRun bool) (any, error) {
	if h.svc != nil && req.ProjectID != "" {
		if _, err := h.svc.Detail(ctx, &pagedto.DetailReq{ProjectID: req.ProjectID, ID: id}); err != nil {
			return nil, err
		}
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would rollback page %s to hash %s", id, req.TargetHash),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"pageId": id, "targetHash": req.TargetHash, "lang": req.Lang},
		}, nil
	}
	return h.svc.Rollback(ctx, &pagedto.RollbackReq{ID: id, TargetHash: req.TargetHash, Lang: req.Lang})
}

func (h *pageOpenAPIHandle) RollbackPage(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.OpenAPIPageRollbackReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execRollbackPage(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) SEOPatrol(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.SEOPatrolReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.SEOPatrol(c.Context(), req)
}

func (h *pageOpenAPIHandle) InsertNode(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.NodeInsertReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.InsertNode(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) PatchNode(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.NodePatchReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.PatchNode(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) MoveNode(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.NodeMoveReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.MoveNode(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}

func (h *pageOpenAPIHandle) DeleteNode(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.NodeDeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.DeleteNode(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
}
