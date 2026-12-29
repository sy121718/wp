package navigationhttp

import (
	"context"
	"fmt"

	navigationdto "go_wp/internal/module/navigation/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type navigationOpenAPIStore interface {
	Create(ctx context.Context, req *navigationdto.CreateReq) (res *navigationdto.NavigationResp, err error)
	List(ctx context.Context, req *navigationdto.ListReq) (list []*navigationdto.NavigationResp, err error)
}

type navigationOpenAPIHandle struct {
	svc navigationOpenAPIStore
}

func (h *navigationOpenAPIHandle) ListNavigations(c *web.Ctx) (any, error) {
	req, err := binding.Query[navigationdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.List(c.Context(), req)
}

func (h *navigationOpenAPIHandle) CreateNavigation(c *web.Ctx) (any, error) {
	req, err := binding.JSON[navigationdto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	if mw.IsDryRun(c) {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would create navigation item %q (%s) in %s", req.Title, req.Path, req.Kind),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "title": req.Title, "path": req.Path, "kind": req.Kind},
		}, nil
	}
	return h.svc.Create(c.Context(), req)
}
