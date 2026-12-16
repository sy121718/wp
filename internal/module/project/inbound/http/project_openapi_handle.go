package projecthttp

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/enums"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type projectOpenAPIHandle struct {
	svc *projectservice.Service
}

func filterProjectsByScope(list []projectdto.ProjectResp, scope string) []projectdto.ProjectResp {
	if scope == "" {
		return list
	}
	filtered := make([]projectdto.ProjectResp, 0, len(list))
	for _, item := range list {
		if item.ID == scope {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func (h *projectOpenAPIHandle) ListProjects(c *web.Ctx) {
	list, err := h.svc.List(c.Request().Context())
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, filterProjectsByScope(list, mw.OpenAPIProjectScope(c)))
}

func (h *projectOpenAPIHandle) GetProject(c *web.Ctx) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		response.OpenAPIInvalidParams(c, "id is required", []response.FieldDetail{{Field: "id", Code: "required", Message: "id is required"}})
		return
	}
	if !mw.OpenAPIProjectAllowed(c, id) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.Detail(c.Request().Context(), &projectdto.DetailReq{ID: id})
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *projectOpenAPIHandle) ActiveTheme(c *web.Ctx) {
	query, err := binding.ParseQuery[projectdto.ThemeProjectQuery](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	if !mw.OpenAPIProjectAllowed(c, query.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.GetActiveTheme(c.Request().Context(), query.ProjectID)
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *projectOpenAPIHandle) execPresetTheme(ctx context.Context, req *projectdto.ThemePresetReq, scope string, dryRun bool) (any, bool, error) {
	theme, raw, err := h.svc.PreviewThemePreset(ctx, req.ID, req.Preset)
	if err != nil {
		return nil, true, err
	}
	if scope != "" && theme.ProjectID != scope {
		return nil, false, nil
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Preset %s ready for theme %s", req.Preset, theme.Name),
			WouldAffectCount: 1,
			Warnings:         themeContrastStrings(raw),
			DiffPreview:      map[string]any{"themeId": theme.ID, "preset": req.Preset},
		}, true, nil
	}
	res, err := h.svc.ApplyThemePreset(ctx, req.ID, req.Preset)
	return res, true, err
}

func (h *projectOpenAPIHandle) PresetTheme(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.ThemePresetReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	res, allowed, err := h.execPresetTheme(c.Request().Context(), req, mw.OpenAPIProjectScope(c), mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *projectOpenAPIHandle) execUpdateTheme(ctx context.Context, req *projectdto.ThemeUpdateReq, scope string, dryRun bool) (any, bool, error) {
	theme, err := h.svc.GetTheme(ctx, req.ID)
	if err != nil {
		return nil, true, err
	}
	if scope != "" && theme.ProjectID != scope {
		return nil, false, nil
	}
	if dryRun {
		if _, perr := builder.ParseThemeSettings(req.Settings); perr != nil {
			return nil, true, perr
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Theme %s update validated", req.Name),
			WouldAffectCount: 1,
			Warnings:         themeContrastStrings(req.Settings),
			DiffPreview:      map[string]any{"themeId": theme.ID, "name": req.Name},
		}, true, nil
	}
	res, err := h.svc.UpdateTheme(ctx, req)
	return res, true, err
}

func (h *projectOpenAPIHandle) UpdateTheme(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.ThemeUpdateReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	res, allowed, err := h.execUpdateTheme(c.Request().Context(), req, mw.OpenAPIProjectScope(c), mw.IsDryRun(c))
	if !allowed {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *projectOpenAPIHandle) ActivateTheme(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.ThemeActivateReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	theme, err := h.svc.GetTheme(c.Request().Context(), req.ID)
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	if !mw.OpenAPIProjectAllowed(c, theme.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	if err := h.svc.ActivateTheme(c.Request().Context(), req); err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]any{"id": req.ID, "active": true})
}

func (h *projectOpenAPIHandle) ExportTheme(c *web.Ctx) {
	query, err := binding.ParseQuery[projectdto.DetailReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	theme, err := h.svc.GetTheme(c.Request().Context(), query.ID)
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	if !mw.OpenAPIProjectAllowed(c, theme.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	name, settings, err := h.svc.ExportTheme(c.Request().Context(), query.ID)
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, map[string]any{"name": name, "settings": settings})
}

func (h *projectOpenAPIHandle) ImportTheme(c *web.Ctx) {
	req, err := binding.ParseJSON[projectdto.ThemeImportReq](c)
	if err != nil {
		response.OpenAPIBindError(c, err)
		return
	}
	theme, err := h.svc.GetTheme(c.Request().Context(), req.ID)
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	if !mw.OpenAPIProjectAllowed(c, theme.ProjectID) {
		response.OpenAPIError(c, http.StatusForbidden, enums.ErrPermissionDenied, "", nil)
		return
	}
	res, err := h.svc.ImportTheme(c.Request().Context(), req.ID, req.Settings)
	if err != nil {
		response.OpenAPIErrorAuto(c, projectErrScene, err)
		return
	}
	response.Success(c, res)
}

func themeContrastStrings(raw []byte) []string {
	ts, err := builder.ParseThemeSettings(raw)
	if err != nil {
		return nil
	}
	items := builder.ThemeContrastWarnings(ts)
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, fmt.Sprintf("contrast warning %s (ratio %.2f < target %.2f)", it.Pair, it.Ratio, it.Target))
	}
	return out
}
