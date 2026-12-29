package blockhttp

import (
	"context"
	"fmt"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type blockOpenAPIStore interface {
	Detail(ctx context.Context, req *blockdto.DetailReq) (res *blockdto.BlockResp, err error)
	List(ctx context.Context, req *blockdto.ListReq) (res []blockdto.BlockResp, err error)
	Update(ctx context.Context, req *blockdto.UpdateReq) (res *blockdto.BlockResp, err error)
}

type blockOpenAPIHandle struct {
	svc blockOpenAPIStore
}

func (h *blockOpenAPIHandle) ListBlocks(c *web.Ctx) (any, error) {
	req, err := binding.Query[blockdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &req.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.List(c.Context(), req)
}

func (h *blockOpenAPIHandle) GetBlock(c *web.Ctx) (any, error) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		return nil, &response.ParamIssue{Hint: "id is required", Details: []response.FieldDetail{{Field: "id", Code: "required", Message: "id is required"}}}
	}
	q, err := binding.Query[blockdto.OpenAPIBlockProjectQuery](c)
	if err != nil {
		return nil, err
	}
	if err := mw.OpenAPIApplyProject(c, &q.ProjectID); err != nil {
		return nil, err
	}
	return h.svc.Detail(c.Context(), &blockdto.DetailReq{ProjectID: q.ProjectID, ID: id})
}

func (h *blockOpenAPIHandle) execUpdateBlock(ctx context.Context, id string, req *blockdto.OpenAPIBlockUpdateReq, scope string, dryRun bool) (any, error) {
	projectID, err := mw.OpenAPIResolveProject(scope, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if projectID != "" || dryRun {
		cur, err := h.svc.Detail(ctx, &blockdto.DetailReq{ProjectID: projectID, ID: id})
		if err != nil {
			return nil, err
		}
		if cur == nil {
			return nil, blockcontract.ErrNotFound
		}
		if err := mw.RequireOpenAPIProject(scope, cur.ProjectID); err != nil {
			return nil, err
		}
		if dryRun && uint64(cur.Version) != req.ExpectedVersion {
			return nil, blockcontract.NewVersionConflictError(cur.Version)
		}
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would update block %s (%s) at expectedVersion=%d", req.Name, id, req.ExpectedVersion),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": id, "name": req.Name, "expectedVersion": req.ExpectedVersion},
		}, nil
	}
	return h.svc.Update(ctx, &blockdto.UpdateReq{
		ID: id, Name: req.Name, Kind: req.Kind, Category: req.Category,
		ReuseMode: req.ReuseMode, Document: req.Document, ExpectedVersion: req.ExpectedVersion,
	})
}

func (h *blockOpenAPIHandle) UpdateBlock(c *web.Ctx) (any, error) {
	req, err := binding.JSON[blockdto.OpenAPIBlockUpdateReq](c)
	if err != nil {
		return nil, err
	}
	return h.execUpdateBlock(c.Context(), strings.TrimSpace(c.Param("id")), req, mw.OpenAPIProjectScope(c), mw.IsDryRun(c))
}
