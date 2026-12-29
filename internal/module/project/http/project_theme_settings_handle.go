package projecthttp

import (
	"errors"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
	"strings"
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

	return projectservice.ThemeSettings(c.Context(), h.service, themeID)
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
	if err != nil {
		var invalid *projectservice.InvalidThemeForm
		if errors.As(err, &invalid) {
			return projectenums.Err(projectenums.MsgThemeSettingsInvalid)
		}
		return err
	}
	return nil
}
