package workbenchdto

import json "go_wp/pkg/jsonx"

// PreviewCandidateReq 是落库前候选文档同源编译预览请求（P01/P02）。
type PreviewCandidateReq struct {
	ProjectID     string          `json:"projectId"`
	SiteID        string          `json:"siteId"`
	DraftPath     string          `json:"draftPath"`
	Lang          string          `json:"lang"`
	Viewport      string          `json:"viewport"` // desktop | mobile
	DraftDocument json.RawMessage `json:"draftDocument"`
}

// PreviewCandidateResp 返回真实编译后的候选 HTML 与未落库标记。
type PreviewCandidateResp struct {
	HTML      string `json:"html"`
	Viewport  string `json:"viewport"`
	ProjectID string `json:"projectId"`
	SiteID    string `json:"siteId"`
	Lang      string `json:"lang"`
	DraftPath string `json:"draftPath"`
	Persisted bool   `json:"persisted"`
}
