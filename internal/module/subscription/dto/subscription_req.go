package subscriptiondto

// Scope只由可信Host/会话注入；表单不能指定访客身份或站点。
type Scope struct {
	ProjectID string `form:"-"`
	SiteID    string `form:"-"`
	Domain    string `form:"-"`
	UserID    uint64 `form:"-"`
}
type ListReq struct {
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	SiteID    string `form:"siteId" binding:"omitempty,uuid"`
}
type PlanQueryReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	SiteID    string `form:"siteId" binding:"required,uuid"`
	ID        string `form:"id" binding:"required,uuid"`
}
type PlanSaveReq struct {
	ProjectID     string `form:"projectId" binding:"required,uuid"`
	SiteID        string `form:"siteId" binding:"required,uuid"`
	ID            string `form:"id" binding:"omitempty,uuid"`
	Name          string `form:"name" binding:"required,max=120"`
	VariantID     string `form:"variantId" binding:"required,uuid"`
	IntervalUnit  string `form:"intervalUnit" binding:"required,oneof=day week month"`
	IntervalCount int    `form:"intervalCount" binding:"required,min=1,max=36"`
	Enabled       bool   `form:"enabled"`
	Version       int    `form:"version"`
}
type EnrollReq struct {
	Scope         `form:"-"`
	PlanID        string `form:"planId" binding:"required,uuid"`
	SourceOrderID uint64 `form:"sourceOrderId" binding:"required"`
	SourceItemID  uint64 `form:"sourceItemId" binding:"required"`
	MaximumTotal  string `form:"maximumTotal" binding:"required,max=22"`
	Consent       bool   `form:"consent"`
}
type ControlReq struct {
	Scope   `form:"-"`
	ID      string `form:"id" binding:"required,uuid"`
	Version int    `form:"version" binding:"required,min=1"`
	Action  string `form:"action" binding:"required,oneof=pause resume cancel retry"`
}
type ViewReq struct {
	Scope  `form:"-"`
	ID     string `form:"id" binding:"omitempty,uuid"`
	PlanID string `form:"planId" binding:"omitempty,uuid"`
}
