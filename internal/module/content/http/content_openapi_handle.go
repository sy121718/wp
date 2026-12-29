package contenthttp

import (
	"context"
	"fmt"
	"strings"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type contentOpenAPIStore interface {
	Create(ctx context.Context, req *contentdto.CreateReq) (res *contentdto.ContentResp, err error)
	Delete(ctx context.Context, req *contentdto.DeleteReq) (err error)
	Get(ctx context.Context, req *contentdto.GetReq) (res *contentdto.ContentResp, err error)
	List(ctx context.Context, req *contentdto.ListReq) (list []*contentdto.ContentResp, err error)
	ListAllArticleCategories(ctx context.Context, projectID string) ([]*contentdto.ContentResp, error)
	Update(ctx context.Context, req *contentdto.UpdateReq) (res *contentdto.ContentResp, err error)
}

type contentOpenAPIHandle struct {
	svc contentOpenAPIStore
}

func (h *contentOpenAPIHandle) ListArticles(c *web.Ctx) (any, error) {
	req, err := binding.Query[contentdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.EntityType) == "" {
		req.EntityType = contentcontract.EntityTypeArticle
	}
	return h.svc.List(c.Context(), req)
}

func (h *contentOpenAPIHandle) GetArticle(c *web.Ctx) (any, error) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		return nil, &response.ParamIssue{Hint: "id is required", Details: []response.FieldDetail{{Field: "id", Code: "required", Message: "id is required"}}}
	}
	q, err := binding.Query[contentdto.OpenAPIProjectQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.Get(c.Context(), &contentdto.GetReq{ProjectID: q.ProjectID, ID: id})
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

func (h *contentOpenAPIHandle) CreateArticle(c *web.Ctx) (any, error) {
	req, err := binding.JSON[contentdto.OpenAPIArticleCreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execCreateArticle(c.Context(), req, mw.IsDryRun(c))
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

func (h *contentOpenAPIHandle) UpdateArticle(c *web.Ctx) (any, error) {
	req, err := binding.JSON[contentdto.OpenAPIArticlePatchReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.execUpdateArticle(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.IsDryRun(c))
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

func (h *contentOpenAPIHandle) DeleteArticle(c *web.Ctx) (any, error) {
	q, err := binding.Query[contentdto.OpenAPIProjectQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.execDeleteArticle(c.Context(), q.ProjectID, strings.TrimSpace(c.Param("id")), mw.IsDryRun(c))
}

func (h *contentOpenAPIHandle) ListArticleCategories(c *web.Ctx) (any, error) {
	q, err := binding.Query[contentdto.OpenAPIProjectQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.ListAllArticleCategories(c.Context(), q.ProjectID)
}
