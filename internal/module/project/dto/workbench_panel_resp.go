package projectdto

// ThemeOverrideFieldResp 是编辑器设置面板里一个主题覆盖字段的回显行。
type ThemeOverrideFieldResp struct {
	Label    string
	LabelKey string

	Path string

	Value string
}

// SettingsViewResp 是编辑器「设置」面板的视图数据。
type SettingsViewResp struct {
	LayoutMode        string
	MainLandmark      bool
	SEOTitle          string
	SEODescription    string
	FocusKeyword      string
	Canonical         string
	OGImage           string
	SchemaType        string
	RobotsIndex       string
	RobotsFollow      string
	SecondaryKeywords string
	Intent            string

	ThemeOverrides []ThemeOverrideFieldResp

	AccessType string

	AccessPasswordSet bool

	AccessHash string

	AccessError string

	ProjectID              string
	ShowStructureOverrides bool
	HeaderOverride         string
	FooterOverride         string
	AnnouncementOverride   string
	PopupOverride          string
	HeaderOverlapOverride  string
	HeaderStickyOverride   string

	ThemeHeaderName       string
	ThemeFooterName       string
	ThemeAnnouncementName string
	ThemePopupName        string

	HeaderOptions       []StructureTemplateOptionResp
	FooterOptions       []StructureTemplateOptionResp
	AnnouncementOptions []StructureTemplateOptionResp
	PopupOptions        []StructureTemplateOptionResp

	IsHeaderTemplate      bool
	HeaderOverlap         bool
	HeaderStickyMode      string
	HeaderStickyBg        string
	HeaderStickyTextColor string
	HeaderStickyBlur      bool
	HeaderStickyShadow    bool
	HeaderScrollThreshold int
}
