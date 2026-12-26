package projectdto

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

	ThemeOverrides map[string]string

	AccessType string

	AccessPasswordSet bool

	AccessHash string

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
