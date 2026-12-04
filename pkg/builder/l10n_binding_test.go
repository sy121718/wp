package builder

import (
	"context"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
)

func productRow(entityID, field, source, text string) publish.L10nRow {
	hash, err := l10n.SourceHash(source, l10n.KindPlain)
	if err != nil {
		panic(err)
	}
	return publish.L10nRow{
		EntityType: l10n.EntityProduct, EntityID: entityID, SlotPath: field,
		Lang: "en-US", FieldKind: "plain", Text: text, SourceHash: hash,
	}
}

func bindingDoc() *Page {
	return &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{{
			ID:    "card1",
			Type:  "core.card",
			Props: json.RawMessage(`{"layout":"vertical","title":"默认标题","label":"购买"}`),
			Bindings: map[string]core.PropBinding{
				"title": {Field: "product.name", EntityType: "product", EntityID: "prod-99"},
			},
		}},
	}
}

func compileBindingDoc(t *testing.T, snap *publish.L10nSnapshot) *CompiledPage {
	t.Helper()
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewEntitySourceRegistry()
	if err := reg.Register(&stubDynSource{
		typ:    "product",
		fields: []string{"name"},
		items: map[string]map[string]string{
			"prod-99": {"product.name": "极光机械键盘"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	res, err := Compile(bindingDoc(),
		WithComponentSet(set),
		WithEntitySourceRegistry(reg),
		WithLanguage("en-US"),
		WithL10nSnapshot(snap),
	)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return res
}

// 链路三：绑定属性取被绑定实体的已审译文，组件侧不生成同名槽位。
func TestL10nBindingUsesEntityTranslation(t *testing.T) {
	snap := publish.NewL10nSnapshot([]publish.L10nRow{productRow("prod-99", "name", "极光机械键盘", "Aurora Keyboard")})
	html := compileBindingDoc(t, snap).HTML
	if !strings.Contains(html, "Aurora Keyboard") {
		t.Fatalf("绑定属性应取实体译文；HTML=%s", html)
	}
	if strings.Contains(html, "极光机械键盘") {
		t.Fatalf("原文应被译文替换；HTML=%s", html)
	}

	node := bindingDoc().Root[0]
	for _, slot := range NodeSlots(node) {
		if slot.Path == "node/card1/title" {
			t.Fatalf("绑定属性不应生成组件槽位：%+v", slot)
		}
	}
}

// 实体源文改动只标记 stale：已审译文仍输出，缺值才回退绑定解析值。
func TestL10nBindingKeepsApprovedWhenEntitySourceChanged(t *testing.T) {
	stale := publish.L10nRow{
		EntityType: l10n.EntityProduct, EntityID: "prod-99", SlotPath: "name",
		Lang: "en-US", FieldKind: "plain", Text: "Approved keyboard", SourceHash: strings.Repeat("b", 64),
	}
	html := compileBindingDoc(t, publish.NewL10nSnapshot([]publish.L10nRow{stale})).HTML
	if !strings.Contains(html, "Approved keyboard") {
		t.Fatalf("stale 的实体译文仍须上线；HTML=%s", html)
	}
	if strings.Contains(html, "极光机械键盘") {
		t.Fatalf("有已审值时不应回退绑定解析值；HTML=%s", html)
	}
}

var _ = context.Background
