package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

const l10nRepeaterDoc = `{
  "settings": {"layout": {"mode": "full"}},
  "root": [
    {"id": "frm1", "type": "core.form", "props": {"submitLabel": "发送", "fields": [
      {"id": "f-1", "type": "text", "name": "q", "label": "你的问题"},
      {"id": "f-2", "type": "text", "name": "e", "label": "你的邮箱"}
    ]}}
  ]
}`

const l10nRepeaterDocReordered = `{
  "settings": {"layout": {"mode": "full"}},
  "root": [
    {"id": "frm1", "type": "core.form", "props": {"submitLabel": "发送", "fields": [
      {"id": "f-2", "type": "text", "name": "e", "label": "你的邮箱"},
      {"id": "f-1", "type": "text", "name": "q", "label": "你的问题"}
    ]}}
  ]
}`

func compileL10nDocString(t *testing.T, doc string, snap *publish.L10nSnapshot) *CompiledPage {
	t.Helper()
	p, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	res, err := Compile(p,
		WithComponentSet(i18nTestComponentSet(t)),
		WithLanguage("en-US"),
		WithL10nEntity(l10n.EntityRef{Type: l10n.EntityPage, ID: "p1"}),
		WithL10nSnapshot(snap),
	)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return res
}

// 元素重排后译文仍按稳定 ID 命中，不错位。
func TestL10nOverlayRepeaterKeepsSlotAfterReorder(t *testing.T) {
	snap := publish.NewL10nSnapshot([]publish.L10nRow{
		l10nRow("node/frm1/fields/f-1/label", "你的问题", "Your question"),
		l10nRow("node/frm1/fields/f-2/label", "你的邮箱", "Your email"),
	})
	html := compileL10nDocString(t, l10nRepeaterDocReordered, snap).HTML
	first := strings.Index(html, "Your email")
	second := strings.Index(html, "Your question")
	if first < 0 || second < 0 {
		t.Fatalf("重排后译文丢失；HTML=%s", html)
	}
	if first > second {
		t.Fatalf("译文未跟随元素顺序；HTML=%s", html)
	}
}
