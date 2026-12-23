package blockhttp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type blockOpenAPIHandle struct {
	svc blockcontract.BlockService
}

func (h *blockOpenAPIHandle) ListBlocks(c *web.Ctx) {
	req, err := binding.ParseQuery[blockdto.ListReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	items, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, blockErrScene, err)
		return
	}
	response.Success(c, items)
}

func (h *blockOpenAPIHandle) GetBlock(c *web.Ctx) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.OpenAPIInvalidParams(c, "id is required", []response.FieldDetail{{Field: "id", Code: "required", Message: "id is required"}})
		return
	}
	q, err := binding.ParseQuery[blockdto.OpenAPIBlockProjectQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIApplyProject(c, &q.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.Detail(c.Request().Context(), &blockdto.DetailReq{ProjectID: q.ProjectID, ID: id})
	if err != nil {
		response.OpenAPIErrorAuto(c, blockErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *blockOpenAPIHandle) execUpdateBlock(ctx context.Context, id string, req *blockdto.OpenAPIBlockUpdateReq, scope string, dryRun bool) (any, bool, error) {
	projectID := strings.TrimSpace(req.ProjectID)
	if scope != "" && projectID != "" && projectID != scope {
		return nil, false, nil
	}
	if scope != "" && projectID == "" {
		projectID = scope
	}
	if projectID != "" || dryRun {
		cur, err := h.svc.Detail(ctx, &blockdto.DetailReq{ProjectID: projectID, ID: id})
		if err != nil {
			return nil, true, err
		}
		if cur == nil {
			return nil, true, blockcontract.ErrNotFound
		}
		if dryRun && uint64(cur.Version) != req.ExpectedVersion {
			return nil, true, facing.WithStatus(blockcontract.NewVersionConflictError(cur.Version), http.StatusConflict)
		}
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Would update block %s (%s) at expectedVersion=%d", req.Name, id, req.ExpectedVersion),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"id": id, "name": req.Name, "expectedVersion": req.ExpectedVersion},
		}, true, nil
	}
	res, err := h.svc.Update(ctx, &blockdto.UpdateReq{
		ID: id, Name: req.Name, Kind: req.Kind, Category: req.Category,
		ReuseMode: req.ReuseMode, Document: req.Document, ExpectedVersion: req.ExpectedVersion,
	})
	return res, true, err
}

func (h *blockOpenAPIHandle) UpdateBlock(c *web.Ctx) {
	req, err := binding.ParseJSON[blockdto.OpenAPIBlockUpdateReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	res, allowed, err := h.execUpdateBlock(c.Request().Context(), strings.TrimSpace(c.Param("id")), req, mw.OpenAPIProjectScope(c), mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, blockErrScene, err)
		return
	}
	response.Success(c, res)
}
