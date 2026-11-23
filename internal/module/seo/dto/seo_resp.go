package seodto

// GoogleSettingsPageResp 是「Google 授权」页的视图事实；密钥只回是否已配置。
type GoogleSettingsPageResp struct {
	ClientID   string
	HasSecret  bool
	Status     string
	Configured bool
}

// DataForSEOSettingsPageResp 是「DataForSEO」页的视图事实。
type DataForSEOSettingsPageResp struct {
	Login      string
	HasSecret  bool
	Status     string
	Configured bool
}

// ExtensionRow 是一行数据库扩展能力。
type ExtensionRow struct {
	Name      string
	Installed string
	Available string
	Enabled   bool
}

// ExtensionsPageResp 是「数据库扩展」页的视图事实。
type ExtensionsPageResp struct {
	Rows         []ExtensionRow
	Enhanced     bool
	InstallCmd   string
	CheckCommand string
}
