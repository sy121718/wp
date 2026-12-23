package seodto

// ReportRunReq 是运行报告的通用参数表单。
// audit-page 还需要 URL；其余报告使用最近一次采集批次的范围。
type ReportRunReq struct {
	Project        string `form:"project" binding:"required,uuid"`
	Report         string `form:"report" binding:"required,max=64"`
	Limit          int    `form:"limit" binding:"omitempty,gte=1,lte=100"`
	MinImpressions int    `form:"min_impressions" binding:"omitempty,gte=0,lte=1000000000"`
	URL            string `form:"url" binding:"omitempty,max=2000"`
}

// ReportRunQuery 是报告结果片段的查询串。
type ReportRunQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
	Run     int64  `form:"run" binding:"omitempty,gte=1"`
}

// ReportCancelReq 是取消报告运行的请求。
type ReportCancelReq struct {
	Project string `form:"project" binding:"required,uuid"`
	RunID   int64  `form:"run_id" binding:"required,gte=1"`
}
