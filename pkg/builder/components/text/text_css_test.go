package text

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestTextCSSLinkColorIsSeparateRule(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{LinkColor: "#ff0000"}, &b)
	core.CompileAdvanced("t", &core.AdvancedProps{Color: core.ResponsiveString{Desktop: "#123456"}}, &b)
	out := b.String()
	if !strings.Contains(out, ".sky-c-t {\n  color: #123456;") {
		t.Errorf("正文色应落在容器上:\n%s", out)
	}
	if !strings.Contains(out, ".sky-c-t a {\n  color: #ff0000;") {
		t.Errorf("链接色应落在后代 a 上:\n%s", out)
	}
}

func TestTextCSSOptionalDecls(t *testing.T) {
	var plain core.CSSBuckets
	compileCSS("t", &Props{}, &plain)
	if out := strings.TrimSpace(plain.String()); out != "" {
		t.Errorf("全空的正文组件不应产出任何规则，实际:\n%s", out)
	}

	var b core.CSSBuckets
	compileCSS("t", &Props{ParagraphSpacing: "12px", LineClamp: 3}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-c-t p, .sky-c-t ul, .sky-c-t ol, .sky-c-t blockquote {",
		"margin-top: 12px",
		"margin-bottom: 12px",
		"-webkit-line-clamp: 3",
		"display: -webkit-box",
		"overflow: hidden",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
}

// 有正文时链接颜色跟随站点主题；作者显式颜色优先，无内容组件仍不产出规则。
func TestTextCSSLinkFollowsTheme(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "<p>正文 <a href=\"/x\">链接</a></p>"}, &b)
	out := b.String()
	for _, want := range []string{
		"color: var(--sky-link-color, revert)",
		"text-decoration: var(--sky-link-underline, underline)",
		"var(--sky-link-hover, var(--sky-link-color, currentColor))",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("链接主题回落缺少 %q:\n%s", want, out)
		}
	}

	var author core.CSSBuckets
	compileCSS("t", &Props{Text: "正文", LinkColor: "#ff0000"}, &author)
	if got := author.String(); !strings.Contains(got, "color: #ff0000") || strings.Contains(got, "color: var(--sky-link-color, revert)") {
		t.Errorf("作者链接色必须优先且不再回落:\n%s", got)
	}
}
