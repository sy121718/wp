package aidto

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
