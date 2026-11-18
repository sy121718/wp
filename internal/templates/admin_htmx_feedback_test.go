package templates

import (
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"
)

func adminShellData() map[string]any {
	return map[string]any{
		"title": "仪表盘", "lang": "zh-CN", "langs": LanguageOptions("zh-CN"),
		"csrf_token": "tok", "HasSubnav": true, "SidebarPinned": true,
		"t": TranslateFunc("zh-CN"),
	}
}

func newAdminTestSet() *jet.Set {
	set := jet.NewSet(testTemplateLoader(), jet.WithTemplateNameExtensions([]string{"", ".html"}))
	injectGlobals(set)
	return set
}

func TestAdminHtmxProgressIndicatorInShell(t *testing.T) {
	out, err := render(t, newAdminTestSet(), "admin/dashboard", adminShellData())
	if err != nil {
		t.Fatalf("渲染后台外壳失败: %v", err)
	}
	for _, want := range []string{
		"data-hx-progress",
		"hx-progress",
		"data-msg-error",
		"data-msg-network",
		"data-msg-timeout",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("后台外壳缺少 %q —— 统一 loading 指示或失败提示的载体不在页面上", want)
		}
	}
	if strings.Contains(out, "@keyframes hx-progress-slide") {
		t.Error("后台外壳仍内联进度条样式：外观属主已迁到公共 ui.css，两套样式会漂移")
	}
}

// 工作台外壳必须补同形进度节点：与后台共用一条 [data-hx-progress] 和同一个公共控件，
// 而不是第二套进度实现。
func TestWorkbenchHtmxProgressIndicatorInShell(t *testing.T) {
	html, err := render(t, newAdminTestSet(), "workbench/layout", map[string]any{
		"title": "控件检查", "csrf_token": "test", "jsVer": "test",
		"isBlock": false, "isTemplate": false, "previewQS": "",
		"pageId": "test-page", "document": `{}`, "meta": `{}`, "schemas": `{}`,
	})
	if err != nil {
		t.Fatalf("渲染工作台外壳失败: %v", err)
	}
	for _, want := range []string{
		`class="hx-progress"`,
		"data-hx-progress",
		"data-msg-error",
		"data-msg-network",
		"data-msg-timeout",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("工作台外壳缺少 %q —— 跨壳进度条必须与后台同形同源", want)
		}
	}
	if strings.Contains(html, "@keyframes hx-progress-slide") {
		t.Error("工作台外壳内联了进度条样式：外观属主是公共 ui.css，不能另起一套")
	}
}

// 进度与请求生命周期反馈的唯一属主是公共控件 ui/htmx-progress.js；admin.js 不再保留
// 第二套监听（两套会各计一次数，进度条与 toast 都会翻倍）。
func TestHtmxProgressOwnedBySharedControl(t *testing.T) {
	src, err := StaticJS("ui/htmx-progress.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{
		"htmx:before:request", "htmx:finally:request",
		"htmx:response:error", "htmx:error",
	} {
		if !strings.Contains(src, "document.addEventListener('"+ev+"'") {
			t.Errorf("htmx-progress.js 未在 document 上注册 %s —— 覆盖不到触发节点移除后的请求", ev)
		}
	}
	if !strings.Contains(src, "WBUI.writeBase") || !strings.Contains(src, "owns(") {
		t.Error("htmx-progress.js 未查询 write-base 的认领表：认领请求的 aria-busy 会被重复设置")
	}
	if !strings.Contains(src, "WBUI.toast(") || !strings.Contains(src, "type: 'error'") {
		t.Error("htmx-progress.js 的失败路径没有走到 error toast（失败会静默）")
	}
	if !strings.Contains(src, "reported") || !strings.Contains(src, "WeakSet") {
		t.Error("htmx-progress.js 缺少同一请求的错误去重（response:error 与 error 会各弹一次）")
	}

	admin, err := AssetFile("js/admin.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, retired := range []string{"initHtmxFeedback", "htmx:finally:request", "htmx:before:request"} {
		if strings.Contains(string(admin), retired) {
			t.Errorf("admin.js 仍保留第二套 HTMX 生命周期逻辑 %q —— 进度与反馈只有一个属主", retired)
		}
	}
}

func TestHtmxRuntimeDispatchesEventNamesWeListenFor(t *testing.T) {
	src, err := AssetFile("js/ui/htmx.min.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(src)
	for _, ev := range []string{

		"htmx:before:request", "htmx:finally:request",
		"htmx:response:error", "htmx:error",
	} {
		if !strings.Contains(js, ev) {
			t.Errorf("htmx 运行时里没有 %s —— htmx-progress.js 的监听永远不会触发", ev)
		}
	}
}

// 公共入口必须加载该控件，且排在 busy / toast 之后（它复用两者）、index.js 之前。
func TestHtmxProgressLoadedFromSharedEntry(t *testing.T) {
	entry := layeredTemplateSource(t, "partials/ui_scripts.html")
	pos := func(name string) int { return strings.Index(entry, "/static/js/ui/"+name) }
	for _, name := range []string{"busy.js", "toast.js"} {
		if pos("htmx-progress.js") < pos(name) {
			t.Errorf("htmx-progress.js 必须排在 %s 之后（它复用该控件的收尾/提示）", name)
		}
	}
	if pos("htmx-progress.js") > pos("index.js") || pos("index.js") < 0 {
		t.Error("htmx-progress.js 必须排在统一扫描入口 index.js 之前")
	}
}
