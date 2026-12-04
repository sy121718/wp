package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

const l10nDocJSON = `{
  "settings": {"layout": {"mode": "full"}, "seo": {"title": "页面标题", "description": "页面描述"}},
  "root": [
    {"id": "btn1", "type": "core.button", "props": {"text": "了解更多", "action": "internal", "value": "/shop"}},
    {"id": "hd1", "type": "core.heading", "props": {"text": "关于我们", "subtitle": "副标题"}},
    {"id": "frm1", "type": "core.form", "props": {"submitLabel": "发送", "fields": [{"id": "f-1", "type": "text", "name": "q", "label": "你的问题"}]}}
  ]
}`

func l10nRow(slotPath, sourceText, text string) publish.L10nRow {
	hash, err := l10n.SourceHash(sourceText, l10n.KindPlain)
	if err != nil {
		panic(err)
	}
	return publish.L10nRow{
		EntityType: "page", EntityID: "p1", SlotPath: slotPath,
		Lang: "en-US", FieldKind: "plain", Text: text, SourceHash: hash,
	}
}

func compileL10nDoc(t *testing.T, snap *publish.L10nSnapshot, opts ...CompileOption) *CompiledPage {
	t.Helper()
	p, err := ParsePage([]byte(l10nDocJSON))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	base := []CompileOption{
		WithComponentSet(i18nTestComponentSet(t)),
		WithLanguage("en-US"),
		WithL10nEntity(l10n.EntityRef{Type: l10n.EntityPage, ID: "p1"}),
	}
	if snap != nil {
		base = append(base, WithL10nSnapshot(snap))
	}
	base = append(base, opts...)
	res, err := Compile(p, base...)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return res
}

func TestL10nOverlayReplacesApprovedSlot(t *testing.T) {
	snap := publish.NewL10nSnapshot([]publish.L10nRow{
		l10nRow("node/btn1/text", "了解更多", "Learn more"),
		l10nRow("node/hd1/text", "关于我们", "About us"),
	})
	html := compileL10nDoc(t, snap).HTML
	for _, want := range []string{"Learn more", "About us"} {
		if !strings.Contains(html, want) {
			t.Fatalf("产物缺少译文 %q；HTML=%s", want, html)
		}
	}
	for _, bad := range []string{"了解更多", "关于我们"} {
		if strings.Contains(html, bad) {
			t.Fatalf("产物不应保留原文 %q；HTML=%s", bad, html)
		}
	}
}

func TestL10nOverlayFallsBackWhenSlotMissing(t *testing.T) {
	snap := publish.NewL10nSnapshot([]publish.L10nRow{l10nRow("node/btn1/text", "了解更多", "Learn more")})
	html := compileL10nDoc(t, snap).HTML
	if !strings.Contains(html, "关于我们") {
		t.Fatalf("未命中槽位应回退原文；HTML=%s", html)
	}
	if strings.Contains(html, "关于我们</") && strings.Contains(html, "Learn more") == false {
		t.Fatal("命中槽位未被替换")
	}
}

func TestL10nOverlayIgnoresOtherEntity(t *testing.T) {
	other := publish.NewL10nSnapshot([]publish.L10nRow{{
		EntityType: "block", EntityID: "p1", SlotPath: "node/btn1/text",
		Lang: "en-US", FieldKind: "plain", Text: "Block copy", SourceHash: "hash",
	}})
	html := compileL10nDoc(t, other).HTML
	if strings.Contains(html, "Block copy") {
		t.Fatalf("实体类型不匹配时不得覆盖；HTML=%s", html)
	}
	if !strings.Contains(html, "了解更多") {
		t.Fatalf("应当回退原文；HTML=%s", html)
	}
}

func TestL10nOverlayRepeaterElementByID(t *testing.T) {
	snap := publish.NewL10nSnapshot([]publish.L10nRow{l10nRow("node/frm1/fields/f-1/label", "你的问题", "Your question")})
	html := compileL10nDoc(t, snap).HTML
	if !strings.Contains(html, "Your question") {
		t.Fatalf("Repeater 元素译文未生效；HTML=%s", html)
	}
	if strings.Contains(html, "你的问题") {
		t.Fatalf("Repeater 元素原文应被替换；HTML=%s", html)
	}
}

func TestL10nOverlaySeoAndDefaultLang(t *testing.T) {
	snap := publish.NewL10nSnapshot([]publish.L10nRow{
		l10nRow(SEOTitleSlot, "页面标题", "Page title"),
	})
	res := compileL10nDoc(t, snap)
	if !strings.Contains(res.SEOHead, "Page title") {
		t.Fatalf("SEO 标题未走槽位；HEAD=%s", res.SEOHead)
	}
	zh := compileL10nDoc(t, snap, WithLanguage("zh-CN"))
	if !strings.Contains(zh.SEOHead, "页面标题") {
		t.Fatalf("语言不匹配时应回退原文；HEAD=%s", zh.SEOHead)
	}
}

// 源文改动只让译文进入 stale：正式构建仍输出已审译文，只有缺值才回退主语言（契约 2 第 3 条）。
func TestL10nOverlayKeepsApprovedWhenSourceChanged(t *testing.T) {
	stale := publish.L10nRow{
		EntityType: "page", EntityID: "p1", SlotPath: "node/btn1/text",
		Lang: "en-US", FieldKind: "plain", Text: "Approved copy", SourceHash: strings.Repeat("a", 64),
	}
	html := compileL10nDoc(t, publish.NewL10nSnapshot([]publish.L10nRow{stale})).HTML
	if !strings.Contains(html, "Approved copy") {
		t.Fatalf("stale 的已审译文仍须上线；HTML=%s", html)
	}
	if strings.Contains(html, "了解更多") {
		t.Fatalf("有已审值时不应回退主语言；HTML=%s", html)
	}
}

