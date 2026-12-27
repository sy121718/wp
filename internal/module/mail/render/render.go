// Package mailrender 承接邮件相关的 Jet 片段渲染：service 只交业务事实，模板输出归口在这里。
package mailrender

import (
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/internal/templates"
)

// Renderer 实现邮件渲染端口，供组合根注入 service。
type Renderer struct{}

// TrackingPixel 渲染打开追踪 1x1 像素片段。
func (Renderer) TrackingPixel(url string) (string, error) {
	return templates.RenderFragment("mail_tracking_pixel", url)
}

// BodyEndIndex 返回正文闭合标记位置，供邮件追踪注入定位。
func (Renderer) BodyEndIndex(html string) int {
	return templates.BodyEndIndex(html)
}

// Unsubscribe 渲染营销邮件退订区块。
func (Renderer) Unsubscribe(lang string, view maildto.TemplateUnsubscribeView) (string, error) {
	return templates.RenderFragmentForLang("mail_template_unsubscribe", lang, view)
}

// ProductCard 渲染商品卡片块。
func (Renderer) ProductCard(view maildto.TemplateProductCardView) (string, error) {
	return templates.RenderFragmentForLang("mail_template_product_card", "", view)
}

// TemplateDocument 渲染邮件正文文档外壳。
func (Renderer) TemplateDocument(view maildto.TemplateDocumentView) (string, error) {
	return templates.RenderFragment("mail_template_document", view)
}

// TemplateBlock 渲染邮件正文通用块。
func (Renderer) TemplateBlock(view maildto.TemplateBlockView) (string, error) {
	return templates.RenderFragment("mail_template_block", view)
}

// TemplateNodeInner 渲染邮件正文块内层结构。
func (Renderer) TemplateNodeInner(view maildto.TemplateNodeInnerView) (string, error) {
	return templates.RenderFragment("mail_template_node_inner", view)
}

// TestMessage 渲染测试邮件的指定分部（subject / text / html）。
func (Renderer) TestMessage(lang, part string) (string, error) {
	return templates.RenderFragmentForLang("mail_test_message", lang, struct{ Part string }{part})
}

// FormNotice 渲染表单收件通知的主题或正文。
func (Renderer) FormNotice(lang string, view maildto.FormNoticeView) (string, error) {
	return templates.RenderFragmentForLang("mail_form_notice", lang, view)
}
