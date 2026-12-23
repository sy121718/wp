package orderdto

// CustomerActivityReq 是客户活跃度分析的查询（区间；观察点取区间末日）。
type CustomerActivityReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	From      string `form:"from" json:"from"`
	To        string `form:"to" json:"to"`
}

// CustomerActivitySlice 是一个分层的人数（key + 词条 key + 人数）。
type CustomerActivitySlice struct {
	Key       string `json:"key"`
	LabelKey  string `json:"labelKey"`
	Customers int64  `json:"customers"`
}

// CustomerActivityGroup 是活跃 / 非活跃一组的汇总与生命周期分层。
type CustomerActivityGroup struct {
	Customers  int64 `json:"customers"`
	Monthly    int64 `json:"monthly"`
	NonMonthly int64 `json:"nonMonthly"`

	Lifecycle           []*CustomerActivitySlice `json:"lifecycle"`
	MonthlyLifecycle    []*CustomerActivitySlice `json:"monthlyLifecycle"`
	NonMonthlyLifecycle []*CustomerActivitySlice `json:"nonMonthlyLifecycle"`
}

// CustomerActivityOrderCount 是「非活跃客户流失前的订单数分布」一行。
type CustomerActivityOrderCount struct {
	OrderCount int64 `json:"orderCount"`
	Customers  int64 `json:"customers"`
}

// CustomerActivityResp 是客户活跃度分析的返回。
//
// 口径：观察点 = 区间末日；距末单 ≤60 天为活跃；月度活跃 = 观察当月与上一自然月都下过单；
// 非活跃按距末单天数分四档（≤90 / ≤180 / ≤270 / 更长）。
type CustomerActivityResp struct {
	ProjectID       string `json:"projectId"`
	From            string `json:"from"`
	To              string `json:"to"`
	ObservationDate string `json:"observationDate"`

	TotalBuyers int64                         `json:"totalBuyers"`
	Active      CustomerActivityGroup         `json:"active"`
	Inactive    CustomerActivityGroup         `json:"inactive"`
	Churn       []*CustomerActivitySlice      `json:"churn"`
	OrderDist   []*CustomerActivityOrderCount `json:"orderDistribution"`
}

// CustomerActivityIDsReq 是「按活跃度筛客户」的请求：Activity 取 active / inactive /
// monthly / nonmonthly，Churn 取 yellow / orange / red / black（两者可叠加）。
type CustomerActivityIDsReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	From      string `form:"from" json:"from"`
	To        string `form:"to" json:"to"`

	Activity string `form:"activity" json:"activity"`
	Churn    string `form:"churn" json:"churn"`

	Limit int `form:"limit" json:"limit"`
}

// CustomerActivityIDsResp 是命中筛选的客户 user_id 列表。
type CustomerActivityIDsResp struct {
	UserIDs []int64 `json:"userIds"`
	Total   int64   `json:"total"`
}
