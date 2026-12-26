package maildto

import json "go_wp/pkg/jsonx"

// TemplateFilter 是模板列表的筛选事实（关键词模糊 + 语言精确）。
//
// HasLocale 区分「不过滤语言」与「只看通用模板（locale = ”）」：
// 空串本身是合法值，不能用「空串即不过滤」来判别。
type TemplateFilter struct {
	Keyword   string
	Locale    string
	HasLocale bool
	HasFilter bool
}

type TemplateItem struct {
	ID          uint64 `json:"id"`
	TemplateKey string `json:"templateKey"`
	Locale      string `json:"locale"`
	Name        string `json:"name"`
	Subject     string `json:"subject"`
	BodyHTML    string `json:"bodyHtml"`
	BodyText    string `json:"bodyText"`

	BodyJSON json.RawMessage `json:"bodyJson,omitempty"`

	BodyCompiledHTML string   `json:"bodyCompiledHtml,omitempty"`
	BodyCompiledText string   `json:"bodyCompiledText,omitempty"`
	Variables        []string `json:"variables"`
	Status           int      `json:"status"`
	Version          int64    `json:"version"`
	UpdateTime       string   `json:"updateTime"`
	// IsSystem 标记预置模板：可改内容，不可删除（删了会让注册验证 / 找回密码断链）。
	IsSystem  bool `json:"isSystem"`
	CanDelete bool `json:"-"`
}

type SendResult struct {
	LogID      uint64 `json:"logId"`
	To         string `json:"to"`
	Queued     bool   `json:"queued"`
	Suppressed bool   `json:"suppressed"`
}

// 邮件正文渲染片段的事实：模板执行时直接吃这些结构，不含请求/响应字段。
// TemplateDocumentView 是邮件正文独立片段的外壳事实。
type TemplateDocumentView struct {
	Body string
}

// TemplateVersionItem 是模板历史版本条目。
type TemplateVersionItem struct {
	Version    int64  `json:"version"`
	Subject    string `json:"subject"`
	BodyHTML   string `json:"bodyHtml"`
	BodyText   string `json:"bodyText"`
	CreateTime string `json:"createTime"`
}

// TemplateUnsubscribeView 是营销邮件底部退订区块的渲染事实。
// UnsubscribeURL / PreferenceURL 是已签发的绝对地址；语言由 RenderFragmentForLang 注入。
type TemplateUnsubscribeView struct {
	UnsubscribeURL string
	PreferenceURL  string
}

// TemplateBlockView 是通用邮件正文块的渲染事实。
type TemplateBlockView struct {
	IsRaw     bool
	Raw       string
	ClassAttr string
	Style     string
	Inner     string
}

// TemplateNodeInnerView 是邮件正文块各显示分支的渲染事实。
type TemplateNodeInnerView struct {
	IsContainer bool
	Inner       string
	IsText      bool
	Text        string
	IsButton    bool
	Href        string
	Label       string
	IsImage     bool
	Src         string
	Alt         string
	Width       string
	IsDivider   bool
	IsSpacer    bool
	Height      string
	IsSocial    bool
}

// TemplatePresetItem 是模板预设条目（body_json 可直接作为新建模板的正文）。
type TemplatePresetItem struct {
	Key      string          `json:"key"`
	NameKey  string          `json:"nameKey"`
	Category string          `json:"category"`
	BodyJSON json.RawMessage `json:"bodyJson"`
}

// TemplateProductCardView 是商品卡片块的渲染事实（价格文本已格式化，图片/链接已转义）。
type TemplateProductCardView struct {
	Title      string
	PriceCents int64
	Currency   string
	ImageURL   string
	URL        string
}

// TemplateVariableCatalog 是编辑器「插入变量」的变量目录。
type TemplateVariableCatalog struct {
	Contact []string `json:"contact"`
	Attrs   []string `json:"attrs"`
	System  []string `json:"system"`
}
