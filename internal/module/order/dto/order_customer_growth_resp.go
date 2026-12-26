package orderdto

type CustomerGrowthResp struct {
	ProjectID string `json:"projectId"`

	From string `json:"from"`
	To   string `json:"to"`

	OrderingCustomers int64 `json:"orderingCustomers"`

	NewCustomers int64 `json:"newCustomers"`

	ReturningCustomers int64 `json:"returningCustomers"`

	Repurchasers int64 `json:"repurchasers"`

	NewRepurchasers int64 `json:"newRepurchasers"`

	RepurchaseRatePct float64 `json:"repurchaseRatePct"`

	NewSharePct       float64 `json:"newSharePct"`
	ReturningSharePct float64 `json:"returningSharePct"`
}

// CustomerGrowthTrendReq 是客户增长趋势的查询（区间 + 粒度；grain 空则按区间长度自动选）。
type CustomerGrowthTrendReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	From      string `form:"from" json:"from"`
	To        string `form:"to" json:"to"`
	Grain     string `form:"grain" json:"grain"`
}

// CustomerGrowthTrendPoint 是客户增长趋势的一个时间桶。
type CustomerGrowthTrendPoint struct {
	Label string `json:"label"`

	OrderingCustomers  int64 `json:"orderingCustomers"`
	NewCustomers       int64 `json:"newCustomers"`
	ReturningCustomers int64 `json:"returningCustomers"`

	// Prev* 是上一周期同一桶的值（等长紧邻区间），供趋势图叠加上一期虚线。
	PrevOrderingCustomers  int64 `json:"prevOrderingCustomers"`
	PrevNewCustomers       int64 `json:"prevNewCustomers"`
	PrevReturningCustomers int64 `json:"prevReturningCustomers"`
}

// CustomerGrowthTrendResp 是客户增长趋势的返回。
type CustomerGrowthTrendResp struct {
	ProjectID string `json:"projectId"`
	From      string `json:"from"`
	To        string `json:"to"`
	Grain     string `json:"grain"`

	Points []*CustomerGrowthTrendPoint `json:"points"`
}
