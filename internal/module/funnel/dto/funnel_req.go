package funneldto

// Scope只允许可信Host和已认证访客注入。
type Scope struct {
	ProjectID string `form:"-"`
	SiteID    string `form:"-"`
	Domain    string `form:"-"`
	UserID    uint64 `form:"-"`
}
type ListReq struct {
	Edit      string `form:"edit" binding:"omitempty,uuid"`
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	SiteID    string `form:"siteId" binding:"omitempty,uuid"`
}
type CampaignSaveReq struct {
	ProjectID     string `form:"projectId" binding:"required,uuid"`
	SiteID        string `form:"siteId" binding:"required,uuid"`
	ID            string `form:"id" binding:"omitempty,uuid"`
	Version       int    `form:"version"`
	Name          string `form:"name" binding:"required,max=120"`
	Enabled       bool   `form:"enabled"`
	MainVariantID string `form:"mainVariantId" binding:"required,uuid"`
	BumpVariantID string `form:"bumpVariantId" binding:"omitempty,uuid"`
	PostVariantID string `form:"postVariantId" binding:"omitempty,uuid"`
}
type ViewReq struct {
	Scope      `form:"-"`
	CampaignID string `form:"campaignId" binding:"omitempty,uuid"`
	RunID      string `form:"runId" binding:"omitempty,uuid"`
}
type QuoteReq struct {
	Scope        `form:"-"`
	CampaignID   string `form:"campaignId" binding:"required,uuid"`
	Version      int    `form:"version" binding:"required,min=1"`
	BumpAccepted bool   `form:"bumpAccepted"`
	Email        string `form:"email" binding:"required,email,max=180"`
	Name         string `form:"name" binding:"required,max=120"`
	Phone        string `form:"phone" binding:"max=60"`
	Country      string `form:"country" binding:"required,len=2"`
	Province     string `form:"province" binding:"max=120"`
	City         string `form:"city" binding:"max=120"`
	Address      string `form:"address" binding:"required,max=500"`
	Zip          string `form:"zip" binding:"max=40"`
}
type AcceptReq struct {
	Scope   `form:"-"`
	RunID   string `form:"runId" binding:"required,uuid"`
	Consent bool   `form:"consent"`
}
