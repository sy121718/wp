package templates

import (
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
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

// 进度条只计数，按钮锁和失败提示由原生请求基座处理。
func TestRequestProgressOwnedBySharedControl(t *testing.T) {
	progress := sourceTextOf(t, "js/ui/request-progress.js")
	request := sourceTextOf(t, "js/ui/request.js")
	admin := sourceTextOf(t, "js/admin.js")
	for _, event := range []string{"wb:request-start", "wb:request-end"} {
		listener := "document.addEventListener('" + event + "'"
		if strings.Count(progress, listener) != 1 || strings.Contains(admin, listener) {
			t.Errorf("%s 应仅由公共进度控件监听一次", event)
		}
		if strings.Count(request, "document.dispatchEvent(new Event('"+event+"'))") != 1 {
			t.Errorf("原生请求应向 document 派发一次 %s，避免发起元素移除导致进度无法收尾", event)
		}
	}
	for _, old := range []string{"htmx:", "WBUI.toast(", "WBUI.busy(", "aria-busy"} {
		if strings.Contains(progress, old) {
			t.Errorf("进度控件不应重复处理请求的忙碌态或失败反馈 %q", old)
		}
	}
}

func TestRequestProgressLoadedFromSharedEntry(t *testing.T) {
	entry := layeredTemplateSource(t, "partials/ui_scripts.html")
	if !strings.Contains(string(entry), "/static/js/ui/admin-ui.bundle.min.js") {
		t.Fatal("公共入口必须加载合并后的 admin-ui.bundle.min.js")
	}
	bundle, err := AssetFile("js/ui/admin-ui.bundle.min.js")
	if err != nil {
		t.Fatalf("读取 admin-ui bundle 失败: %v", err)
	}
	for _, event := range []string{"wb:request-start", "wb:request-end"} {
		if !strings.Contains(string(bundle), `addEventListener("`+event+`"`) {
			t.Errorf("admin-ui bundle 缺少公共进度监听 %q", event)
		}
	}
	if strings.Contains(string(bundle), "htmx:") {
		t.Fatal("admin-ui bundle 仍依赖旧传输事件")
	}
}
