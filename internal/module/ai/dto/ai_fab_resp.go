package aidto

// FabViewsCtx 是 fab 视图块的上下文；/ai/ask/stream 与历史回放都用它。
//
// 另三个类型（FabResultView / FabErrorView / FabMsgFact）随死端点 POST /ai/ask 一起退役：
// 前端只走 /ai/ask/stream（见 internal/templates/static/js/ui/ai-fab.js 的 fetch），
// 那份「返回一段结果片段」的形状没有任何真实消费者。
type FabViewsCtx struct {
	Views []any
}

// FabHistoryResp 是悬浮提问历史的 JSON 数据。
type FabHistoryResp struct {
	Items []DialogueTurn `json:"items"`
}

// FabStreamChunk 是悬浮提问 SSE 出口的一段事实。
type FabStreamChunk struct {
	Kind string `json:"kind"`

	Text string `json:"text,omitempty"`

	Answer string `json:"answer,omitempty"`

	Note string `json:"note,omitempty"`
}
