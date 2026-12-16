package projectdto

type SettingsPanelView struct {
	Settings any
}

type SeoScorePanelView struct {
	Score any
}

type LocaleRowsView struct {
	Locales any
}

type GlobalPanelView struct {
	ThemeID      string
	ProjectID    string
	Values       map[string]string
	Workbench    bool
	InvalidField string

	// 保存走的是同一份主题设置端点：面板不渲染的结构模板绑定必须以服务端事实
	// 作为隐藏域随表单提交，否则「只在工作台改个颜色」会把页眉/页脚/公告条模板解绑。
	HeaderTemplateID string
	FooterTemplateID string
	SlotTemplates    map[string]string

	// Presets 是「套用主题预设」的可选项（一键把一组令牌写进主题设置）。
	Presets []PanelOptionResp

	// PresetsJSON 是预设值表（{preset: {path: value}}）的 JSON，供编辑器 JS 套用。
	PresetsJSON string

	// ContrastWarnings 是当前主题低于 WCAG AA 的可读性告警（不阻断保存）。
	ContrastWarnings []ThemeContrastWarningResp

	CustomFonts []ThemeCustomFontResp
}
