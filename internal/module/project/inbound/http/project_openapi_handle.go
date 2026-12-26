package projecthttp

import (
	"context"
	"fmt"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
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

func (h *projectOpenAPIHandle) ListProjects(c *web.Ctx) (any, error) {
	list, err := h.svc.List(c.Context())
	if err != nil {
		return nil, err
	}
	return filterProjectsByScope(list, mw.OpenAPIProjectScope(c)), nil
}

func (h *projectOpenAPIHandle) GetProject(c *web.Ctx) (any, error) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		return nil, &response.ParamIssue{Hint: "id is required", Details: []response.FieldDetail{{Field: "id", Code: "required", Message: "id is required"}}}
	}
	if err := mw.RequireOpenAPIProject(mw.OpenAPIProjectScope(c), id); err != nil {
		return nil, err
	}
	return h.svc.Detail(c.Context(), &projectdto.DetailReq{ID: id})
}

func (h *projectOpenAPIHandle) execPresetTheme(ctx context.Context, req *projectdto.ThemePresetReq, scope string, dryRun bool) (any, error) {
	theme, raw, err := h.svc.PreviewThemePreset(ctx, req.ID, req.Preset)
	if err != nil {
		return nil, err
	}
	if err := mw.RequireOpenAPIProject(scope, theme.ProjectID); err != nil {
		return nil, err
	}
	if dryRun {
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Preset %s ready for theme %s", req.Preset, theme.Name),
			WouldAffectCount: 1,
			Warnings:         themeContrastStrings(raw),
			DiffPreview:      map[string]any{"themeId": theme.ID, "preset": req.Preset},
		}, nil
	}
	return h.svc.ApplyThemePreset(ctx, req.ID, req.Preset)
}

func (h *projectOpenAPIHandle) PresetTheme(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemePresetReq](c)
	if err != nil {
		return nil, err
	}
	return h.execPresetTheme(c.Context(), req, mw.OpenAPIProjectScope(c), mw.IsDryRun(c))
}

func (h *projectOpenAPIHandle) execUpdateTheme(ctx context.Context, req *projectdto.ThemeUpdateReq, scope string, dryRun bool) (any, error) {
	theme, err := h.svc.GetTheme(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if err := mw.RequireOpenAPIProject(scope, theme.ProjectID); err != nil {
		return nil, err
	}
	if dryRun {
		if _, perr := projectservice.ParseThemeSettings(req.Settings); perr != nil {
			return nil, perr
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Theme %s update validated", req.Name),
			WouldAffectCount: 1,
			Warnings:         themeContrastStrings(req.Settings),
			DiffPreview:      map[string]any{"themeId": theme.ID, "name": req.Name},
		}, nil
	}
	return h.svc.UpdateTheme(ctx, req)
}

func (h *projectOpenAPIHandle) UpdateTheme(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemeUpdateReq](c)
	if err != nil {
		return nil, err
	}
	return h.execUpdateTheme(c.Context(), req, mw.OpenAPIProjectScope(c), mw.IsDryRun(c))
}

func (h *projectOpenAPIHandle) ExportTheme(c *web.Ctx) (any, error) {
	query, err := binding.Query[projectdto.DetailReq](c)
	if err != nil {
		return nil, err
	}
	theme, err := h.svc.GetTheme(c.Context(), query.ID)
	if err != nil {
		return nil, err
	}
	if err := mw.RequireOpenAPIProject(mw.OpenAPIProjectScope(c), theme.ProjectID); err != nil {
		return nil, err
	}
	name, settings, err := h.svc.ExportTheme(c.Context(), query.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": name, "settings": settings}, nil
}

func (h *projectOpenAPIHandle) ImportTheme(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.ThemeImportReq](c)
	if err != nil {
		return nil, err
	}
	theme, err := h.svc.GetTheme(c.Context(), req.ID)
	if err != nil {
		return nil, err
	}
	if err := mw.RequireOpenAPIProject(mw.OpenAPIProjectScope(c), theme.ProjectID); err != nil {
		return nil, err
	}
	if mw.IsDryRun(c) {
		if _, perr := projectservice.ParseThemeSettings(req.Settings); perr != nil {
			return nil, perr
		}
		return response.DryRunResult{
			DryRun:           true,
			Summary:          fmt.Sprintf("Theme %s import validated (no write)", theme.Name),
			WouldAffectCount: 1,
			Warnings:         themeContrastStrings(req.Settings),
			DiffPreview:      map[string]any{"themeId": theme.ID, "projectId": theme.ProjectID, "name": theme.Name},
		}, nil
	}
	return h.svc.ImportTheme(c.Context(), req.ID, req.Settings)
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
