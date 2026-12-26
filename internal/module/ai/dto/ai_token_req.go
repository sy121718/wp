package aidto

type TokenCreateReq struct {
	// Mine 表示这次生成发生在「我的令牌」页：刷新回来的列表要留在本人视图。
	Mine bool   `json:"mine" form:"mine"`
	Name string `json:"name" form:"name" binding:"max=80"`

	Scopes []string `json:"scopes" form:"scopes"`

	ExpiresAt string `json:"expiresAt" form:"expiresAt"`
	UserID    int64  `json:"-" form:"-"`
}

// TokenRevokeReq 是撤销令牌的表单：id 必填，缺省或非正数按参数错处理。
type TokenRevokeReq struct {
	ID int64 `form:"id" binding:"gt=0"`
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

// TokenPageQuery 是令牌管理页与局部面板查询参数。
type TokenPageQuery struct {
	Panel       bool `query:"panel,checkbox=1"`
	HideRevoked bool `query:"hideRevoked,checkbox=1"`
}
