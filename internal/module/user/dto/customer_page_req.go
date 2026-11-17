package userdto

// CustomerFilter 是客户列表页的筛选条件事实：由查询串归一而来，
// 既用于组装 service 请求，也用于构造页面筛选回显。
type CustomerFilter struct {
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

	TierID int64

	RfmSegment string
}
