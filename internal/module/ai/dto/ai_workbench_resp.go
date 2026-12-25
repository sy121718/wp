package aidto

// WorkbenchToolItem 描述 AI 工作台可调用的单个工具概要。
type WorkbenchToolItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// WorkbenchSkillItem 描述 AI 工作台可挂接的单个技能概要。
type WorkbenchSkillItem struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tools       []string `json:"tools,omitempty"`
}

// WorkbenchProjectItem 描述工作台上下文作用域里的工程选项。
type WorkbenchProjectItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WorkbenchBootstrapResp 返回首页 AI 工作台底栏初始化所需的全部元数据。
type WorkbenchBootstrapResp struct {
	Providers       []Provider             `json:"providers"`
	DefaultProvider string                 `json:"defaultProvider"`
	DefaultModel    string                 `json:"defaultModel"`
	Tools           []WorkbenchToolItem    `json:"tools"`
	Skills          []WorkbenchSkillItem   `json:"skills"`
	Projects        []WorkbenchProjectItem `json:"projects"`
	ReasoningLevels []string               `json:"reasoningLevels"`
	ExecutionModes  []string               `json:"executionModes"`
}

// SessionContextStatusResp 给出当前会话上下文窗口占用明细与压缩预估。
type SessionContextStatusResp struct {
	SessionID          int64   `json:"sessionId"`
	ProviderKey        string  `json:"providerKey"`
	Model              string  `json:"model"`
	ContextWindow      int64   `json:"contextWindow"`
	SystemToolsTokens  int64   `json:"systemToolsTokens"`
	ConversationTokens int64   `json:"conversationTokens"`
	UsedTokens         int64   `json:"usedTokens"`
	AvailableTokens    int64   `json:"availableTokens"`
	UsedPct            float64 `json:"usedPct"`
	CompactCount       int     `json:"compactCount"`
	CanCompact         bool    `json:"canCompact"`
	EstimatedSave      int64   `json:"estimatedSave"`
	Reason             string  `json:"reason,omitempty"`
}

// WorkbenchCompactResp 是主动 / 自动 / 被动压缩的结果。
type WorkbenchCompactResp struct {
	Compacted   bool                      `json:"compacted"`
	Trigger     string                    `json:"trigger"`
	SavedTokens int64                     `json:"savedTokens"`
	Reason      string                    `json:"reason,omitempty"`
	Context     *SessionContextStatusResp `json:"context,omitempty"`
}

// WorkbenchTurnsResp 恢复某个任务的完整对话轮次与上下文窗口状态。
type WorkbenchTurnsResp struct {
	Task      *TaskResp                 `json:"task"`
	SessionID int64                     `json:"sessionId"`
	Items     []SessionEventItem        `json:"items"`
	Context   *SessionContextStatusResp `json:"context,omitempty"`
}

// WorkbenchStreamChunk 是首页 AI 工作台 SSE 流式帧。
type WorkbenchStreamChunk struct {
	Kind          string                    `json:"kind"`
	TaskID        string                    `json:"taskId,omitempty"`
	SessionID     int64                     `json:"sessionId,omitempty"`
	ProviderKey   string                    `json:"providerKey,omitempty"`
	Model         string                    `json:"model,omitempty"`
	Text          string                    `json:"text,omitempty"`
	ActionConfirm *ActionConfirmCardResp    `json:"actionConfirm,omitempty"`
	Preview       *PreviewCardResp          `json:"preview,omitempty"`
	Compact       *WorkbenchCompactResp     `json:"compact,omitempty"`
	Context       *SessionContextStatusResp `json:"context,omitempty"`
	Note          string                    `json:"note,omitempty"`
}
