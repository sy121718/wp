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
