package builder

import (
	"testing"

	"go_wp/pkg/builder/core"
)

func TestTranslatableFieldsDeclared(t *testing.T) {
	want := map[string][]string{
		"core.button":    {"text"},
		"core.heading":   {"text", "subtitle"},
		"core.image":     {"alt", "title", "caption"},
		"core.card":      {"title", "text", "label"},
		"core.table":     {"caption", "headers", "rows"},
		"core.form":      {"submitLabel", "label", "placeholder", "options"},
		"core.faq":       {"question", "answer"},
		"core.list":      {"text"},
		"core.tabs":      {"label"},
		"core.accordion": {"title"},
		"core.infobox":   {"title", "text"},
		"core.counter":   {"prefix", "suffix", "label"},
	}
	for typeName, fields := range want {
		got := core.TranslatableFields(typeName)
		for _, f := range fields {
			if !got[f] {
				t.Fatalf("组件 %s 的白名单缺少字段 %q（实际 %v）", typeName, f, got)
			}
		}
	}

	for _, bad := range []string{"value", "link", "color", "src", "width", "variant", "action"} {
		for _, typeName := range core.Types() {
			if core.TranslatableFields(typeName)[bad] {
				t.Fatalf("组件 %s 不应把字段 %q 纳入翻译白名单", typeName, bad)
			}
		}
	}

	if err := core.ValidateTranslatable(&struct{ Text string }{}, []string{"txet"}); err == nil {
		t.Fatal("拼错的白名单字段名应校验失败")
	}
	if err := core.ValidateTranslatable(&struct {
		Text string `json:"text"`
	}{}, []string{"text"}); err != nil {
		t.Fatalf("合法白名单不应报错: %v", err)
	}
	if err := core.ValidateTranslatable(nil, []string{"a.b"}); err == nil {
		t.Fatal("含点号的字段名应校验失败")
	}
}
