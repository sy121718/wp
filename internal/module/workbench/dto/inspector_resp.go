package workbenchdto

// OutlineTreeResp 是结构树片段的渲染数据。
type OutlineTreeResp struct {
	HTML string
}

// InspectorPanelResp 是检查器面板片段的渲染数据。
type InspectorPanelResp struct {
	NodeID   string
	NodeType string

	Sections any
}
