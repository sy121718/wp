package workbenchdto

import (
	"go_wp/internal/builder/extensions/presets"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

// CanvasMeta 是工作台四种宿主通过 wb-meta 数据岛交给编辑器的事实。
// 指针字段区分「宿主未提供」与「已提供空值、零值或 false」。
type CanvasMeta struct {
	MediaBaseURL     string                                `json:"mediaBaseUrl"`
	BusinessPresets  []presets.BusinessPreset              `json:"businessPresets"`
	ComponentActions map[string][]builder.EditorActionSpec `json:"componentActions"`
	Target           EditTarget                            `json:"target"`
	PageID           string                                `json:"pageId"`
	ProjectID        string                                `json:"projectId"`
	SiteID           string                                `json:"siteId,omitempty"`
	DraftPath        string                                `json:"draftPath"`
	Blocks           []BlockSummary                        `json:"blocks"`

	Version       *int64           `json:"version,omitzero"`
	SaveBase      string           `json:"saveBase,omitempty"`
	ThemeID       *string          `json:"themeId,omitzero"`
	ThemeSettings *json.RawMessage `json:"themeSettings,omitzero"`
	BlockName     *string          `json:"blockName,omitzero"`
	Kind          *string          `json:"kind,omitzero"`
	ReturnURL     string           `json:"returnUrl,omitempty"`
	TemplateName  *string          `json:"templateName,omitzero"`
	EntityType    *string          `json:"entityType,omitzero"`
	EntityID      *string          `json:"entityId,omitzero"`
	NoEntity      *bool            `json:"noEntity,omitzero"`
	InstanceMode  bool             `json:"instanceMode,omitzero"`
	RenderMode    string           `json:"renderMode,omitempty"`
	// Lang 是当前编辑语种：预览与检查器请求都带它，切语种后画布走 Overlay。
	Lang string `json:"lang,omitempty"`
}

// BlockSummary 是工作台的全局块选择项；无预设时两个预设字段仍编码为 null。
type BlockSummary struct {
	ID            string  `json:"id"`
	ProjectID     string  `json:"projectId"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Category      string  `json:"category"`
	ReuseMode     string  `json:"reuseMode"`
	PresetKey     *string `json:"presetKey"`
	PresetVersion *int    `json:"presetVersion"`
}

// CanvasPageResp 是画布布局模板的渲染数据：页面、块、模板与实例四种模式共用。
type CanvasPageResp struct {
	Title        string `view:"title"`
	TitleKind    string `view:"titleKind"`
	TitleSubject string `view:"titleSubject"`
	ReturnURL    string `view:"returnUrl"`
	PageID       string `view:"pageId"`
	ProjectID    string `view:"projectId"`
	IsBlock      bool   `view:"isBlock"`
	IsTemplate   bool   `view:"isTemplate"`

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

	InstanceMode bool   `view:"instanceMode"`
	RenderMode   string `view:"renderMode"`

	// 顶栏语种切换器的事实：工程启用语种、主语言与当前编辑语种。
	Langs       []string `view:"projectLangs"`
	DefaultLang string   `view:"defaultLang"`
	CurrentLang string   `view:"editorLang"`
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
