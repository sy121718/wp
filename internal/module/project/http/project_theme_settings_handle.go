package projecthttp

import (
	"errors"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

const themeSettingsSavedTextFallback = "主题已保存。已应用的站点保留独立副本，可在站点管理中重新应用。"

func (h *themeAdminHandle) ThemeSettings(c *web.Ctx) (any, error) {
	query, err := binding.Query[projectdto.ThemeSettingsQuery](c)
	if err != nil {
		return nil, err
	}

	themeID := strings.TrimSpace(query.ID)
	if themeID == "" {
		return nil, facing.WithFallback(projectenums.Err(projectenums.ErrThemeIDRequired), "缺少主题 id")
	}

	var preview projectcontract.ThemePreviewer
	if view.CanAccess(c, "/api/theme/update", "POST") && view.CanAccess(c, "/api/page/list") && view.CanAccess(c, "/api/page/draft/save", "POST") {
		preview = h.pages
	}
	return projectservice.ThemeSettings(c.Context(), h.service, themeID, preview)
}

func (h *themeAdminHandle) SaveThemeSettings(c *web.Ctx) error {
	form, err := binding.Form[projectdto.ThemeSettingsFormReq](c)
	if err != nil {
		return err
	}
	id := strings.TrimSpace(form.ID)
	if id == "" {
		return projectenums.Err(projectenums.ErrThemeIDRequired)
	}
	_, err = projectservice.SaveThemeForm(c.Context(), h.projects, id, form)
	return themeFormError(err)
}

func themeFormError(err error) error {
	var invalid *projectservice.InvalidThemeForm
	if errors.As(err, &invalid) {
		return projectenums.Err(projectenums.MsgThemeSettingsInvalid)
	}
	return err
}

// PreviewThemePage 只返回隔离的完整文档。成功标记用于区分预览、登录页和错误文档。
func (h *themeAdminHandle) PreviewThemePage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[projectdto.ThemePreviewFormReq](c)
	if err != nil {
		return nil, err
	}
	html, err := projectservice.PreviewThemePage(c.Context(), h.service, h.pages, req)
	if err != nil {
		return nil, themeFormError(err)
	}
	c.SetHeader("X-Theme-Preview", "1")
	c.SetHeader("Content-Security-Policy", "sandbox; script-src 'none'; frame-src 'none'; object-src 'none'; form-action 'none'; base-uri 'none'")
	c.SetHeader("Referrer-Policy", "no-referrer")
	return web.Bytes("text/html; charset=utf-8", html), nil
}
