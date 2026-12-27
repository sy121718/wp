package customerdto

// CustomerChurnPageQuery 是「流失与弃购监控」工作台的查询参数。
type CustomerChurnPageQuery struct {
	Project string `form:"project"`
	Tab     string `form:"tab"`
	Range   string `form:"range"`
	From    string `form:"from"`
	To      string `form:"to"`
	Tier    string `form:"tier"`
	Status  string `form:"status"`
	Keyword string `form:"keyword"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}
