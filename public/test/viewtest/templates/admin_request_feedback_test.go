package templates

import (
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"strings"
	"testing"
)

func adminShellData() map[string]any {
	return map[string]any{
		"title": "仪表盘", "lang": "zh-CN", "langs": LanguageOptions("zh-CN"),
		"csrf_token": "tok", "HasSubnav": true, "SidebarPinned": true,
		"t": TranslateFunc("zh-CN"),
	}
}

func newAdminTestSet() *jet.Set {
	set := jet.NewSet(testTemplateLoader(), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	return set
}

func TestAdminRequestProgressIndicatorInShell(t *testing.T) {
	out, err := render(t, newAdminTestSet(), "admin/dashboard", adminShellData())
	if err != nil {
		t.Fatalf("渲染后台外壳失败: %v", err)
	}
	for _, want := range []string{
		"data-request-progress",
		"request-progress",
		"data-msg-error",
		"data-msg-network",
		"data-msg-timeout",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("后台外壳缺少 %q —— 统一 loading 指示或失败提示的载体不在页面上", want)
		}
	}
	if strings.Contains(out, "@keyframes request-progress-slide") {
		t.Error("后台外壳仍内联进度条样式：外观属主已迁到公共 ui.css，两套样式会漂移")
	}
}

// 工作台外壳必须补同形进度节点：与后台共用一条 [data-request-progress] 和同一个公共控件，
// 而不是第二套进度实现。
func TestWorkbenchRequestProgressIndicatorInShell(t *testing.T) {
	html, err := render(t, newAdminTestSet(), "workbench/layout", map[string]any{
		"title": "控件检查", "csrf_token": "test", "jsVer": "test",
		"isBlock": false, "isTemplate": false, "previewQS": "",
		"pageId": "test-page", "document": `{}`, "meta": `{}`, "schemas": `{}`,
	})
	if err != nil {
		t.Fatalf("渲染工作台外壳失败: %v", err)
	}
	for _, want := range []string{
		`class="request-progress"`,
		"data-request-progress",
		"data-msg-error",
		"data-msg-network",
		"data-msg-timeout",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("工作台外壳缺少 %q —— 跨壳进度条必须与后台同形同源", want)
		}
	}
	if strings.Contains(html, "@keyframes request-progress-slide") {
		t.Error("工作台外壳内联了进度条样式：外观属主是公共 ui.css，不能另起一套")
	}
}
