// Package mailrender 承接邮件相关的 Jet 片段渲染：service 只交业务事实，模板输出归口在这里。
package mailrender

import (
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/internal/templates"
)

// TrackingPixel 渲染打开追踪 1x1 像素片段。
func TrackingPixel(url string) (string, error) {
	return templates.RenderFragment("mail_tracking_pixel", url)
}

// BodyEndIndex 返回正文闭合标记位置，供邮件追踪注入定位。
func BodyEndIndex(html string) int {
	return templates.BodyEndIndex(html)
}

// Unsubscribe 渲染营销邮件退订区块。
func Unsubscribe(lang string, view maildto.TemplateUnsubscribeView) (string, error) {
	return templates.RenderFragmentForLang("mail_template_unsubscribe", lang, view)
}

// ProductCard 渲染商品卡片块。
func ProductCard(view maildto.TemplateProductCardView) (string, error) {
	return templates.RenderFragmentForLang("mail_template_product_card", "", view)
}

// TemplateDocument 渲染邮件正文文档外壳。
func TemplateDocument(view maildto.TemplateDocumentView) (string, error) {
	return templates.RenderFragment("mail_template_document", view)
}

// TemplateBlock 渲染邮件正文通用块。
func TemplateBlock(view maildto.TemplateBlockView) (string, error) {
	return templates.RenderFragment("mail_template_block", view)
}

// TemplateNodeInner 渲染邮件正文块内层结构。
func TemplateNodeInner(view maildto.TemplateNodeInnerView) (string, error) {
	return templates.RenderFragment("mail_template_node_inner", view)
}

// TestMessagePart 是测试邮件分部的模板取词数据。
type TestMessagePart struct {
	Part string
	Key  string
}

// TestMessage 渲染测试邮件的指定分部（subject / text / html）。
func TestMessage(lang, part, key string) (string, error) {
	return templates.RenderFragmentForLang("mail_test_message", lang, TestMessagePart{Part: part, Key: key})
}
