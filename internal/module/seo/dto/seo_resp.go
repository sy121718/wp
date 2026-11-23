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
	Provider   string
	Property   string
	Status     string
	LastSyncAt string
	SyncError  string
}

// ProjectOption 是工程选择项。
type ProjectOption struct {
	ID   string
	Name string
}

// TrafficPageResp 是流量总览页壳的数据。
type TrafficPageResp struct {
	Projects []ProjectOption
	Selected string
	Days     int
}

// TrafficKPI 是一次区间的合计事实。
type TrafficKPI struct {
	HasGSC         bool
	GSCClicks      float64
	GSCImpressions float64
	GSCCTR         float64
	GSCPosition    float64
	HasGA4         bool
	GA4Sessions    float64
	GA4Users       float64
	GA4Views       float64
}

// TrafficSyncFact 是同步状态事实。
type TrafficSyncFact struct {
	Provider   string
	Status     string
	LastSyncAt string
	SyncError  string
}

// TrafficKPIResp 是 KPI 区块数据。
type TrafficKPIResp struct {
	Metrics TrafficKPI
	Sync    []TrafficSyncFact
}

// TrafficTrendPoint 是趋势的一天。
type TrafficTrendPoint struct {
	Day            string
	GSCClicks      float64
	GSCImpressions float64
	GA4Sessions    float64
	GA4Users       float64
}

// TrafficTrendResp 是趋势区块数据。
type TrafficTrendResp struct {
	Points []TrafficTrendPoint
}

// TrafficTopRow 是查询/页面排行的一行。
type TrafficTopRow struct {
	Key         string
	Clicks      float64
	Impressions float64
	CTR         float64
	Position    float64
}

// TrafficTopResp 是查询/页面/国家/设备排行区块数据。
type TrafficTopResp struct {
	Kind string
	Rows []TrafficTopRow
}

// TrafficLandingRow 是落地页排行的一行。
type TrafficLandingRow struct {
	Key      string
	Sessions float64
	Users    float64
}

// TrafficLandingResp 是落地页排行区块数据。
type TrafficLandingResp struct {
	Rows []TrafficLandingRow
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
