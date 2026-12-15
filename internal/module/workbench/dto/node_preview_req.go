package workbenchdto

import json "go_wp/pkg/jsonx"

type NodePreviewReq struct {
	Node        json.RawMessage `json:"node"`
	ProjectID   string          `json:"projectId"`
	CurrentPath string          `json:"currentPath"`
	Lang        string          `json:"lang"`
}

type NodePreviewResp struct {
	HTML string `json:"html"`
	CSS  string `json:"css"`
}
