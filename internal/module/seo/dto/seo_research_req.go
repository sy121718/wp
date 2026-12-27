package seodto

// ResearchPageQuery 是关键词研究页的工程查询串。
type ResearchPageQuery struct {
	ID      int64  `form:"id" binding:"omitempty,gt=0"`
	Project string `form:"project" binding:"omitempty,uuid"`
}

// ResearchRunReq 是发起 DataForSEO 研究的表单。
// 确认字段未勾选时禁止新建付费批次。
type ResearchRunReq struct {
	ConfirmPaid string `form:"confirmPaid" binding:"omitempty,oneof=1"`
	Project     string `form:"project" binding:"required,uuid"`
	Action      string `form:"action" binding:"required,max=40"`
	Keywords    string `form:"keywords" binding:"omitempty,max=4000"`
	Target      string `form:"target" binding:"omitempty,max=2000"`
	Country     string `form:"country" binding:"omitempty,max=100"`
	Language    string `form:"language" binding:"omitempty,max=20"`
	Device      string `form:"device" binding:"omitempty,max=20"`
	Limit       int    `form:"limit" binding:"omitempty,gte=1,lte=100"`
}

// OpenAPIResearchQuery 仅允许工程级历史。明示站点的请求不能扩大范围。
type OpenAPIResearchQuery struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	ID        *int64 `form:"id" binding:"omitempty,gt=0"`
	SiteID    string `form:"siteId"`
}
