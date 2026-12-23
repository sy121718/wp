package seodto

// ResearchPageQuery 是关键词研究页的工程查询串。
type ResearchPageQuery struct {
	Project string `form:"project" binding:"omitempty,uuid"`
}

// ResearchRunReq 是直接拉取 DataForSEO 动作的表单。
// 付费调用不做报价/预算/审批，服务端直接请求提供方并记录实际费用。
type ResearchRunReq struct {
	Project  string `form:"project" binding:"required,uuid"`
	Action   string `form:"action" binding:"required,max=40"`
	Keywords string `form:"keywords" binding:"omitempty,max=4000"`
	Target   string `form:"target" binding:"omitempty,max=2000"`
	Country  string `form:"country" binding:"omitempty,max=100"`
	Language string `form:"language" binding:"omitempty,max=20"`
	Device   string `form:"device" binding:"omitempty,max=20"`
	Limit    int    `form:"limit" binding:"omitempty,gte=1,lte=100"`
}
