package workbenchdto

// DashboardPageResp 是概览页的渲染数据。
type DashboardPageResp struct {
	Title string `view:"title"`

	Overview any
}

// OverviewKPI 是概览页顶部指标卡的业务事实。
type OverviewKPI struct {
	RangeOrders     int64
	RangeSalesCents int64
	RangeSalesLabel string

	RangeItems int64

	PageViews int64

	ArticleViews int64

	NewCustomers     int64
	ShipPendingCount int64
	PendingCount     int64
}

// OverviewTrendBar 是趋势图柱子的纵坐标和高度。
type OverviewTrendBar struct {
	Y      float64
	Height float64
}

// OverviewTrendPoint 是趋势图的一根柱子及其布局事实。
type OverviewTrendPoint struct {
	Day string

	DayLabel   string
	Orders     int64
	NetSales   int64
	SalesLabel string

	Views int64

	SalesHeightPct int
	ViewsHeightPct int
	SalesBar       OverviewTrendBar
	ViewsBar       OverviewTrendBar

	X        int
	BarWidth int

	ShowLabel bool

	LabelX      int
	LabelAnchor string
}

// OverviewTopProduct 是热销商品榜单的一行。
type OverviewTopProduct struct {
	Rank        int
	ProductName string
	SKU         string
	Quantity    int64
	AmountLabel string
}

// OverviewTopPage 是页面浏览榜单的一行。
type OverviewTopPage struct {
	Rank  int
	Path  string
	Kind  string
	Views int64

	KindKey string
}

// OverviewSnapshot 是概览页三块数据的聚合结果。
type OverviewSnapshot struct {
	OrdersReady    bool
	AnalyticsReady bool

	Range OverviewRange

	Presets []RangePreset

	GranularityPresets []GranularityPreset
	KPI                OverviewKPI
	Trend              []OverviewTrendPoint
	Top                []OverviewTopProduct

	TopPages []OverviewTopPage

	PortsReady bool

	FailedBlocks []string
}

// OverviewRange 是概览页当前的时间窗口与粒度事实。
type OverviewRange struct {
	Key string

	From string
	To   string

	Days int

	Granularity string

	GranularityPresets []GranularityPreset

	GranularityTitleKey string

	Clamped bool
}

// RangePreset 是时间快捷区间的一个选项。
type RangePreset struct {
	Key string

	LabelKey string
	Label    string

	URL    string
	Active bool
}

// GranularityPreset 是趋势粒度的一个选项。
type GranularityPreset struct {
	Key      string
	LabelKey string
	Label    string
	URL      string
	Active   bool
}
