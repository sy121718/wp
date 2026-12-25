package workbenchdto

type DashboardPageResp struct {
	Title            string `view:"title"`
	Overview         *OverviewSnapshot
	ActiveHomeTab    string // overview | ai
	CanUseAI         bool
	HomeTabPref      string // system | overview | ai | last
	SystemDefaultTab string // overview | ai | last
	InitialTaskID    string
	ActiveProjectID  string
	ActiveSiteID     string
}

// OverviewChange 是指标相对于上一等长周期的变化幅度。
type OverviewChange struct {
	HasPrev bool
	Pct     float64
}

// OverviewKPI 是概览页顶部指标卡的业务事实。
type OverviewKPI struct {
	RangeOrders     int64
	RangeSalesCents int64
	AOVCents        int64
	SalesChg        OverviewChange

	RangeItems int64

	PageViews         int64
	UniqueVisitors    int64
	ArticleViews      int64
	ConversionRatePct float64
	ViewsChg          OverviewChange

	OrderingCustomers  int64
	NewCustomers       int64
	ReturningCustomers int64
	RepurchaseRatePct  float64
	CustomersChg       OverviewChange

	ShipPendingCount int64
	PendingCount     int64
	PaidOrders       int64
	TotalOrders      int64
}

// OverviewTrendPoint 以 UTC 时间桶对齐当前和上期业务值。
type OverviewTrendPoint struct {
	Day                                 string
	Orders, NetSales, Views             int64
	PrevOrders, PrevNetSales, PrevViews int64
}

// OverviewTopProduct 是热销商品榜单的一行。
type OverviewTopProduct struct {
	Rank        int
	ProductName string
	SKU         string
	Quantity    int64
	Amount      int64
}

// OverviewTopPage 是页面浏览榜单的一行。
type OverviewTopPage struct {
	Rank  int
	Path  string
	Kind  string
	Views int64
}

// OverviewSnapshot 是概览页三块数据的聚合结果。
type OverviewSnapshot struct {
	Project                     string
	OrdersReady, CustomersReady bool
	AnalyticsReady              bool

	Range OverviewRange

	KPI           OverviewKPI
	Trend         []OverviewTrendPoint
	CustomerTrend []int64
	Top           []OverviewTopProduct

	TopPages []OverviewTopPage

	CurrencySymbol string

	FailedBlocks []string
}

// OverviewRange 是概览页当前的时间窗口与粒度事实。
type OverviewRange struct {
	Key string

	From string
	To   string

	Days int

	Granularity string

	Clamped bool
}
