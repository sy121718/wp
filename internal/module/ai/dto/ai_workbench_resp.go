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

type WorkbenchSiteItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WorkbenchProvider 只公开对话选择所需的信息，供应商连接配置仅供管理端使用。
type WorkbenchProvider struct {
	ProviderKey string           `json:"providerKey"`
	DisplayName string           `json:"displayName"`
	Models      []WorkbenchModel `json:"models"`
}

type WorkbenchModel struct {
	ID            string `json:"id"`
	DisplayName   string `json:"displayName,omitempty"`
	ContextWindow int64  `json:"contextWindow,omitempty"`
}

// WorkbenchExpert 仅包含选角与版本校验所需的事实，不输出触发词、个人背景或指示。
type WorkbenchExpert struct {
	ID       string `json:"id"`
	Version  int64  `json:"version"`
	Name     string `json:"name"`
	Base     string `json:"base"`
	SkillKey string `json:"skillKey,omitempty"`
	Reviewer string `json:"reviewer,omitempty"`
}

// RoleMatch 供试匹配和实际执行共用，不向前端返回模型指令或匹配原文。
type RoleMatch struct {
	Plan     string `json:"plan,omitempty"`
	Base     string `json:"base"`
	Source   string `json:"source"`
	Reason   string `json:"reason"`
	Name     string `json:"name,omitempty"`
	SkillKey string `json:"skillKey,omitempty"`
	Reviewer string `json:"reviewer,omitempty"`
}

// WorkbenchBootstrapResp 返回首页 AI 工作台底栏初始化所需的全部元数据。
type WorkbenchBootstrapResp struct {
	Experts          []WorkbenchExpert      `json:"experts"`
	Providers        []WorkbenchProvider    `json:"providers"`
	DefaultProvider  string                 `json:"defaultProvider"`
	DefaultModel     string                 `json:"defaultModel"`
	Tools            []WorkbenchToolItem    `json:"tools"`
	Skills           []WorkbenchSkillItem   `json:"skills"`
	Projects         []WorkbenchProjectItem `json:"projects"`
	Sites            []WorkbenchSiteItem    `json:"sites"`
	SuggestedPrompts []string               `json:"suggestedPrompts,omitempty"`
	ReasoningLevels  []string               `json:"reasoningLevels"`
	ExecutionModes   []string               `json:"executionModes"`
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

// SessionTelemetryResp 汇总当前会话的实时运行遥测（轮/步/速率/token/缓存命中/压缩次数）。
type SessionTelemetryResp struct {
	UncachedTokens    int64   `json:"uncachedTokens"`
	Turns             int     `json:"turns"`
	ToolSteps         int     `json:"toolSteps"`
	CallCount         int     `json:"callCount"`
	TotalInputTokens  int64   `json:"totalInputTokens"`
	TotalOutputTokens int64   `json:"totalOutputTokens"`
	TotalTokens       int64   `json:"totalTokens"`
	CachedTokens      int64   `json:"cachedTokens"`
	CacheHitPct       float64 `json:"cacheHitPct"`
	HasCacheStats     bool    `json:"hasCacheStats"`
	TokensPerSec      float64 `json:"tokensPerSec"`
	TotalLatencyMs    int64   `json:"totalLatencyMs"`
	CompactCount      int     `json:"compactCount"`
}

// WorkbenchRewindResp 是单轮回退后的最新会话投影与回填输入。
type WorkbenchRewindResp struct {
	Rewound       bool                      `json:"rewound"`
	SessionID     int64                     `json:"sessionId"`
	RestoredInput string                    `json:"restoredInput"`
	Items         []SessionEventItem        `json:"items"`
	Context       *SessionContextStatusResp `json:"context,omitempty"`
	Telemetry     *SessionTelemetryResp     `json:"telemetry,omitempty"`
}

// WorkbenchExportCallItem 是导出 JSON 里的模型调用流水记录（不含任何密钥）。
type WorkbenchExportCallItem struct {
	ID             int64  `json:"id"`
	ProviderKey    string `json:"providerKey"`
	ModelID        string `json:"modelId"`
	Protocol       string `json:"protocol"`
	InputTokens    int64  `json:"inputTokens"`
	OutputTokens   int64  `json:"outputTokens"`
	TotalTokens    int64  `json:"totalTokens"`
	CachedTokens   int64  `json:"cachedTokens"`
	CachedReported bool   `json:"cachedReported"`
	UsageReported  bool   `json:"usageReported"`
	LatencyMs      int64  `json:"latencyMs"`
	Status         string `json:"status"`
	ErrorKey       string `json:"errorKey,omitempty"`
	CreateTime     string `json:"createTime"`
}

// WorkbenchExportToolCallItem 是导出 JSON 里的工具调用审计记录。
type WorkbenchExportToolCallItem struct {
	ID               int64  `json:"id"`
	ToolName         string `json:"toolName"`
	ArgumentsSummary string `json:"argumentsSummary"`
	ResultSummary    string `json:"resultSummary"`
	ResultLen        int64  `json:"resultLen"`
	Truncated        bool   `json:"truncated"`
	Status           string `json:"status"`
	ErrorKey         string `json:"errorKey,omitempty"`
	LatencyMs        int64  `json:"latencyMs"`
	CreateTime       string `json:"createTime"`
}

// WorkbenchExportResp 是供能力复盘分析使用的完整会话导出 JSON。
type WorkbenchExportResp struct {
	ExportedAt string                        `json:"exportedAt"`
	Task       *TaskResp                     `json:"task,omitempty"`
	Session    *Session                      `json:"session"`
	Context    *SessionContextStatusResp     `json:"context,omitempty"`
	Telemetry  *SessionTelemetryResp         `json:"telemetry,omitempty"`
	Events     []SessionEventItem            `json:"events"`
	Calls      []WorkbenchExportCallItem     `json:"calls"`
	ToolCalls  []WorkbenchExportToolCallItem `json:"toolCalls"`
}

// WorkbenchTurnsResp 恢复某个任务的完整对话轮次与上下文窗口状态。
type WorkbenchTurnsResp struct {
	WorkflowSteps  []WorkbenchWorkflowStep   `json:"workflowSteps,omitempty"`
	CanSend        bool                      `json:"canSend"`
	PendingActions []ActionConfirmCardResp   `json:"pendingActions,omitempty"`
	Task           *TaskResp                 `json:"task"`
	SessionID      int64                     `json:"sessionId"`
	Items          []SessionEventItem        `json:"items"`
	Context        *SessionContextStatusResp `json:"context,omitempty"`
	Telemetry      *SessionTelemetryResp     `json:"telemetry,omitempty"`
}

// WorkbenchSEOSuggestion 只承载本轮研究来源和可编辑文案，不携带业务操作或目标商品。
type WorkbenchSEOSuggestion struct {
	ReportID    string `json:"reportId"`
	ProjectID   string `json:"projectId"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// WorkbenchStreamChunk 是首页 AI 工作台 SSE 流式帧。
type WorkbenchStreamChunk struct {
	RoleMatch     *RoleMatch                `json:"roleMatch,omitempty"`
	SEOSuggestion *WorkbenchSEOSuggestion   `json:"seoSuggestion,omitempty"`
	WorkflowStep  *WorkbenchWorkflowStep    `json:"workflowStep,omitempty"`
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
	Telemetry     *SessionTelemetryResp     `json:"telemetry,omitempty"`
	Note          string                    `json:"note,omitempty"`
}

// WorkbenchWorkflowStep 仅记录来源和执行状态，不含检索结果或请求原文。
type WorkbenchWorkflowStep struct {
	RunID    string `json:"runId"`
	TurnSeq  int64  `json:"turnSeq"`
	Workflow string `json:"workflow"`
	Source   string `json:"source"`
	Status   string `json:"status"`
}

type WorkbenchTargetResp struct {
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	SiteID      string `json:"siteId"`
	SiteName    string `json:"siteName"`
	ReadOnly    bool   `json:"readOnly"`
}
