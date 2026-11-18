package workbenchdto

import json "go_wp/pkg/jsonx"

// DiagnosticsReq 是检查面板的显式 JSON 输入：编辑器当前文档。
//
// 文档形状与保存/预览完全一致，不为诊断另造第二套格式；面板只读，
// 不写库、不改页面版本。
type DiagnosticsReq struct {
	Document json.RawMessage `json:"document"`
}

// DiagnosticsIssueResp 是一条可定位问题的展示事实：严重度、路径、节点与信息。
type DiagnosticsIssueResp struct {
	NodeID   string
	NodeType string
	Path     string
	Severity string
	Message  string
}

// DiagnosticsResp 是检查面板片段的渲染数据。
type DiagnosticsResp struct {
	Issues []DiagnosticsIssueResp
}
