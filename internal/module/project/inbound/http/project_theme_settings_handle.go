package projecthttp

import (
	"errors"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
	"net/http"
	"strings"
)

const themeSettingsSavedTextFallback = "主题设置已保存，该主题下页面已标记待重建 —— 重新构建后新样式才会出现在访问面。"

func (h *themeAdminHandle) ThemeSettings(c *web.Ctx) (any, error) {
	query, err := binding.Query[projectdto.ThemeSettingsQuery](c)
	if err != nil {
		return nil, err
	}

	themeID := strings.TrimSpace(query.ID)
	if themeID == "" {
		return nil, facing.WithStatus(facing.NewMessage(projectenums.ErrThemeIDRequired, "缺少主题 id"), http.StatusBadRequest)
	}

	return projectservice.ThemeSettings(c.Request().Context(), h.projects, themeID)
}

func (h *themeAdminHandle) SaveThemeSettings(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[projectdto.ThemeSettingsFormReq](c)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(form.ID)
	if id == "" {
		return nil, projectenums.Err(projectenums.ErrThemeIDRequired)
	}
	_, err = projectservice.SaveThemeForm(c.Request().Context(), h.projects, id, form)
	if err != nil {
		var invalid *projectservice.InvalidThemeForm
		if errors.As(err, &invalid) {
			return nil, projectenums.Err(projectenums.MsgThemeSettingsInvalid)
		}
		return nil, err
	}
	if h.refreshThemePages(c, id) != 0 {
		return nil, facing.NewMessage(projectenums.MsgThemeSettingsRefreshFailed,
			"主题设置已保存，但整站页面刷新失败 —— 稍后在页面列表里重建即可，不必重填。")
	}
	return web.SuccessMessage(themeSettingsSavedMsg.Key, themeSettingsSavedMsg.Fallback), nil
}
