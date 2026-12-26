package maildto

import (
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
)

type AutomationNodeItem struct {
	Key    string            `json:"key"`
	Type   string            `json:"type"`
	Params map[string]any    `json:"params,omitempty"`
	Out    map[string]string `json:"out"`

	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`
}

type AutomationItem struct {
	NextStatus    string          `json:"-"`
	ID            uint64          `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	TriggerType   string          `json:"triggerType"`
	TriggerParams map[string]any  `json:"triggerParams,omitempty"`
	Definition    json.RawMessage `json:"definition"`

	Entry string               `json:"entry"`
	Nodes []AutomationNodeItem `json:"nodes"`

	TriggerFrequency string `json:"triggerFrequency"`
	Status           string `json:"status"`
	Version          int    `json:"version"`
	CreateTime       string `json:"createTime"`
}

type AutomationListResp struct {
	Pagination pagination.Page  `json:"-"`
	Items      []AutomationItem `json:"items"`
	Total      int64            `json:"total"`
}

type AutomationRunItem struct {
	ID           uint64              `json:"id"`
	AutomationID uint64              `json:"automationId"`
	ContactID    uint64              `json:"contactId"`
	Email        string              `json:"email"`
	Status       string              `json:"status"`
	CurrentNode  string              `json:"currentNode"`
	NextRunAt    string              `json:"nextRunAt"`
	Failure      facing.NamedMessage `json:"-"`
	ErrorMessage string              `json:"errorMessage"`
	TriggerEvent string              `json:"triggerEvent"`
	StartedAt    string              `json:"startedAt"`
	FinishedAt   string              `json:"finishedAt"`
}

type AutomationRunListResp struct {
	FilterID   string              `json:"-"`
	FilterRuns []string            `json:"-"`
	Pagination pagination.Page     `json:"-"`
	Items      []AutomationRunItem `json:"items"`
	Total      int64               `json:"total"`
	Counts     map[string]int64    `json:"counts"`
}

type AutomationNodeLogItem struct {
	NodeKey    string              `json:"nodeKey"`
	NodeType   string              `json:"nodeType"`
	Status     string              `json:"status"`
	Message    facing.NamedMessage `json:"-"`
	Detail     string              `json:"detail"`
	CreateTime string              `json:"createTime"`
}
