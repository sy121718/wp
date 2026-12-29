package projectdto

import "go_wp/pkg/seo/scoreview"

type SettingsPanelView struct {
	Settings SettingsViewResp
}

type SeoScorePanelView struct {
	Score scoreview.View
}

type LocaleRowsView struct {
	Locales any
}

type GlobalPanelView struct {
	SiteID    string
	ThemeID   string
	ProjectID string
	Values    map[string]string
	Workbench bool

	// Presets 是「套用主题预设」的可选项（一键把一组令牌写进主题设置）。
	Presets []string

	// PresetsJSON 是预设值表（{preset: {path: value}}）的 JSON，供编辑器 JS 套用。
	PresetsJSON string

	// ContrastWarnings 是当前主题低于 WCAG AA 的可读性告警（不阻断保存）。
	ContrastWarnings []ThemeContrastWarningResp

	CustomFonts []ThemeCustomFontResp
}
