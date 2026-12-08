package aidto

type TokenCreateReq struct {
	// Mine 表示这次生成发生在「我的令牌」页：刷新回来的列表要留在本人视图。
	Mine bool `json:"mine" form:"mine"`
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

// TokenPurgeReq 清理已撤销令牌：All 为真时清全站（仅超管入口会传）。
type TokenPurgeReq struct {
	All    bool  `json:"all" form:"all"`
	UserID int64 `json:"-" form:"-"`
	// HideRevoked 带回当前视图口径：清理完成后换回的整块面板要保持同样的显示状态。
	HideRevoked bool `json:"hideRevoked" form:"hideRevoked"`
}

type TokenListReq struct {
	All    bool  `json:"all" form:"all"`
	Limit  int   `json:"limit" form:"limit"`
	UserID int64 `json:"-" form:"-"`
}
