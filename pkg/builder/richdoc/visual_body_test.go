package richdoc

import (
	"testing"

	"go_wp/pkg/builder/components/text"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestBuildVisualBodyDocumentKeepsText(t *testing.T) {
	for _, html := range []string{"", "<p>商品与文章</p>"} {
		raw, err := BuildVisualBodyDocument(html)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Root []*core.Node `json:"root"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Root) != 1 || doc.Root[0].Type != text.Type {
			t.Fatalf("正文没有生成文本组件: %v %s", err, raw)
		}
		p, err := core.DecodeProps[text.Props](doc.Root[0].Props)
		if err != nil || p.Mode != text.ModeRichText || p.Text == "" || (html != "" && p.Text != html) || (html == "" && hasVisibleContent(p.Text)) {
			t.Fatalf("文本丢失或写入了占位内容: %v %s", err, raw)
		}
	}
}
