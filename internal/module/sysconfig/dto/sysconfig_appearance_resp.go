package sysconfigdto

// Appearance 是后台全局主题与登录页视觉的不可变配置快照。
type Appearance struct {
	ThemeMode     string `json:"theme_mode"`
	ThemePalette  string `json:"theme_palette"`
	CustomPrimary string `json:"custom_primary"`
	LoginPreset   string `json:"login_preset"`
	LoginStyle    string `json:"login_style"`
	BrandDomain   string `json:"brand_domain"`
}
