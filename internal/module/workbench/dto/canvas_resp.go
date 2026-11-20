package workbenchdto

// CanvasPageResp 是画布布局模板的渲染数据：页面、块、模板与实例四种模式共用。
type CanvasPageResp struct {
	Title      string `view:"title"`
	PageID     string `view:"pageId"`
	IsBlock    bool   `view:"isBlock"`
	IsTemplate bool   `view:"isTemplate"`

	IsStructureTemplate bool   `view:"isStructureTemplate"`
	DraftPath           string `view:"draftPath"`
	Version             int64  `view:"version"`

	Document string `view:"document"`
	Meta     string `view:"meta"`
	Schemas  string `view:"schemas"`

	JSVer string `view:"jsVer"`

	// EditorEntry 是编辑器入口 URL：release 用单文件产物，开发态用未打包源码（便于断点）。
	EditorEntry string `view:"editorEntry"`

	PreviewQS string `view:"previewQS"`

	// PreviewURL 是画布 iframe 的初始地址：页面/块/结构模板/实例四种模式由应用决定，
	// 工具布局只消费这个事实。
	PreviewURL string `view:"previewURL"`

	InstanceMode    bool   `view:"instanceMode"`
	RenderMode      string `view:"renderMode"`
	RenderModeLabel string `view:"renderModeLabel"`
}

// TargetEndpoint 是编辑目标保存端点事实。
type TargetEndpoint struct {
	Path string `json:"path"`
}

// TargetSaveBody 是编辑目标保存请求体字段映射。
type TargetSaveBody struct {
	IDKey string `json:"idKey"`

	DocumentKey string `json:"documentKey"`

	VersionKey string `json:"versionKey,omitempty"`

	PathKey string `json:"pathKey,omitempty"`

	Extras map[string]string `json:"extras,omitempty"`
}

// TargetCapabilities 是编辑目标声明的可用操作。
type TargetCapabilities struct {
	Publish  bool `json:"publish"`
	Build    bool `json:"build"`
	Rollback bool `json:"rollback"`
	History  bool `json:"history"`
	URL      bool `json:"url"`
}

// EditTarget 是工作台编辑目标：保存端点、字段映射与能力。
type EditTarget struct {
	Type     string             `json:"type"`
	Save     TargetEndpoint     `json:"save"`
	SaveBody TargetSaveBody     `json:"saveBody"`
	Caps     TargetCapabilities `json:"caps"`
}
