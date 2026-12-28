package aidto

// WorkbenchBootstrapQueryReq 限定快捷建议和技能目录的作用域。
type WorkbenchBootstrapQueryReq struct {
	ProjectID string `form:"projectId" binding:"max=64"`
	SiteID    string `form:"siteId" binding:"max=64"`
}

// WorkbenchContextQueryReq 是查询上下文窗口状态的 GET 参数。
type WorkbenchContextQueryReq struct {
	SessionID   int64  `form:"sessionId"`
	ProviderKey string `form:"providerKey"`
	Model       string `form:"model"`
}

// WorkbenchCompactReq 是主动触发上下文折叠压缩的请求体。
type WorkbenchCompactReq struct {
	SessionID   int64  `json:"sessionId" form:"sessionId" binding:"gt=0"`
	ProviderKey string `json:"providerKey" form:"providerKey" binding:"max=50"`
	Model       string `json:"model" form:"model" binding:"max=120"`
}

// WorkbenchStreamReq 是首页 AI 工作台发起流式对话任务的请求体。
type WorkbenchStreamReq struct {
	ExpertID            string   `json:"expertId,omitempty" form:"expertId" binding:"omitempty,uuid"`
	ExpertVersion       int64    `json:"expertVersion,omitzero" form:"expertVersion" binding:"min=0,max=9007199254740991"`
	DisableAutoRole     bool     `json:"disableAutoRole,omitempty" form:"disableAutoRole"`
	ResearchID          string   `json:"researchId,omitempty" form:"researchId" binding:"omitempty,max=19"`
	Specialist          string   `json:"specialist,omitempty" form:"specialist" binding:"omitempty,oneof=supply marketing analyst strategy_seo editor designer researcher quality security privacy sysops incident accessibility support cro email localization market_us market_gb market_jp market_de"`
	OperationExpert     string   `json:"operationExpert,omitempty" form:"operationExpert" binding:"max=32"`
	OperationID         string   `json:"operationId,omitempty" form:"operationId" binding:"omitempty,uuid"`
	OperationVersion    int64    `json:"operationVersion,omitzero" form:"operationVersion" binding:"min=0"`
	OperationKind       string   `json:"operationKind,omitempty" form:"operationKind" binding:"omitempty,oneof=discount purchase product seo"`
	OperationBody       string   `json:"operationBody,omitempty" form:"operationBody" binding:"max=4096"`
	OperationMode       string   `json:"operationMode,omitempty" form:"operationMode" binding:"omitempty,oneof=plan preview"`
	BrowserOrigin       string   `json:"browserOrigin,omitempty" form:"browserOrigin" binding:"omitempty,max=300"`
	BrowserKey          string   `json:"browserKey,omitempty" form:"browserKey" binding:"omitempty,len=64,hexadecimal"`
	SkillInput          string   `json:"skillInput,omitempty" form:"skillInput" binding:"max=32000"`
	Workflow            string   `json:"workflow,omitempty" form:"workflow" binding:"omitempty,oneof=operations seo reference"`
	FileText            string   `json:"fileText" form:"fileText" binding:"max=65536"`
	FileName            string   `json:"fileName" form:"fileName" binding:"max=255"`
	DailyAt             string   `json:"dailyAt" form:"dailyAt" binding:"max=5"`
	AssistMode          string   `json:"assistMode" form:"assistMode" binding:"max=16"`
	TaskID              string   `json:"taskId" form:"taskId" binding:"max=64"`
	SessionID           int64    `json:"sessionId" form:"sessionId"`
	ProviderKey         string   `json:"providerKey" form:"providerKey" binding:"max=50"`
	Model               string   `json:"model" form:"model" binding:"max=120"`
	ReasoningEffort     string   `json:"reasoningEffort" form:"reasoningEffort" binding:"max=20"`
	ExecutionMode       string   `json:"executionMode" form:"executionMode" binding:"max=20"`
	AutoCompact         *bool    `json:"autoCompact" form:"autoCompact"`
	CompactThresholdPct int      `json:"compactThresholdPct" form:"compactThresholdPct"`
	ProjectID           string   `json:"projectId" form:"projectId" binding:"max=64"`
	SiteID              string   `json:"siteId" form:"siteId" binding:"max=64"`
	SkillKey            string   `json:"skillKey" form:"skillKey" binding:"max=64"`
	ContextNote         string   `json:"contextNote" form:"contextNote" binding:"max=2000"`
	Input               string   `json:"input" form:"input" binding:"max=200000"`
	Images              []string `json:"images,omitempty" form:"images"`
	ImageLabels         []string `json:"imageLabels,omitempty" form:"imageLabels"`
}

// WorkbenchRewindReq 是回退当前会话最后一轮对话的请求体。
type WorkbenchRewindReq struct {
	SessionID   int64  `json:"sessionId" form:"sessionId"`
	TaskID      string `json:"taskId" form:"taskId" binding:"max=64"`
	ProviderKey string `json:"providerKey" form:"providerKey" binding:"max=50"`
	Model       string `json:"model" form:"model" binding:"max=120"`
}

// WorkbenchExportQueryReq 是导出当前会话完整分析 JSON 的查询参数。
type WorkbenchExportQueryReq struct {
	SessionID int64  `form:"sessionId"`
	TaskID    string `form:"taskId" binding:"max=64"`
}

// WorkbenchTargetReq 仅接收本轮用户问题及显式选择。
type WorkbenchTargetReq struct {
	ProjectID string `form:"projectId" binding:"max=64"`
	SiteID    string `form:"siteId" binding:"max=64"`
	Input     string `form:"input" binding:"required,max=4096"`
	Workflow  string `form:"workflow" binding:"omitempty,oneof=operations seo"`
}
