package pagedto

import json "go_wp/pkg/jsonx"

// CandidateIssue 描述候选页面文档或路径校验中的单个可定位问题（P06）。
type CandidateIssue struct {
	NodeID  string `json:"nodeId,omitempty"`
	Field   string `json:"field,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ValidateCandidateReq 是落库前候选页面校验请求（零写入）。
type ValidateCandidateReq struct {
	ProjectID     string          `json:"projectId"`
	SiteID        string          `json:"siteId"`
	DraftPath     string          `json:"draftPath"`
	Document      json.RawMessage `json:"document"`
	ExcludePageID string          `json:"excludePageId"`
}

// ValidateCandidateResp 返回候选文档校验结果与精确问题列表。
type ValidateCandidateResp struct {
	Valid  bool             `json:"valid"`
	Issues []CandidateIssue `json:"issues"`
}

// SelectionPatchReq 描述画布选区协作编辑请求（C01/C02）。
type SelectionPatchReq struct {
	ProjectID           string          `json:"projectId"`
	PageID              string          `json:"pageId"`
	BaseDraftVersion    int64           `json:"baseDraftVersion"`
	LocalEditSeq        int64           `json:"localEditSeq"`
	CurrentLocalEditSeq int64           `json:"currentLocalEditSeq"`
	SelectedNodeIDs     []string        `json:"selectedNodeIds"`
	SnapshotDocument    json.RawMessage `json:"snapshotDocument"`
	PatchNodes          map[string]map[string]any `json:"patchNodes"`
}

// SelectionPatchResp 返回合并后的候选文档（后台不直接写库，交编辑器历史栈与自动保存队列）。
type SelectionPatchResp struct {
	PageID           string          `json:"pageId"`
	BaseDraftVersion int64           `json:"baseDraftVersion"`
	LocalEditSeq     int64           `json:"localEditSeq"`
	ChangedNodeIDs   []string        `json:"changedNodeIds"`
	CandidateDoc     json.RawMessage `json:"candidateDocument"`
	Persisted        bool            `json:"persisted"`
}
