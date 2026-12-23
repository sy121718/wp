package maildto

import "go_wp/pkg/facing"

import json "go_wp/pkg/jsonx"

// SaveAutomationReq 是画布保存所用的 JSON 请求。
type SaveAutomationReq struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	TriggerType string `json:"triggerType"`

	TriggerParams map[string]any `json:"triggerParams"`

	TriggerFrequency string `json:"triggerFrequency"`

	Definition json.RawMessage `json:"definition"`
	OperatorID uint64          `json:"-" form:"-"`
}

type AutomationListReq struct {
	Status   string
	Page     int
	PageSize int
}

type SetAutomationStatusReq struct {
	ID         uint64
	Status     string
	OperatorID uint64
}

type AutomationPosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type SaveAutomationLayoutReq struct {
	ID        uint64                        `json:"id" form:"id"`
	Positions map[string]AutomationPosition `json:"positions" form:"positions"`
}

type AutomationRunReq struct {
	AutomationID uint64
	ContactID    uint64
	OperatorID   uint64
}

type AutomationRunListReq struct {
	AutomationID uint64
	Status       string
	Statuses     []string
	Page         int
	PageSize     int
}

type AutomationRunDetailResp struct {
	Run            AutomationRunItem `json:"run"`
	AutomationID   uint64            `json:"automationId"`
	AutomationName string            `json:"automationName"`
	Email          string            `json:"email"`
	Name           string            `json:"name"`

	DoneNodes  int `json:"doneNodes"`
	TotalNodes int `json:"totalNodes"`

	Explanation facing.NamedMessage `json:"-"`
	Explain     string              `json:"explain"`

	Timeline []AutomationNodeLogItem `json:"timeline"`
}
