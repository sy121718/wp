package seodto

// ReportTaskCreateReq 是把一次报告运行的 findings 转成任务的请求。
type ReportTaskCreateReq struct {
	Project string `form:"project" binding:"required,uuid"`
	RunID   int64  `form:"run_id" binding:"required,gte=1"`
}

// TaskDoneReq 是把已通过任务标记完成的请求。
type TaskDoneReq struct {
	Project string `form:"project" binding:"required,uuid"`
	TaskID  int64  `form:"task_id" binding:"required,gte=1"`
}

// TaskVerdictReq 是审批任务的请求。
type TaskVerdictReq struct {
	Project  string `form:"project" binding:"required,uuid"`
	TaskID   int64  `form:"task_id" binding:"required,gte=1"`
	Decision string `form:"decision" binding:"required,oneof=approved rejected"`
	Note     string `form:"note" binding:"omitempty,max=1000"`
}

// TaskPageQuery 是任务与审核页的工程查询串。
type TaskPageQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
}
