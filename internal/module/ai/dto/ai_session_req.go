package aidto

type AppendEventReq struct {
	RoleMatch   *RoleMatch     `json:"-" form:"-"`
	SessionKey  string         `json:"sessionKey"`
	SessionID   int64          `json:"sessionId"`
	Kind        string         `json:"kind"`
	Content     string         `json:"content"`
	Tokens      int64          `json:"tokens"`
	Meta        map[string]any `json:"meta"`
	UserID      int64          `json:"-"`
	ProviderKey string         `json:"providerKey"`
	ModelID     string         `json:"modelId"`
	Title       string         `json:"title"`
}

type FoldPlanReq struct {
	SessionID  int64 `json:"sessionId"`
	KeepRecent int   `json:"keepRecent"`
}

type FoldReq struct {
	SessionID     int64  `json:"sessionId"`
	FromSeq       int64  `json:"fromSeq"`
	ToSeq         int64  `json:"toSeq"`
	Summary       string `json:"summary"`
	SummaryTokens int64  `json:"summaryTokens"`
	UserID        int64  `json:"-"`
}

type RenameSessionReq struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	ProviderKey string `json:"providerKey"`
	ModelID     string `json:"modelId"`
	Status      *int16 `json:"status"`
	Version     int64  `json:"version"`
	UserID      int64  `json:"-"`
}

// SessionListReq 是会话列表 JSON 出口与后台会话页共用的查询串。
//
// Status 与 ID 用指针区分「没有这个条件」与「显式给了 0」：会话状态 0 就是已归档，
// 不能和「全部状态」混成一个值。
type SessionListReq struct {
	Page int `form:"page"`
	Size int `form:"size"`

	Keyword   string   `form:"keyword"`
	Status    *int     `form:"status"`
	Provider  string   `form:"-"`
	Providers []string `form:"provider"`
	Model     string   `form:"-"`
	Models    []string `form:"model"`
	User      int64    `form:"-"`
	Users     []int64  `form:"user"`
	From      string   `form:"from"`
	To        string   `form:"to"`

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
	RoleMatch *RoleMatch `json:"-" form:"-"`
	// 仅从工作台的授权选择传入。指令和背景在任务获得执行权后按版本重新读取。
	ExpertID      string `json:"-" form:"-"`
	ExpertVersion int64  `json:"-" form:"-"`
	ExpertAuto    bool   `json:"-" form:"-"`
	// 悬浮球的讲解与填表均只允许回答。服务端构造，普通会话不可传入。
	FabGuide      bool     `json:"-" form:"-"`
	FabWriting    bool     `json:"-" form:"-"`
	Scheduled     bool     `json:"-" form:"-"`
	SkillPlan     []string `json:"-" form:"-"`
	ReviewDraft   bool     `json:"-" form:"-"`
	MemoryCommand string   `json:"-" form:"-"`
	SkillKey      string   `json:"-" form:"-"`
	SkillInput    string   `json:"-" form:"-"`
	Workflow      string   `json:"-" form:"-"`
	ResearchID    string   `json:"-" form:"-"`
	Specialist    string   `json:"-" form:"-"`
	Team          bool     `json:"-" form:"-"`
	SessionID     int64    `json:"sessionId" form:"sessionId"`
	SessionKey    string   `json:"sessionKey" form:"sessionKey"`
	ProviderKey   string   `json:"providerKey" form:"providerKey" binding:"max=50"`
	Model         string   `json:"model" form:"model" binding:"max=120"`
	Input         string   `json:"input" form:"input" binding:"max=200000"`

	// AllowModelSwitch 仅限服务端内部入口（悬浮球 / IM 机器人）使用：复用固定 sessionKey 时允许切换默认供应商与模型。
	AllowModelSwitch bool `json:"-" form:"-"`

	// RuntimeContext 仅由工作台服务构造，包含本轮重复的作用域和执行模式前缀。
	RuntimeContext string `json:"-" form:"-"`
	// MemoryContext 是当前轮实时召回的个人记忆，不持久化为用户输入。
	MemoryContext string `json:"-" form:"-"`
	TurnAdvice    string `json:"-" form:"-"`
	UserText      string `json:"-"`

	Images []string `json:"images,omitempty" form:"images"`

	ImageLabels     []string `json:"imageLabels,omitempty" form:"imageLabels"`
	MaxOutputTokens int64    `json:"maxOutputTokens" form:"maxOutputTokens"`

	ReasoningEffort     string `json:"reasoningEffort,omitempty" form:"reasoningEffort"`
	ExecutionMode       string `json:"executionMode,omitempty" form:"executionMode"`
	AutoCompact         *bool  `json:"autoCompact,omitempty" form:"autoCompact"`
	CompactThresholdPct int    `json:"compactThresholdPct,omitempty" form:"compactThresholdPct"`
	UserID              int64  `json:"-"`
}
