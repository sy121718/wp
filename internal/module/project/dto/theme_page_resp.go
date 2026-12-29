package projectdto

import "go_wp/pkg/utils"

// ThemeCustomFontResp 是主题设置页自定义字体行。
type ThemeCustomFontResp struct {
	Family string
	URL    string
	Weight string
	Style  string
}

// StructureTemplateOptionResp 是结构模板候选的视图事实。
type StructureTemplateOptionResp struct {
	ID string

	Name string

	IsDefault bool
}

// ThemeContrastWarningResp 是一条低于 WCAG AA 的可读性告警事实。
type ThemeContrastWarningResp struct {
	Pair   string
	Ratio  float64
	Target float64
}

// ThemePreviewPage 是可选草稿的最小摘要，不携带文档内容。
type ThemePreviewPage struct {
	ID, Title, DraftPath, SiteName string
}

// ThemeSettingsPageResp 是主题设置页的渲染数据。
type ThemeSettingsPageResp struct {
	CanPreviewPages bool
	PreviewPages    []ThemePreviewPage

	ThemeID   string
	ThemeName string
	ProjectID string

	PColor     string
	TColor     string
	BgColor    string
	SColor     string
	BdColor    string
	FontFamily string

	ThemeSettingsJSON string `view:"ThemeSettings"`

	Presets     []string
	PresetsJSON string
	Values      map[string]string
	Workbench   bool

	ContrastWarnings []ThemeContrastWarningResp

	HeaderTemplateID       string
	FooterTemplateID       string
	AnnouncementTemplateID string
	PopupTemplateID        string

	TemplateMatched             map[string]bool
	HeaderTemplateOptions       []StructureTemplateOptionResp
	FooterTemplateOptions       []StructureTemplateOptionResp
	AnnouncementTemplateOptions []StructureTemplateOptionResp
	PopupTemplateOptions        []StructureTemplateOptionResp

	MobileToolbarBuiltins    []MobileToolbarBuiltinOptionResp
	MobileToolbarCustom      []MobileToolbarCustomItemResp
	MobileToolbarIconOptions []string
	CustomFonts              []ThemeCustomFontResp
	CopySources              []ThemeCopySourceResp
}

// MobileToolbarBuiltinOptionResp 是主题设置页内置底栏菜单项的可勾选视图行。
type MobileToolbarBuiltinOptionResp struct {
	Key       string
	Path      string
	DefaultOn bool
	Checked   bool
}

// MobileToolbarCustomItemResp 是主题设置页自定义底栏按钮的视图行。
type MobileToolbarCustomItemResp struct {
	Label string
	URL   string
	Icon  string
}

// ThemeRowResp 是主题管理页的主题行。
type ThemeRowResp struct {
	ID           string
	ProjectID    string
	Name         string
	CreatedAt    utils.JSONTime
	UpdatedAt    utils.JSONTime
	Palette      []string
	BindingCount int
}

// ThemeManagePageResp 是主题管理页的渲染数据。
type ThemeManagePageResp struct {
	Sites             []SiteResp
	Projects          []ProjectResp
	SelectedProjectID string `view:"SelectedProject"`
	Themes            []ThemeRowResp
}
