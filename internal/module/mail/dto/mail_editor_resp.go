package maildto

// TemplateEditorMeta 是 Jet 嵌入模板编辑器的正文与预编译结果。
type TemplateEditorMeta struct {
	Tree         map[string]any `json:"tree"`
	CompiledHTML string         `json:"compiledHtml"`
	CompiledText string         `json:"compiledText"`
	// Version 是编辑基线版本：保存时回传 baseVersion 做乐观锁（冲突 409）。
	Version int64 `json:"version"`
}

// AutomationCanvasMeta 是流程画布真实读取的页面数据岛。
type AutomationCanvasMeta struct {
	AutomationID      uint64                     `json:"automationId"`
	Name              string                     `json:"name"`
	Description       string                     `json:"description"`
	TriggerType       string                     `json:"triggerType"`
	TriggerParams     map[string]any             `json:"triggerParams"`
	TriggerFrequency  string                     `json:"triggerFrequency"`
	Entry             string                     `json:"entry"`
	Status            string                     `json:"status"`
	Version           int                        `json:"version"`
	IsNew             bool                       `json:"isNew"`
	StructureEditable bool                       `json:"structureEditable"`
	NodeTypes         []AutomationNodeType       `json:"nodeTypes"`
	Templates         []AutomationTemplateOption `json:"templates,omitzero"`
	KnownTags         []string                   `json:"knownTags,omitzero"`
}

// AutomationTemplateOption 是画布发信节点可选的邮件模板摘要。
type AutomationTemplateOption struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// AutomationNodeType 描述流程画布可选节点及服务端允许的出口。
type AutomationNodeType struct {
	Value          string   `json:"value"`
	Label          string   `json:"label"`
	Hint           string   `json:"hint"`
	Outlets        []string `json:"outlets"`
	Disabled       bool     `json:"disabled,omitzero"`
	DisabledReason *string  `json:"disabledReason,omitzero"`
}
