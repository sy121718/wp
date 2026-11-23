package seodto

// GoogleSettingsPageResp 是「Google 授权」页的视图事实；密钥只回是否已配置。
type GoogleSettingsPageResp struct {
	ClientID   string
	HasSecret  bool
	Status     string
	Configured bool
	Connected  bool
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

// PropertyOption 是可绑定属性选项。
type PropertyOption struct {
	ID    string
	Label string
}

// TrafficBindingRow 是工程已保存的绑定事实。
type TrafficBindingRow struct {
	Provider string
	Property string
}

// TrafficBindingsFacts 是站点设置里「流量绑定」片段的数据事实。
type TrafficBindingsFacts struct {
	ProjectID       string
	GSCProperty     string
	GA4Property     string
	GSCOptions      []PropertyOption
	GA4Options      []PropertyOption
	GoogleConnected bool
}
