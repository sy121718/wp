package projectdto

import (
	"go_wp/pkg/facing"
)

// PanelOptionResp 是主题设置里一个下拉选项的视图事实：值 + 词条 key + 兜底。
type PanelOptionResp struct {
	Value         string
	LabelKey      string
	LabelFallback string
	Selected      bool
}

// ThemeFieldResp 是主题设置页的一个字段视图：控件名与当前值来自设置对象，
// 标签是词条 key + 兜底，由模板按请求语言取词。
type ThemeFieldResp struct {
	LabelKey      string
	LabelFallback string

	Path    string
	Name    string
	Kind    string
	Value   string
	Options []PanelOptionResp

	Invalid       bool
	ErrorKey      string
	ErrorFallback string
}

// ThemeFieldGroupResp 是主题设置页的一组字段。
// ThemeCustomFontResp 是主题设置页自定义字体行。
type ThemeCustomFontResp struct {
	Family string
	URL    string
	Weight string
	Style  string
}

type ThemeFieldGroupResp struct {
	TitleKey      string
	TitleFallback string
	Fields        []ThemeFieldResp
}

// StructureTemplateOptionResp 是结构模板候选的视图事实。
type StructureTemplateOptionResp struct {
	ID string

	Name string

	SuffixKey      string
	SuffixFallback string
	Selected       bool
}

// ThemeContrastWarningResp 是一条低于 WCAG AA 的可读性告警事实。
type ThemeContrastWarningResp struct {
	Pair       string
	Ratio      float64
	Target     float64
	RatioText  string
	TargetText string
}

// ThemeSettingsPageResp 是主题设置页的渲染数据。
type ThemeSettingsPageResp struct {
	ThemeID   string
	ThemeName string
	ProjectID string

	PColor     string
	TColor     string
	BgColor    string
	SColor     string
	BdColor    string
	FontFamily string

	// 模板按 .ThemeSettings 取这份 JSON（回显脚本读同一段）。键名由 view tag 决定，
	// 字段名对模板不可见 —— 缺这条 tag 时 Jet 在缺键处中断，
	// 保存失败的整页重渲会退化成 500，用户既看不到原因也拿不回输入。
	ThemeSettingsJSON string `view:"ThemeSettings"`

	// Status 是失败重渲时的真实 HTTP 状态（0 = 200）。模板不读它，
	// 由控制器侧的渲染结果把状态交给 pkg/view.RenderPage。
	Status int

	Values       map[string]string
	Workbench    bool
	InvalidField string

	ContrastWarnings []ThemeContrastWarningResp

	HeaderTemplateID       string
	FooterTemplateID       string
	AnnouncementTemplateID string
	PopupTemplateID        string

	SlotTemplates map[string]string

	HeaderTemplateOptions       []StructureTemplateOptionResp
	FooterTemplateOptions       []StructureTemplateOptionResp
	AnnouncementTemplateOptions []StructureTemplateOptionResp
	PopupTemplateOptions        []StructureTemplateOptionResp

	MobileToolbarBuiltins    []MobileToolbarBuiltinOptionResp
	MobileToolbarCustom      []MobileToolbarCustomItemResp
	MobileToolbarIconOptions []MobileToolbarIconOptionResp
	CustomFonts              []ThemeCustomFontResp
	CopySources              []ThemeCopySourceResp

	Err facing.Msg
}

// MobileToolbarBuiltinOptionResp 是主题设置页内置底栏菜单项的可勾选视图行。
type MobileToolbarBuiltinOptionResp struct {
	Key           string
	Path          string
	LabelKey      string
	LabelFallback string
	DefaultOn     bool
	Checked       bool
}

// MobileToolbarCustomItemResp 是主题设置页自定义底栏按钮的视图行。
type MobileToolbarCustomItemResp struct {
	Label string
	URL   string
	Icon  string
}

// MobileToolbarIconOptionResp 是自定义底栏按钮图标选项。
type MobileToolbarIconOptionResp struct {
	Value         string
	LabelKey      string
	LabelFallback string
}

// ThemeRowResp 是主题管理页的主题行。
type ThemeRowResp struct {
	ID        string
	ProjectID string
	Name      string
	IsActive  bool
	CreatedAt string
	UpdatedAt string
}

// ThemeManagePageResp 是主题管理页的渲染数据。
type ThemeManagePageResp struct {
	Projects          []ProjectResp
	SelectedProjectID string `view:"SelectedProject"`
	Themes            []ThemeRowResp

	Err facing.Msg

	NoProjectEmpty bool
}
