package workbenchdto

import l10ncontract "go_wp/internal/module/l10n/contract"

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
	Slots       l10ncontract.EditorSlots
}
