package aidto

import json "go_wp/pkg/jsonx"

// PendingActionConfirmResp 是用户确认或取消 AI 待确认写操作后的 JSON 结果。
type PendingActionConfirmResp struct {
	ActionID   string          `json:"actionId"`
	Status     string          `json:"status"`
	StatusCode int             `json:"statusCode,omitempty"`
	Result     json.RawMessage `json:"result,omitempty"`
}
