package loyaltydto

// UserID 永远来自已登录访客上下文，不能从表单或JSON指定。
type ScopeReq struct {
	ProjectID string `form:"projectId" json:"projectId" binding:"omitempty,uuid"`
	SiteID    string `form:"siteId" json:"siteId" binding:"omitempty,uuid"`
}
type PolicyReq struct {
	ScopeReq
	Enabled        bool   `form:"enabled,checkbox=1"`
	Currency       string `form:"currency" binding:"required,len=3"`
	EarnPer100     int64  `form:"earnPer100" binding:"min=0,max=10000"`
	MaxOrderPoints int64  `form:"maxOrderPoints" binding:"min=1,max=1000000000"`
	MaxBalance     int64  `form:"maxBalance" binding:"min=1,max=1000000000"`
	ExpiryDays     int    `form:"expiryDays" binding:"min=1,max=3650"`
	RedeemMin      int64  `form:"redeemMin" binding:"min=1,max=1000000000"`
	RedeemMax      int64  `form:"redeemMax" binding:"min=1,max=1000000000"`
	CentsPerPoint  int64  `form:"centsPerPoint" binding:"min=1,max=10000"`
	CouponDays     int    `form:"couponDays" binding:"min=1,max=365"`
}
type RedeemReq struct {
	ID     string `form:"id" binding:"required,uuid"`
	Points int64  `form:"points" binding:"min=1,max=1000000000"`
}
