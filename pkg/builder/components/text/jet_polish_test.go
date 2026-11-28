package text

import (
	"go_wp/pkg/builder/core"
	"strings"
	"testing"
)

func TestRichTablePartsPreserveSanitizedBytes(t *testing.T) {
	for _, raw := range []string{
		"<p>正文</p>",
		"<p>前</p><table><caption>清单</caption><tr><td>中文</td></tr></table><pre>后</pre>",
		"<table><tr><td><table><tr><td>内表</td></tr></table></td></tr></table><table><tr><td>第二表</td></tr></table>",
		`<p>文本 &lt;table&gt;</p><img src="https://example.test/a.svg" alt="表格">`,
	} {
		t.Run(raw, func(t *testing.T) {
			v, err := BuildView(&Props{Text: raw}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var joined strings.Builder
			tables := 0
			for _, part := range v.RichParts {
				joined.WriteString(part.Content)
				if part.IsTable {
					tables++
					if !strings.HasPrefix(part.Content, "<table") || !strings.HasSuffix(part.Content, "</table>") {
						t.Fatalf("表格片段不完整: %s", part.Content)
					}
				}
			}
			if joined.String() != v.SanitizedContent {
				t.Fatalf("拆分改变内容: %q != %q", joined.String(), v.SanitizedContent)
			}
			if strings.Contains(v.SanitizedContent, "<table") && tables == 0 {
				t.Fatal("表格未被识别")
			}
		})
	}
}

func TestTextPolishCSSContentBoundaries(t *testing.T) {
	for _, mode := range []string{ModePlainText, ModeRichText} {
		var b core.CSSBuckets
		CompileCSS("text", &Props{Mode: mode, Text: "正文"}, &b)
		css := b.String()
		if !strings.Contains(css, "overflow-wrap: anywhere") {
			t.Fatalf("正文缺少断行: %s", css)
		}
		if mode == ModeRichText {
			for _, want := range []string{".sky-text-table", "overflow-x: auto", "max-width: 32ch", "word-break: keep-all"} {
				if !strings.Contains(css, want) {
					t.Errorf("缺少 %s", want)
				}
			}
		}
	}
}
