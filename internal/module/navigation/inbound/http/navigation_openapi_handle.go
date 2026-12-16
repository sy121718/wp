package navigationhttp

import (
	"fmt"
	"net/http"

	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type navigationOpenAPIHandle struct {
	svc navigationcontract.NavigationService
}

func (h *navigationOpenAPIHandle) ListNavigations(c *web.Ctx) {
	req, err := binding.ParseQuery[navigationdto.ListReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIProjectAllowed(c, req.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	items, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, navigationErrScene, err)
		return
	}
	response.Success(c, items)
}

func (h *navigationOpenAPIHandle) CreateNavigation(c *web.Ctx) {
	req, err := binding.ParseJSON[navigationdto.CreateReq](c)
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
			Summary:          fmt.Sprintf("Would create navigation item %q (%s) in %s", req.Title, req.Path, req.Kind),
			WouldAffectCount: 1,
			DiffPreview:      map[string]any{"projectId": req.ProjectID, "title": req.Title, "path": req.Path, "kind": req.Kind},
		})
		return
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		response.OpenAPIErrorAuto(c, navigationErrScene, err)
		return
	}
	response.Success(c, res)
}
