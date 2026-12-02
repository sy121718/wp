package overviewdto

// OverviewQuery 是概览页的查询参数。
type OverviewQuery struct {
	Project string `form:"project"`
	From    string `form:"from"`
	To      string `form:"to"`
}
