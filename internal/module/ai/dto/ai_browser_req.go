package aidto

import json "go_wp/pkg/jsonx"

type BrowserClaimReq struct {
	ProjectID  string `json:"projectId" binding:"max=64"`
	SiteID     string `json:"siteId" binding:"max=64"`
	BrowserKey string `json:"browserKey" binding:"required,len=64,hexadecimal"`
}
type BrowserResultReq struct {
	BrowserClaimReq
	Token  string          `json:"token" binding:"required,len=64,hexadecimal"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
}
type BrowserObservation struct {
	Audit     *BrowserAudit `json:"audit,omitzero"`
	URL       string        `json:"url,omitempty"`
	Title     string        `json:"title,omitempty"`
	Text      string        `json:"text,omitempty"`
	Refs      []BrowserRef  `json:"refs,omitempty"`
	Confirmed bool          `json:"confirmed,omitzero"`
}
type BrowserRef struct {
	Ref   string `json:"ref"`
	Role  string `json:"role"`
	Label string `json:"label"`
}

// BrowserAudit 只接收可见结构与排版样本，不接收源码、链接地址或动作载荷。
type BrowserAudit struct {
	Description    string           `json:"description"`
	Headings       []BrowserHeading `json:"headings"`
	Images         int              `json:"images"`
	MissingAlt     int              `json:"missingAlt"`
	Links          int              `json:"links"`
	UnlabeledLinks int              `json:"unlabeledLinks"`
	NavLinks       int              `json:"navLinks"`
	Actions        []string         `json:"actions"`
	ViewportWidth  int              `json:"viewportWidth"`
	ContentWidth   int              `json:"contentWidth"`
	BodyFontSize   int              `json:"bodyFontSize"`
	BodyColor      string           `json:"bodyColor"`
	Background     string           `json:"background"`
	FontFamily     string           `json:"fontFamily"`
	Truncated      bool             `json:"truncated"`
}

type BrowserHeading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
}
