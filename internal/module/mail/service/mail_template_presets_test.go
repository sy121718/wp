package mailservice

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	json "go_wp/pkg/jsonx"
)

func loadMailLangKeys(t *testing.T, locale string) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "public", "lang", locale, "mail.json"))
	if err != nil {
		t.Fatalf("读取 %s/mail.json 失败: %v", locale, err)
	}
	var payload struct {
		Entries []struct {
			Key string `json:"key"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("解析 %s/mail.json 失败: %v", locale, err)
	}
	keys := make(map[string]bool, len(payload.Entries))
	for _, it := range payload.Entries {
		keys[it.Key] = true
	}
	return keys
}

// TestTemplatePresetsCompile 校验 20 套内置预设都能编译成 HTML 与纯文本，key 唯一，且双语词库齐全。
func TestTemplatePresetsCompile(t *testing.T) {
	presets, err := templatePresets()
	if err != nil {
		t.Fatal(err)
	}
	if len(presets) != 20 {
		t.Fatalf("应有 20 套预设，实际 %d", len(presets))
	}
	zhKeys := loadMailLangKeys(t, "zh-CN")
	enKeys := loadMailLangKeys(t, "en-US")
	seen := map[string]bool{}
	for _, p := range presets {
		if seen[p.Key] {
			t.Fatalf("预设 key 重复: %s", p.Key)
		}
		seen[p.Key] = true
		if !zhKeys[p.NameKey] {
			t.Fatalf("预设 %s 缺少 zh-CN 词条 %s", p.Key, p.NameKey)
		}
		if !enKeys[p.NameKey] {
			t.Fatalf("预设 %s 缺少 en-US 词条 %s", p.Key, p.NameKey)
		}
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
	if len(items) != 20 {
		t.Fatalf("应返回 20 项，实际 %d", len(items))
	}
	for _, it := range items {
		if len(it.BodyJSON) == 0 {
			t.Fatalf("预设 %s 缺 body_json", it.Key)
		}
	}
}
