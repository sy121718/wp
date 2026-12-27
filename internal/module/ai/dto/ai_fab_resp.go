package aidto

// FabViewsCtx 是 fab 视图块的上下文；/ai/ask/stream 与历史回放都用它。
type FabViewsCtx struct {
	Views []any
}

// FabHistoryResp 是悬浮提问历史的 JSON 数据。
type FabHistoryResp struct {
	Items []DialogueTurn `json:"items"`
}

// ActionConfirmCardResp 是待人工确认写操作的 SSE 结构化卡片。
type ActionConfirmCardResp struct {
	ActionID         string   `json:"actionId"`
	Method           string   `json:"method"`
	Path             string   `json:"path"`
	Summary          string   `json:"summary"`
	WouldAffectCount int      `json:"wouldAffectCount,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
	DiffPreview      any      `json:"diffPreview,omitempty"`
	PreviewURL       string   `json:"previewUrl,omitempty"`
	ExpiresAt        string   `json:"expiresAt,omitempty"`
}

// PreviewCardResp 是页面或画布变更后的 SSE 预览链接卡片。
type PreviewCardResp struct {
	Title      string `json:"title,omitempty"`
	PreviewURL string `json:"previewUrl"`
	Summary    string `json:"summary,omitempty"`
}

// FabStreamChunk 是悬浮提问 SSE 出口的一段事实。
type FabStreamChunk struct {
	RoleMatch *RoleMatch `json:"roleMatch,omitempty"`
	Kind      string     `json:"kind"`

	Text string `json:"text,omitempty"`

	Answer string `json:"answer,omitempty"`

	Note string `json:"note,omitempty"`

	ActionConfirm *ActionConfirmCardResp `json:"actionConfirm,omitempty"`

	Preview *PreviewCardResp `json:"preview,omitempty"`
}
