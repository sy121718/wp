package blueprintdto

import json "go_wp/pkg/jsonx"

// SaveFromPageReq 将页面草稿另存为工程私有蓝图请求。
type SaveFromPageReq struct {
	ProjectID string          `json:"projectId" binding:"required"`
	Name      string          `json:"name" binding:"required"`
	Kind      string          `json:"kind" binding:"required"`
	Document  json.RawMessage `json:"document" binding:"required"`
}
