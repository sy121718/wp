package templates

import (
	"os"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
)

func TestUI021WorkbenchFocusModeContract(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	data := map[string]any{
		"title": "页面管理", "pageId": "page-1", "isBlock": false, "isTemplate": false,
		"document": "{}", "meta": "{}", "schemas": "{}", "jsVer": "test",

		"t": TranslateFunc("zh-CN"), "lang": "zh-CN",
	}
	html, err := render(t, set, "workbench/layout", data)
	if err != nil {
		t.Fatalf("工作台布局渲染失败: %v", err)
	}
	for _, want := range []string{`id="wb-sidebar-restore"`, `id="wb-library-close"`, "收起面板并预览", `id="wb-canvas"`, `id="wb-panel-library"`} {
		if !strings.Contains(html, want) {
			t.Errorf("工作台渲染缺少 %q", want)
		}
	}
	js := sourceTextOf(t, "js/editor/methods/shortcuts.js")
	for _, want := range []string{"toggleImmersive()", "this.setPreviewMode(!this.immersive)", "case 'p': this.toggleImmersive()"} {
		if !strings.Contains(js, want) {
			t.Errorf("工作台聚焦模式脚本缺少 %q", want)
		}
	}
	workspace := sourceTextOf(t, "js/editor/methods/workspace.js")
	for _, want := range []string{"is-immersive", "wb-sidebar-restore", "wb-editor-state", "preview: this.immersive"} {
		if !strings.Contains(workspace, want) {
			t.Errorf("预览与恢复面板缺少 %q", want)
		}
	}

}

func TestUI022AdminLoginResponsiveContract(t *testing.T) {
	html, err := readTemplateAsset("admin/login.html")
	if err != nil {
		t.Fatal(err)
	}
	css, err := AssetFile("css/theme.css")
	if err != nil {
		t.Fatal(err)
	}
	themeCSS := string(css)
	for _, want := range []string{"width: min(100%, 416px)", "padding: 16px", "box-sizing: border-box", "max-height: calc(100vh - 32px)", "max-width: 42%"} {
		if !strings.Contains(themeCSS, want) {
			t.Errorf("登录页样式契约（theme.css）缺少 %q", want)
		}
	}
	for _, want := range []string{`role="alert"`, `aria-live="polite"`, "/static/js/ui/login.js",

		"/static/css/ui.min.css", "form-input", "login-input"} {
		if !strings.Contains(html, want) {
			t.Errorf("登录页契约缺少 %q", want)
		}
	}
}

func readTemplateAsset(path string) (string, error) {
	if strings.HasPrefix(path, "static/") {
		data, err := AssetFile(strings.TrimPrefix(path, "static/"))
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
