package workbenchdto

// OutlineTreeResp 是结构树片段的渲染数据：节点事实归 Go，DOM 与取词归 Jet 模板。
type OutlineTreeResp struct {
	Nodes any
}

// InspectorPanelResp 是检查器面板片段的渲染数据。
type InspectorPanelResp struct {
	NodeID   string
	NodeType string

	Sections any

	// 非工程主语言时只解锁可本地化槽位：模板按这些事实渲染就地编辑卡片。
	L10nEnabled bool
	ProjectID   string
	EntityType  string
	EntityID    string
	Lang        string
	Rows        []L10nSlotView
}

// L10nSlotView 是检查器里一条本地化槽位的事实（原文 + 译文 + 版本）。
type L10nSlotView struct {
	Path           string
	Kind           string
	Source         string
	Approved       string
	ApprovedSource string
	Draft          string
	DraftEngine    string
	Version        int64
	Missing        bool
	Stale          bool
	Synced         bool
	DraftStale     bool
	// Suggestions 是翻译记忆建议：工作台侧不预先请求候选，模板按空集合隐藏该按钮。
	Suggestions []L10nSuggestion
}

// L10nSuggestion 是翻译记忆建议的一条事实（与翻译中心同形）。
type L10nSuggestion struct {
	SourceText string
	Text       string
}
