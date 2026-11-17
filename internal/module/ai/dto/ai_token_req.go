package aidto

type TokenCreateReq struct {
	Name string `json:"name" form:"name"`

	Scopes []string `json:"scopes" form:"scopes"`

	ExpiresAt string `json:"expiresAt" form:"expiresAt"`
	UserID    int64  `json:"-" form:"-"`
}

// TokenRevokeReq 是撤销令牌的表单：id 必填，缺省或非正数按参数错处理。
type TokenRevokeReq struct {
	ID int64 `form:"id" binding:"gt=0"`
}

// McpToggleReq 是对外接入点开关的表单：enabled=1 开启，其余关闭。
type McpToggleReq struct {
	Enabled string `form:"enabled"`
}

type TokenListReq struct {
	All    bool  `json:"all" form:"all"`
	Limit  int   `json:"limit" form:"limit"`
	UserID int64 `json:"-" form:"-"`
}
