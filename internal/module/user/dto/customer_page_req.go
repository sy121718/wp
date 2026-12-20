package userdto

// CustomerFilter 是客户列表页的筛选条件事实：由查询串归一而来，
// 既用于组装 service 请求，也用于构造页面筛选回显。
type CustomerFilter struct {
	Project        string
	Keyword        string
	Status         int
	EmailVerified  int
	Locked         bool
	RegisteredFrom string
	RegisteredTo   string

	Segment string

	SegmentFrom string
	SegmentTo   string

	MinOrders int

	TierID  int64
	TierIDs []int64

	RfmSegment string

	// Activity 取 active / inactive / monthly / nonmonthly；Churn 取 yellow / orange / red / black。
	Activity string
	Churn    string
}
