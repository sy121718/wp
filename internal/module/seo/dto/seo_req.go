package seodto

// GoogleClientReq 是 Google OAuth 客户端配置表单。
type GoogleClientReq struct {
	ClientID     string `form:"client_id" binding:"required,max=200"`
	ClientSecret string `form:"client_secret" binding:"omitempty,max=400"`
}

// DataForSEOReq 是 DataForSEO 凭据表单。
type DataForSEOReq struct {
	Login    string `form:"login" binding:"required,max=200"`
	Password string `form:"password" binding:"omitempty,max=400"`
}

// OAuthCallbackReq 是 Google 回调查询串。
type OAuthCallbackReq struct {
	Code  string `form:"code"`
	State string `form:"state"`
	Error string `form:"error"`
}

// TrafficBindingsQuery 是工程属性绑定片段的查询串。
type TrafficBindingsQuery struct {
	Project string `form:"project"`
}

// TrafficBindingsReq 是工程 GSC/GA4 属性绑定表单。
type TrafficBindingsReq struct {
	Project     string `form:"project" binding:"required"`
	GSCProperty string `form:"gsc_property" binding:"max=300"`
	GA4Property string `form:"ga4_property" binding:"max=100"`
}

// TrafficQuery 是流量总览与区块的查询串。
type TrafficQuery struct {
	Project string `form:"project"`
	Days    int    `form:"days" binding:"omitempty,gte=1,lte=90"`
}

// TrafficSyncReq 是触发同步的表单。
type TrafficSyncReq struct {
	Project string `form:"project" binding:"required"`
	Days    int    `form:"days" binding:"omitempty,gte=1,lte=90"`
}
