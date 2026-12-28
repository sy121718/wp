package customerdto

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

// CustomerListQuery 是客户列表 JSON 接口的查询串输入，字段按原样交控制器解析。
type CustomerListQuery struct {
	Keyword        string `form:"keyword"`
	Status         string `form:"status"`
	EmailVerified  string `form:"emailVerified"`
	RegisteredFrom string `form:"registeredFrom"`
	RegisteredTo   string `form:"registeredTo"`
	Offset         string `form:"offset"`
	Limit          string `form:"limit"`
}

// CustomerIDQuery 是客户详情 JSON 接口的查询串输入。
type CustomerIDQuery struct {
	CustomerID string `form:"customerId"`
}

// CustomersPageQuery 是客户列表页的查询串输入。
type CustomersPageQuery struct {
	ListQuery      string   `form:"-" json:"-" listquery:"project,keyword,status,emailVerified,locked,registeredFrom,registeredTo,segment,segmentFrom,segmentTo,minOrders,rfm,activity,churn,tier[],page,limit"`
	Project        string   `form:"project"`
	Keyword        string   `form:"keyword"`
	Status         string   `form:"status"`
	EmailVerified  string   `form:"emailVerified"`
	Locked         string   `form:"locked"`
	RegisteredFrom string   `form:"registeredFrom"`
	RegisteredTo   string   `form:"registeredTo"`
	Segment        string   `form:"segment"`
	SegmentFrom    string   `form:"segmentFrom"`
	SegmentTo      string   `form:"segmentTo"`
	MinOrders      string   `form:"minOrders"`
	Rfm            string   `form:"rfm"`
	Activity       string   `form:"activity"`
	Churn          string   `form:"churn"`
	Tier           string   `form:"-"`
	Tiers          []string `form:"tier"`
	Page           int      `form:"page"`
	Limit          int      `form:"limit"`
}

// CustomerDetailPageQuery 是客户详情页的查询串输入：
// 除详情自身参数外，还带回列表筛选键用于「返回列表」。
type CustomerDetailPageQuery struct {
	ID        string `form:"id"`
	Project   string `form:"project"`
	ListQuery string `form:"-" json:"-" listquery:"project,keyword,status,emailVerified,locked,registeredFrom,registeredTo,segment,segmentFrom,segmentTo,minOrders,rfm,activity,churn,tier[],page,limit"`
}

// CustomerRangePageQuery 是概览/群组/ RFM 页共用的范围查询串输入。
type CustomerRangePageQuery struct {
	Range   string `form:"range"`
	From    string `form:"from"`
	To      string `form:"to"`
	Project string `form:"project"`
}

// CustomerRfmPageQuery 是 RFM 页的查询串输入。
type CustomerRfmPageQuery struct {
	Project string `form:"project"`
	Range   string `form:"range"`
	From    string `form:"from"`
	To      string `form:"to"`
	Segment string `form:"segment"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

// CustomerMembershipEditQuery 指向当前工程内待调整等级的客户。
type CustomerMembershipEditQuery struct {
	ID      uint64 `form:"id" binding:"required,gt=0" validate:"required,gt=0"`
	Project string `form:"project" binding:"required" validate:"required"`
}
