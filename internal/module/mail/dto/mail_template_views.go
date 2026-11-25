package maildto

// TemplateDocumentView 是邮件正文独立片段的外壳事实。
type TemplateDocumentView struct {
	Body string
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
