package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/public/lang"
)

// 浏览器直接使用完整编辑器页面，让权限、数据岛、资源入口与正式模板一致。
func TestAIBlockAssistantPermissions(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	set := newAdminTitleSet(t)
	for _, code := range []string{"zh-CN", "en-US"} {
		for _, allow := range []bool{false, true} {
			data := map[string]any{
				"lang": code, "csrf_token": "block-test", "jsVer": "test", "isBlock": false, "pageId": "page-A",
				"document": `{"settings":{},"root":[{"id":"title","type":"core.heading","props":{"text":"新品","advanced":{"fontSize":{"desktop":"28px","mobile":"16px"}}}},{"id":"cta","type":"core.button","props":{"text":"详情","value":"never-send"}}]}`,
				"meta":     `{"projectId":"project-A","pageId":"page-A","lang":"zh-CN","version":1}`, "schemas": "{}",
				"canAccess": func(path string, method ...string) bool {
					return allow && path == "/api/ai/chat" && len(method) == 1 && method[0] == "POST"
				},
				"t": func(key, fallback string) string {
					if entry, ok := seed.Lookup(code, key); ok {
						return entry.Value
					}
					if strings.HasPrefix(key, "wbBlock") || key == "wbAskAI" {
						t.Errorf("%s 缺少词条 %s", code, key)
					}
					return fallback
				},
			}
			out, err := render(t, set, "workbench/layout", data)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, `id="wb-block-ask"`) != allow || strings.Contains(out, `data-stream="/admin/ai/ask/stream"`) != allow {
				t.Fatalf("%s 权限分支不符，允许访问 %t", code, allow)
			}
			if !allow {
				continue
			}
			if word, _ := seed.Lookup(code, "wbBlockSuggest"); !strings.Contains(out, word.Value) {
				t.Errorf("%s 未渲染生成建议按钮", code)
			}
			_, approval, ok := strings.Cut(out, "<footer data-approval")
			approval, _, _ = strings.Cut(approval, "</footer>")
			if warning, found := seed.Lookup(code, "wbBlockSave"); !ok || !found || !strings.Contains(approval, warning.Value) {
				t.Errorf("%s 应用按钮旁缺少核对提醒", code)
			}
			if dir := os.Getenv("GOWP_BLOCK_ASSISTANT_FIXTURE"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, code+".html"), []byte(out), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
