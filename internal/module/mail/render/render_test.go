package mailrender

import (
	"strings"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
)

func TestFormNoticePlainTextOnly(t *testing.T) {
	const text = "A & B <label> \"quote\" ' &amp; &#13; &lt;"
	in := &maildto.FormNoticeInput{SiteName: text, PagePath: "/x?a=1&b=2", Instance: text, Fields: map[string]string{text: text + "\nnext"}}
	view := maildto.FormNoticeView{Input: in, Part: "subject"}
	r := Renderer{}
	subject, err := r.FormNotice("zh-CN", view)
	if err != nil || !strings.Contains(subject, text) || strings.ContainsAny(subject, "\r\n") {
		t.Fatalf("主题失真 %q，错误 %v", subject, err)
	}
	view.Part = "text"
	body, err := r.FormNotice("zh-CN", view)
	if err != nil || !strings.Contains(body, text+": "+text+"\nnext") || !strings.Contains(body, in.PagePath) {
		t.Fatalf("纯文本失真 %q，错误 %v", body, err)
	}
	view.Part = "subject"
	in.SiteName = "A\r\nBcc: other@example.com"
	if _, err = r.FormNotice("zh-CN", view); err == nil {
		t.Error("标题包含换行时不能生成邮件")
	}
}

func TestMailHTMLStylesAndEscaping(t *testing.T) {
	r := Renderer{}
	const link = "https://example.com/a?one=1&two=2"
	const href = `href="https://example.com/a?one=1&amp;two=2"`
	check := func(name, out string, err error, wants ...string) {
		t.Helper()
		if err != nil || strings.Contains(out, "var(--") || strings.Contains(out, "&amp;amp;two") || strings.Contains(out, "<script>") {
			t.Fatalf("%s 渲染异常 %q，错误 %v", name, out, err)
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s 缺少 %q，实际 %q", name, want, out)
			}
		}
	}
	card, err := r.ProductCard(maildto.TemplateProductCardView{Title: "<script> &", URL: link, ImageURL: link, PriceCents: 1250, Currency: "USD"})
	check("商品卡", card, err, href, "&lt;script&gt; &amp;", "border:1px solid #eceff3", "color:#1f2328", "color:#c0392b")
	footer, err := r.Unsubscribe("zh-CN", maildto.TemplateUnsubscribeView{UnsubscribeURL: link, PreferenceURL: link})
	check("退订区", footer, err, href, "color:#8a8f98", "border-top:1px solid #eceff3")
	button, err := r.TemplateNodeInner(maildto.TemplateNodeInnerView{IsButton: true, Href: link, Label: "<strong>OK</strong>"})
	check("按钮", button, err, href, "<strong>OK</strong>", "background-color:#2f6fed;color:#ffffff;")
	divider, err := r.TemplateNodeInner(maildto.TemplateNodeInnerView{IsDivider: true})
	check("分隔", divider, err, "border-top:1px solid #e3e6ec")
	doc, err := r.TemplateDocument(maildto.TemplateDocumentView{Body: button + card})
	check("整封邮件", doc, err, "background-color:#ffffff;", button, card)
	message, err := r.TestMessage("zh-CN", "html")
	check("测试邮件", message, err, "color:#888;font-size:13px")
}
