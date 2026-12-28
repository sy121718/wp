package cartdto

// RecentReq 的 History 为已签名的标签页会话记录；未开启时只有访客主动提交才能获取首条记录。
type RecentReq struct {
	ProjectID  string   `form:"projectId" binding:"required,uuid"`
	VariantIDs []string `form:"variantId" binding:"max=12,dive,uuid"`
	History    string   `form:"history" binding:"max=1024"`
	Consent    bool     `form:"consent"`
}
