package mailservice

import (
	"context"
	"testing"
)

// TestTemplatePresetsCompile 校验 8 套内置预设都能编译成 HTML，且 key 唯一。
func TestTemplatePresetsCompile(t *testing.T) {
	presets, err := templatePresets()
	if err != nil {
		t.Fatal(err)
	}
	if len(presets) != 8 {
		t.Fatalf("应有 8 套预设，实际 %d", len(presets))
	}
	seen := map[string]bool{}
	for _, p := range presets {
		if seen[p.Key] {
			t.Fatalf("预设 key 重复: %s", p.Key)
		}
		seen[p.Key] = true
		html, text, err := CompileTemplate(testRenderer, p.Body)
		if err != nil {
			t.Fatalf("预设 %s 编译失败: %v", p.Key, err)
		}
		if html == "" || text == "" {
			t.Fatalf("预设 %s 编译产物为空", p.Key)
		}
	}
}

func TestListTemplatePresets(t *testing.T) {
	s := NewService(nil, "", testRenderer)
	items, err := s.ListTemplatePresets(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 8 {
		t.Fatalf("应返回 8 项，实际 %d", len(items))
	}
	for _, it := range items {
		if len(it.BodyJSON) == 0 {
			t.Fatalf("预设 %s 缺 body_json", it.Key)
		}
	}
}
