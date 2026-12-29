package projectservice

import (
	"context"
	"strings"

	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	json "go_wp/pkg/jsonx"
)

type themePresetDef struct {
	Key    string
	Values map[string]string
}

// 主题预设：一组设计令牌的快捷初值（只改主题层的值；页面覆盖与组件显式设置仍按 组件 > 页面 > 主题 生效）。
// 值为空表示删除该键（恢复主题默认）。
var themePresetDefs = []themePresetDef{
	{Key: "minimal", Values: map[string]string{
		"colors.primary": "#111827", "colors.secondary": "#6b7280", "colors.accent": "#2563eb",
		"colors.background": "#ffffff", "colors.surface": "#f9fafb", "colors.border": "#e5e7eb",
		"colors.text": "#374151", "colors.heading": "#111827",
		"button.background": "#111827", "button.color": "#ffffff", "button.radius": "6px", "button.shadow": "sm",
		"surface.radius": "8px", "surface.shadow": "sm",
		"motion.transitionDuration": "200ms", "motion.easing": "ease-out",
	}},
	{Key: "vivid", Values: map[string]string{
		"colors.primary": "#2563eb", "colors.secondary": "#7c3aed", "colors.accent": "#f59e0b",
		"colors.background": "#ffffff", "colors.surface": "#f5f3ff", "colors.border": "#ddd6fe",
		"colors.text": "#1f2937", "colors.heading": "#111827",
		"button.background": "#2563eb", "button.color": "#ffffff", "button.radius": "999px", "button.shadow": "md",
		"surface.radius": "16px", "surface.shadow": "lg",
		"motion.transitionDuration": "300ms", "motion.easing": "ease-out",
	}},
	{Key: "tech", Values: map[string]string{
		"colors.primary": "#4f46e5", "colors.secondary": "#06b6d4", "colors.accent": "#8b5cf6",
		"colors.background": "#0f172a", "colors.surface": "#1e293b", "colors.border": "#334155",
		"colors.text": "#e2e8f0", "colors.heading": "#f8fafc",
		"button.background": "#6366f1", "button.color": "#ffffff", "button.hoverBackground": "#4f46e5",
		"button.radius": "10px", "button.shadow": "md", "surface.radius": "12px", "surface.shadow": "lg",
		"motion.transitionDuration": "240ms", "motion.easing": "cubic-bezier(0.2, 0.8, 0.2, 1)",
	}},
	{Key: "luxury", Values: map[string]string{
		"colors.primary": "#b08d57", "colors.secondary": "#2b2b2b", "colors.accent": "#d4af37",
		"colors.background": "#0a0a0a", "colors.surface": "#141414", "colors.border": "#3a3324",
		"colors.text": "#e8e2d5", "colors.heading": "#faf7f0",
		"typography.heading.fontFamily": "Georgia, serif", "typography.body.fontFamily": "Georgia, serif",
		"button.background": "#b08d57", "button.color": "#0a0a0a", "button.hoverBackground": "#d4af37",
		"button.radius": "2px", "surface.radius": "4px", "surface.shadow": "sm",
		"motion.transitionDuration": "320ms", "motion.easing": "ease-in-out",
	}},
	{Key: "organic", Values: map[string]string{
		"colors.primary": "#2f855a", "colors.secondary": "#68a67d", "colors.accent": "#d97706",
		"colors.background": "#f7faf5", "colors.surface": "#eef5ea", "colors.border": "#cfe0c3",
		"colors.text": "#1f3d2b", "colors.heading": "#143120",
		"button.background": "#2f855a", "button.color": "#ffffff", "button.hoverBackground": "#276749",
		"button.radius": "999px", "surface.radius": "18px", "surface.shadow": "md",
		"motion.transitionDuration": "260ms", "motion.easing": "ease-out",
	}},
	{Key: "ecommerce", Values: map[string]string{
		"colors.primary": "#f97316", "colors.secondary": "#fb923c", "colors.accent": "#ef4444",
		"colors.background": "#ffffff", "colors.surface": "#fff7ed", "colors.border": "#fed7aa",
		"colors.text": "#431407", "colors.heading": "#1c1917",
		"button.background": "#f97316", "button.color": "#ffffff", "button.hoverBackground": "#ea580c",
		"button.radius": "8px", "button.shadow": "md", "surface.radius": "12px", "surface.shadow": "md",
		"motion.transitionDuration": "180ms", "motion.easing": "ease-out",
	}},
	{Key: "beauty", Values: map[string]string{
		"colors.primary": "#db2777", "colors.secondary": "#f472b6", "colors.accent": "#a855f7",
		"colors.background": "#fff7fb", "colors.surface": "#fdf2f8", "colors.border": "#fbcfe8",
		"colors.text": "#500724", "colors.heading": "#3b0a24",
		"button.background": "#db2777", "button.color": "#ffffff", "button.hoverBackground": "#be185d",
		"button.radius": "999px", "surface.radius": "20px", "surface.shadow": "lg",
		"motion.transitionDuration": "280ms", "motion.easing": "ease-out",
	}},
	{Key: "dark", Values: map[string]string{
		"colors.primary": "#38bdf8", "colors.secondary": "#818cf8", "colors.accent": "#fbbf24",
		"colors.background": "#020617", "colors.surface": "#0f172a", "colors.border": "#1e293b",
		"colors.text": "#cbd5e1", "colors.heading": "#f1f5f9", "colors.colorSchemeMode": "dark",
		"button.background": "#0ea5e9", "button.color": "#001018", "button.hoverBackground": "#38bdf8",
		"button.radius": "8px", "surface.radius": "10px", "surface.shadow": "lg",
		"motion.transitionDuration": "220ms", "motion.easing": "ease-out",
	}},
	{Key: "a11y", Values: map[string]string{
		"colors.primary": "#000000", "colors.secondary": "#1f2937", "colors.accent": "#b45309",
		"colors.background": "#ffffff", "colors.surface": "#ffffff", "colors.border": "#000000",
		"colors.text": "#000000", "colors.heading": "#000000",
		"button.background": "#000000", "button.color": "#ffffff", "button.hoverBackground": "#1f2937",
		"button.radius": "4px", "surface.radius": "4px", "surface.shadow": "sm",
		"motion.transitionDuration": "0ms", "motion.easing": "linear",
	}},
	{Key: "reset", Values: map[string]string{}},
}

func themePresetKeys() []string {
	keys := make([]string, 0, len(themePresetDefs))
	for _, p := range themePresetDefs {
		keys = append(keys, p.Key)
	}
	return keys
}

// ThemePresetsJSON 交预设表（[{key,values}]）的 JSON，供编辑器前端套用。
func ThemePresetsJSON() string {
	type item struct {
		Key string `json:"key"`

		Values map[string]string `json:"values"`
	}
	out := make([]item, 0, len(themePresetDefs))
	for _, p := range themePresetDefs {
		out = append(out, item{Key: p.Key, Values: p.Values})
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "[]"
	}
	return string(raw)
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

// buildThemePresetSettings 计算将指定预设合入当前主题后的配置 JSON（不落库，供实际应用与 dryRun 预演共用）。
func (s *Service) buildThemePresetSettings(ctx context.Context, themeID, presetKey string) (*projectdto.ThemeResp, json.RawMessage, error) {
	id := strings.TrimSpace(themeID)
	preset := findThemePreset(presetKey)
	if id == "" || preset == nil {
		return nil, nil, projectenums.Err(projectenums.MsgThemeSettingsInvalid)
	}
	theme, err := s.GetTheme(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if theme == nil {
		return nil, nil, ErrThemeNotFound
	}
	settings := map[string]any{}
	if len(theme.Settings) > 0 {
		if err := json.Unmarshal(theme.Settings, &settings); err != nil || settings == nil {
			return nil, nil, ErrInvalidThemeSettings
		}
	}
	if preset.Key == "reset" {
		// 重置设计不解绑全局区块。
		for key := range settings {
			switch key {
			case "headerTemplateId", "footerTemplateId", "slotTemplates":
				continue
			}
			delete(settings, key)
		}
	} else {
		for path, value := range preset.Values {
			setThemePath(settings, path, value)
		}
	}
	settings["schemaVersion"] = 1
	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, nil, err
	}
	return theme, raw, nil
}

// PreviewThemePreset 在不写库的前提下预演预设效果，返回对应主题与合并后的原始设置。
func (s *Service) PreviewThemePreset(ctx context.Context, themeID, presetKey string) (*projectdto.ThemeResp, json.RawMessage, error) {
	return s.buildThemePresetSettings(ctx, themeID, presetKey)
}

// ApplyThemePreset 将指定预设合入当前主题设置并持久化，返回更新后的主题。
func (s *Service) ApplyThemePreset(ctx context.Context, themeID, presetKey string) (*projectdto.ThemeResp, error) {
	theme, raw, err := s.buildThemePresetSettings(ctx, themeID, presetKey)
	if err != nil {
		return nil, err
	}
	return s.UpdateTheme(ctx, &projectdto.ThemeUpdateReq{ID: theme.ID, Name: theme.Name, Settings: raw})
}
