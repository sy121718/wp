package aidto

import (
	json "go_wp/pkg/jsonx"
	"time"
)

// TaskBudgetConfig 是单任务执行预算配置（任务书 5.2.7）。
type TaskBudgetConfig struct {
	MaxDurationSec  int     `json:"maxDurationSec"`
	MaxModelRounds  int     `json:"maxModelRounds"`
	MaxToolCalls    int     `json:"maxToolCalls"`
	MaxCostUSD      float64 `json:"maxCostUsd"`
	MaxIdleTurns    int     `json:"maxIdleTurns"`
	MaxConcurrency  int     `json:"maxConcurrency"`
	MaxAutoRevision int     `json:"maxAutoRevision"`
}

// TaskUsage 记录任务真实消耗；UnknownCostCount > 0 表示存在费用未知的调用，不得按 0 结算。
type TaskUsage struct {
	ModelRounds      int     `json:"modelRounds"`
	ToolCalls        int     `json:"toolCalls"`
	KnownCostUSD     float64 `json:"knownCostUsd"`
	UnknownCostCount int     `json:"unknownCostCount"`
	IdleTurns        int     `json:"idleTurns"`
	AutoRevisions    int     `json:"autoRevisions"`
}

type TaskPlanStep struct {
	StepUID string   `json:"stepUid"`
	Title   string   `json:"title"`
	Tool    string   `json:"tool,omitempty"`
	Deps    []string `json:"deps,omitempty"`
	Status  string   `json:"status"`
}

type TaskPlan struct {
	Version    int            `json:"version"`
	Summary    string         `json:"summary,omitempty"`
	Steps      []TaskPlanStep `json:"steps"`
	GapMessage string         `json:"gapMessage,omitempty"`
	Missing    int            `json:"missing,omitempty"`
}

type TaskCreateReq struct {
	SessionID     int64           `json:"sessionId" form:"sessionId"`
	ProjectID     string          `json:"projectId" form:"projectId"`
	SiteID        string          `json:"siteId" form:"siteId"`
	Lang          string          `json:"lang" form:"lang"`
	SourceEntry   string          `json:"sourceEntry" form:"sourceEntry"`
	SourceContext json.RawMessage `json:"sourceContext"`
	Goal          string          `json:"goal" form:"goal" binding:"required,max=4000"`
	Forbidden     []string        `json:"forbidden"`
	Acceptance    []string        `json:"acceptance"`
}

type TaskControlReq struct {
	Action      string   `json:"action" binding:"required"` // pause|resume|cancel|retry_failed|fork
	Reason      string   `json:"reason"`
	Goal        string   `json:"goal"`
	RemoveSteps []string `json:"removeSteps"`
}

type TaskSideQuestionReq struct {
	ProviderKey string `json:"providerKey" binding:"max=50"`
	Model       string `json:"model" binding:"max=120"`
	Question    string `json:"question" binding:"required,max=2000"`
}

type TaskSideQuestionResp struct {
	TaskID           string `json:"taskId"`
	SnapshotPlanVer  int    `json:"snapshotPlanVersion"`
	SnapshotCandVer  int    `json:"snapshotCandidateVersion"`
	Answer           string `json:"answer"`
	MutatedMainTask  bool   `json:"mutatedMainTask"`
	ReadOnlyEnforced bool   `json:"readOnlyEnforced"`
}

type TaskReviseReq struct {
	PlanSummary string         `json:"planSummary"`
	NewGoal     string         `json:"newGoal"`
	Steps       []TaskPlanStep `json:"steps"`
	DropSteps   []string       `json:"dropSteps"`
	GapMessage  string         `json:"gapMessage"`
	Missing     int            `json:"missing"`
	WaitInput   bool           `json:"waitInput"`
}

type TaskCandidateCreateReq struct {
	TargetType   string          `json:"targetType" binding:"required"`
	TargetID     string          `json:"targetId"`
	BaseVersion  int64           `json:"baseVersion"`
	LocalEditSeq int64           `json:"localEditSeq"`
	DocumentJSON json.RawMessage `json:"documentJson"`
	DiffJSON     json.RawMessage `json:"diffJson"`
	SourcesJSON  json.RawMessage `json:"sourcesJson"`
	ScopeJSON    json.RawMessage `json:"scopeJson"`
}

type TaskResp struct {
	ID            string           `json:"id"`
	SessionID     int64            `json:"sessionId"`
	OwnerID       int64            `json:"ownerId"`
	ProjectID     string           `json:"projectId"`
	SiteID        string           `json:"siteId"`
	Lang          string           `json:"lang"`
	SourceEntry   string           `json:"sourceEntry"`
	SourceContext json.RawMessage  `json:"sourceContext"`
	Goal          string           `json:"goal"`
	Forbidden     []string         `json:"forbidden"`
	Acceptance    []string         `json:"acceptance"`
	PlanVersion   int              `json:"planVersion"`
	Plan          TaskPlan         `json:"plan"`
	Status        string           `json:"status"`
	StopReason    string           `json:"stopReason"`
	Budget        TaskBudgetConfig `json:"budget"`
	Usage         TaskUsage        `json:"usage"`
	ActiveRunID   string           `json:"activeRunId"`
	NextSeq       int64            `json:"nextSeq"`
	Archived      bool             `json:"archived"`
	CreateTime    time.Time        `json:"createTime"`
	UpdateTime    time.Time        `json:"updateTime"`
}

type TaskEventResp struct {
	Seq         int64           `json:"seq"`
	TaskID      string          `json:"taskId"`
	Kind        string          `json:"kind"`
	StepUID     string          `json:"stepUid,omitempty"`
	PlanVersion int             `json:"planVersion"`
	Payload     json.RawMessage `json:"payload"`
	CreateTime  time.Time       `json:"createTime"`
}

type TaskListCountsResp struct {
	Running        int64      `json:"running"`
	WaitingConfirm int64      `json:"waitingConfirm"`
	WaitingInput   int64      `json:"waitingInput"`
	Paused         int64      `json:"paused"`
	Reconciling    int64      `json:"reconciling"`
	Completed      int64      `json:"completed"`
	Failed         int64      `json:"failed"`
	ArchivedCount  int64      `json:"archivedCount"`
	Tasks          []TaskResp `json:"tasks"`
}

type TaskMetricsResp struct {
	ByStatus         map[string]int64 `json:"byStatus"`
	BacklogCount     int64            `json:"backlogCount"`
	ReconcilingCount int64            `json:"reconcilingCount"`
	FailedCount      int64            `json:"failedCount"`
}

type TaskListQueryReq struct {
	ProjectID string `form:"projectId"`
	SiteID    string `form:"siteId"`
	Status    string `form:"status"`
	Archived  string `form:"archived"`
	Limit     int    `form:"limit"`
}

// TaskArchiveReq 是工作台会话归档 / 恢复请求体；省略 archived 时默认归档（true）。
type TaskArchiveReq struct {
	Archived *bool `json:"archived"`
}

type TaskMetricsQueryReq struct {
	ProjectID string `form:"projectId"`
	SiteID    string `form:"siteId"`
}

type TaskEventsQueryReq struct {
	AfterSeq int64  `form:"afterSeq"`
	Stream   string `form:"stream"`
}
