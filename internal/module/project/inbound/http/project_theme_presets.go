package projecthttp

import (
	"net/http"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type themePresetDef struct {
	Key      string
	LabelKey string
	Fallback string
	Values   map[string]string
}

// 主题预设：一组设计令牌的快捷初值（只改主题层的值；页面覆盖与组件显式设置仍按 组件 &gt; 页面 &gt; 主题 生效）。
// 值为空表示删除该键（恢复主题默认）。
var themePresetDefs = []themePresetDef{
	{Key: "minimal", LabelKey: "thmPrMinimal", Fallback: "极简", Values: map[string]string{
		"colors.primary": "#111827", "colors.secondary": "#6b7280", "colors.accent": "#2563eb",
		"colors.background": "#ffffff", "colors.surface": "#f9fafb", "colors.border": "#e5e7eb",
		"colors.text": "#374151", "colors.heading": "#111827",
		"button.background": "#111827", "button.color": "#ffffff", "button.radius": "6px", "button.shadow": "sm",
		"surface.radius": "8px", "surface.shadow": "sm",
		"motion.transitionDuration": "200ms", "motion.easing": "ease-out",
	}},
	{Key: "vivid", LabelKey: "thmPrVivid", Fallback: "活力", Values: map[string]string{
		"colors.primary": "#2563eb", "colors.secondary": "#7c3aed", "colors.accent": "#f59e0b",
		"colors.background": "#ffffff", "colors.surface": "#f5f3ff", "colors.border": "#ddd6fe",
		"colors.text": "#1f2937", "colors.heading": "#111827",
		"button.background": "#2563eb", "button.color": "#ffffff", "button.radius": "999px", "button.shadow": "md",
		"surface.radius": "16px", "surface.shadow": "lg",
		"motion.transitionDuration": "300ms", "motion.easing": "ease-out",
	}},
	{Key: "reset", LabelKey: "thmPrReset", Fallback: "恢复默认", Values: map[string]string{
		"colors.primary": "", "colors.secondary": "", "colors.accent": "",
		"colors.background": "", "colors.surface": "", "colors.border": "",
		"colors.text": "", "colors.heading": "",
		"button.background": "", "button.color": "", "button.radius": "", "button.shadow": "",
		"surface.radius": "", "surface.shadow": "",
		"motion.transitionDuration": "", "motion.easing": "",
	}},
}

func themePresetOptions() []projectdto.PanelOptionResp {
	out := make([]projectdto.PanelOptionResp, 0, len(themePresetDefs))
	for _, p := range themePresetDefs {
		out = append(out, projectdto.PanelOptionResp{Value: p.Key, LabelKey: p.LabelKey, LabelFallback: p.Fallback})
	}
	return out
}

func findThemePreset(key string) *themePresetDef {
	key = strings.TrimSpace(key)
	for i := range themePresetDefs {
		if themePresetDefs[i].Key == key {
			return &themePresetDefs[i]
		}
	}
	return nil
}

// setThemePath 按点分路径写入/删除主题设置；空值删除该键。
func setThemePath(root map[string]any, path, value string) {
	parts := strings.Split(path, ".")
	cur := root
	for i, part := range parts {
		if i == len(parts)-1 {
			if value == "" {
				delete(cur, part)
			} else {
				cur[part] = value
			}
			return
		}
		next, ok := cur[part].(map[string]any)
		if !ok || next == nil {
			if value == "" {
				return
			}
			next = map[string]any{}
			cur[part] = next
		}
		cur = next
	}
}

// ApplyThemePreset 套用主题预设：把预设值合入当前主题设置并保存，然后重渲全局面板。
func (h *themeAdminHandle) ApplyThemePreset(c *web.Ctx) {
	form, err := binding.ParseForm[projectdto.ThemePresetFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project", err)
		return
	}
	id := strings.TrimSpace(form.ID)
	preset := findThemePreset(form.Preset)
	if id == "" || preset == nil {
		pageview.FailStatus(c, http.StatusBadRequest, "project",
			facing.WithStatus(facing.New(projectenums.MsgThemeSettingsInvalid), http.StatusBadRequest))
		return
	}
	ctx := c.Request().Context()
	theme, terr := h.projects.GetTheme(ctx, id)
	if terr != nil || theme == nil {
		pageview.FailScene(c, "project", projectenums.Err(projectenums.ErrThemeNotFound))
		return
	}
	settings := map[string]any{}
	if len(theme.Settings) > 0 {
		_ = json.Unmarshal(theme.Settings, &settings)
	}
	for path, value := range preset.Values {
		setThemePath(settings, path, value)
	}
	raw, merr := json.Marshal(settings)
	if merr != nil {
		pageview.FailScene(c, "project", merr)
		return
	}
	if _, uerr := h.projects.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: theme.ID, Name: theme.Name, Settings: raw}); uerr != nil {
		pageview.FailScene(c, "project", uerr)
		return
	}
	pageview.RenderBare(c, GlobalPanelFragmentTemplate, globalPanelViewOf(projectdto.GlobalPanelReq{ThemeID: theme.ID, Settings: raw}))
}

// themePresetsJSON 交预设表（[{key,label,values}]）的 JSON，供编辑器 JS 套用。
func themePresetsJSON() string {
	type item struct {
		Key    string            `json:"key"`
		Label  string            `json:"label"`
		Values map[string]string `json:"values"`
	}
	out := make([]item, 0, len(themePresetDefs))
	for _, p := range themePresetDefs {
		out = append(out, item{Key: p.Key, Label: p.Fallback, Values: p.Values})
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "[]"
	}
	return string(raw)
}
