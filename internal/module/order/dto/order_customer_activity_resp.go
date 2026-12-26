package orderdto

// CustomerActivityReq 是客户活跃度分析的查询（区间；观察点取区间末日）。
type CustomerActivityReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	From      string `form:"from" json:"from"`
	To        string `form:"to" json:"to"`
}

// CustomerActivitySlice 以非活跃客户数为分母计算流失档占比。
type CustomerActivitySlice struct {
	Key       string  `json:"key"`
	Customers int64   `json:"customers"`
	SharePct  float64 `json:"sharePct"`
}

type CustomerActivityGroup struct {
	Customers  int64 `json:"customers"`
	Monthly    int64 `json:"monthly"`
	NonMonthly int64 `json:"nonMonthly"`
}

// CustomerActivityLifeRow 同一生命周期内的活跃客户人数和两类月活明细。
type CustomerActivityLifeRow struct {
	Key        string `json:"key"`
	Active     int64  `json:"active"`
	Monthly    int64  `json:"monthly"`
	NonMonthly int64  `json:"nonMonthly"`
}

// CustomerActivityOrderCount 是「非活跃客户流失前的订单数分布」一行。
type CustomerActivityOrderCount struct {
	SharePct   float64 `json:"sharePct"`
	OrderCount int64   `json:"orderCount"`
	Customers  int64   `json:"customers"`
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

	ActivePct   float64                       `json:"activePct"`
	LifeRows    []*CustomerActivityLifeRow    `json:"lifeRows"`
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
