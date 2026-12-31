package contentdto

type PublicSearchReq struct {
	// SiteID 仅由可信 Host 上下文填入，不接受访客参数。
	SiteID    string `form:"-"`
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	Lang      string `form:"lang" binding:"max=35"`
	Query     string `form:"q" binding:"max=64"`
	Limit     int    `form:"limit" binding:"min=0,max=20"`
}
