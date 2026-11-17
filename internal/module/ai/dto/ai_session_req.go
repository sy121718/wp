package aidto

type AppendEventReq struct {
	SessionKey string
	SessionID  int64
	Kind       string
	Content    string

	Tokens int64
	Meta   map[string]any
	UserID int64

	ProviderKey string
	ModelID     string

	Title string
}

type FoldPlanReq struct {
	SessionID int64

	KeepRecent int
}

type FoldReq struct {
	SessionID int64
	FromSeq   int64
	ToSeq     int64
	Summary   string

	SummaryTokens int64
	UserID        int64
}

type RenameSessionReq struct {
	ID          int64
	Title       string
	ProviderKey string
	ModelID     string
	Status      int16
	Version     int64
	UserID      int64
}

// SessionListReq 是会话列表 JSON 出口与后台会话页共用的查询串。
//
// Status 与 ID 用指针区分「没有这个条件」与「显式给了 0」：会话状态 0 就是已归档，
// 不能和「全部状态」混成一个值。
type SessionListReq struct {
	Page int `form:"page"`
	Size int `form:"size"`

	Keyword  string `form:"keyword"`
	Status   *int   `form:"status"`
	Provider string `form:"provider"`
	Model    string `form:"model"`
	User     int64  `form:"user"`
	From     string `form:"from"`
	To       string `form:"to"`

	Tab string `form:"tab"`
	// ID 是会话详情区块的会话 id；空串表示不带详情区块。
	ID string `form:"id"`
}

// SessionEventsReq 是会话事件列表的查询串：会话 id 必填，分页可省略。
type SessionEventsReq struct {
	ID   int64 `form:"id" binding:"gt=0"`
	Page int   `form:"page"`
	Size int   `form:"size"`
}

type SendMessageReq struct {
	SessionID   int64  `json:"sessionId" form:"sessionId"`
	SessionKey  string `json:"sessionKey" form:"sessionKey"`
	ProviderKey string `json:"providerKey" form:"providerKey" binding:"max=50"`
	Model       string `json:"model" form:"model" binding:"max=200"`
	Input       string `json:"input" form:"input" binding:"max=200000"`

	UserText string `json:"-"`

	Images []string `json:"images,omitempty" form:"images"`

	ImageLabels     []string `json:"imageLabels,omitempty" form:"imageLabels"`
	MaxOutputTokens int64    `json:"maxOutputTokens" form:"maxOutputTokens"`
	UserID          int64    `json:"-"`
}
