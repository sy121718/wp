package seodto

// JobCreateReq 是创建一个只读 AI 任务的请求。
type JobCreateReq struct {
	Project string `form:"project" binding:"required,uuid"`
	Goal    string `form:"goal" binding:"required,max=4000"`
	Skill   string `form:"skill" binding:"omitempty,max=100"`
}

// JobControlReq 是开始、暂停、恢复或取消任务的请求。
type JobControlReq struct {
	Project string `form:"project" binding:"required,uuid"`
	JobID   string `form:"job_id" binding:"required,uuid"`
	Action  string `form:"action" binding:"required,oneof=start pause resume cancel"`
}

// JobBudgetReq 是保存工程某币种预算上限的请求。
type JobBudgetReq struct {
	Project  string `form:"project" binding:"required,uuid"`
	Currency string `form:"currency" binding:"required,len=3"`
	Limit    string `form:"limit" binding:"required,max=24"`
}

// JobApprovalDecisionReq 是审核页处理任务审批的请求。
type JobApprovalDecisionReq struct {
	Project    string `form:"project" binding:"required,uuid"`
	ApprovalID string `form:"approval_id" binding:"required,uuid"`
	Decision   string `form:"decision" binding:"required,oneof=approved rejected"`
	Note       string `form:"note" binding:"omitempty,max=1000"`
}
