package contenthttp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type contentOpenAPIHandle struct {
	svc contentcontract.ContentService
}

func (h *contentOpenAPIHandle) ListArticles(c *web.Ctx) {
	req, err := binding.ParseQuery[contentdto.ListReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if strings.TrimSpace(req.EntityType) == "" {
		req.EntityType = contentcontract.EntityTypeArticle
	}
	items, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, "content", err)
		return
	}
	response.Success(c, items)
}

func (h *contentOpenAPIHandle) GetArticle(c *web.Ctx) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.OpenAPIInvalidParams(c, "id is required", []response.FieldDetail{{Field: "id", Code: "required", Message: "id is required"}})
		return
	}
	q, err := binding.ParseQuery[contentdto.OpenAPIProjectQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &q.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	item, err := h.svc.Get(c.Request().Context(), &contentdto.GetReq{ProjectID: q.ProjectID, ID: id})
	if err != nil {
		response.OpenAPIErrorAuto(c, "content", err)
		return
	}
	response.Success(c, item)
}

func (h *contentOpenAPIHandle) execCreateArticle(ctx context.Context, req *contentdto.OpenAPIArticleCreateReq, dryRun bool) (any, error) {
	entityType := strings.TrimSpace(req.EntityType)
	if entityType == "" {
		entityType = contentcontract.EntityTypeArticle
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would create %s with slug %q", entityType, req.Slug),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "entityType": entityType, "slug": req.Slug},
		}, nil
	}
	return h.svc.Create(ctx, &contentdto.CreateReq{
		ProjectID: req.ProjectID, EntityType: entityType, Slug: req.Slug, Data: req.Data,
	})
}

func (h *contentOpenAPIHandle) CreateArticle(c *web.Ctx) {
	req, err := binding.ParseJSON[contentdto.OpenAPIArticleCreateReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.execCreateArticle(c.Request().Context(), req, mw.IsDryRun(c))
	if err != nil {
		response.OpenAPIErrorAuto(c, "content", err)
		return
	}
	response.Success(c, res)
}

func (h *contentOpenAPIHandle) execUpdateArticle(ctx context.Context, id string, req *contentdto.OpenAPIArticlePatchReq, dryRun bool) (any, error) {
	if dryRun {
		current, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: req.ProjectID, ID: id})
		if err != nil {
			return nil, err
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would update content %s (%s)", current.Slug, current.ID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": current.ID, "slug": req.Slug, "data": req.Data},
		}, nil
	}
	return h.svc.Update(ctx, &contentdto.UpdateReq{
		PatchArticle: true, ProjectID: req.ProjectID, ID: id, Slug: req.Slug, Data: req.Data,
	})
}

func (h *contentOpenAPIHandle) UpdateArticle(c *web.Ctx) {
	req, err := binding.ParseJSON[contentdto.OpenAPIArticlePatchReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.execUpdateArticle(c.Request().Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
	if err != nil {
		response.OpenAPIErrorAuto(c, "content", err)
		return
	}
	response.Success(c, res)
}

func (h *contentOpenAPIHandle) execDeleteArticle(ctx context.Context, projectID, id string, dryRun bool) (any, error) {
	if dryRun {
		item, err := h.svc.Get(ctx, &contentdto.GetReq{ProjectID: projectID, ID: id})
		if err != nil {
			return nil, err
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would delete content %s (%s)", item.Slug, item.ID),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": item.ID, "slug": item.Slug, "entityType": item.EntityType},
		}, nil
	}
	if err := h.svc.Delete(ctx, &contentdto.DeleteReq{ProjectID: projectID, ID: id}); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "deleted": true}, nil
}

func (h *contentOpenAPIHandle) DeleteArticle(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.OpenAPIProjectQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &q.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.execDeleteArticle(c.Request().Context(), q.ProjectID, strings.TrimSpace(c.Param("id")), mw.IsDryRun(c))
	if err != nil {
		response.OpenAPIErrorAuto(c, "content", err)
		return
	}
	response.Success(c, res)
}

func (h *contentOpenAPIHandle) ListArticleCategories(c *web.Ctx) {
	q, err := binding.ParseQuery[contentdto.OpenAPIProjectQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &q.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	items, err := h.svc.ListAllArticleCategories(c.Request().Context(), q.ProjectID)
	if err != nil {
		response.OpenAPIErrorAuto(c, "content", err)
		return
	}
	response.Success(c, items)
}
