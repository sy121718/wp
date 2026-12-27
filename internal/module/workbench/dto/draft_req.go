package workbenchdto

type InspectorPanelReq struct {
	NodeID    string `form:"nodeId"`
	Document  string `form:"document"`
	Tab       string `form:"tab"`
	Device    string `form:"device"`
	ProjectID string `form:"projectId"`
	// Lang 是当前编辑语种；非工程主语言时检查器只解锁可本地化字段。
	Lang       string `form:"lang"`
	EntityType string `form:"entityType"`
	EntityID   string `form:"entityId"`
}

type OutlineTreeReq struct {
	Document   string `form:"document"`
	SelectedID string `form:"selectedId"`
	Filter     string `form:"filter"`
}

type TemplatePreviewDraftReq struct {
	Editor        string `form:"editor" binding:"omitempty,oneof=0 1"`
	InstanceID    string `form:"instance"`
	ID            string `form:"id"`
	DraftDocument string `form:"draftDocument"`
	ProjectID     string `form:"projectId"`
	EntityType    string `form:"entityType"`
	EntityID      string `form:"entityId"`
	Lang          string `form:"lang"`
}

type NavigationCreateReq struct {
	ProjectID string `form:"projectId" binding:"required"`
	Title     string `form:"title" binding:"required"`
	Path      string `form:"path" binding:"required"`
	Kind      string `form:"kind" binding:"required"`
}

type SEOScoreReq struct {
	DraftDocument string `form:"draftDocument"`
	URL           string `form:"url"`
}

type PreviewDraftReq struct {
	Editor          string `form:"editor" binding:"omitempty,oneof=0 1"`
	ID              string `form:"id"`
	DraftDocument   string `form:"draftDocument"`
	ExpectedVersion string `form:"expectedVersion"`
	ProjectID       string `form:"projectId"`
	Lang            string `form:"lang"`
}

type BlockPreviewDraftReq struct {
	Editor          string `form:"editor" binding:"omitempty,oneof=0 1"`
	ID              string `form:"id"`
	ProjectID       string `form:"projectId"`
	DraftDocument   string `form:"draftDocument"`
	ExpectedVersion string `form:"expectedVersion"`
	Lang            string `form:"lang"`
	EntityType      string `form:"entityType"`
	EntityID        string `form:"entityId"`
}
