package affiliatedto

type ScopeReq struct {
	ProjectID string `form:"projectId" binding:"omitempty,uuid"`
	SiteID    string `form:"siteId" binding:"omitempty,uuid"`
}
type ProgramReq struct {
	ScopeReq
	Enabled    bool `form:"enabled,checkbox=1"`
	RateBP     int  `form:"rateBP" binding:"min=0,max=10000"`
	HoldDays   int  `form:"holdDays" binding:"min=0,max=365"`
	WindowDays int  `form:"windowDays" binding:"min=1,max=365"`
}
type MemberReq struct {
	ScopeReq
	ID     string `form:"id" binding:"required,uuid"`
	Status string `form:"status" binding:"required,oneof=approved paused"`
}
type SettlementReq struct {
	ScopeReq
	ID          string `form:"id" binding:"required,uuid"`
	AffiliateID string `form:"affiliateId" binding:"required,uuid"`
	Currency    string `form:"currency" binding:"required,len=3"`
	Reference   string `form:"reference" binding:"required,max=255"`
	Confirmed   bool   `form:"confirmed,checkbox=1"`
}
type InviteReq struct {
	Code string `form:"code" binding:"required,max=40"`
}
