package templates

import (
	"bytes"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
)

// renderShell 把磁盘上的壳片段与一段内联调用点拼成一个 Jet 集再渲染：
// 壳只有 block，没有调用点就什么都不输出，所以必须带调用点一起验。
func renderShell(t *testing.T, partialPath, caller string) string {
	t.Helper()
	loader := jet.NewInMemLoader()
	loader.Set("shell.html", layeredTemplateSource(t, partialPath))
	loader.Set("caller.html", caller)
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))
	injectGlobals(set)
	InjectGlobalsForTest(set)

	tmpl, err := set.GetTemplate("caller.html")
	if err != nil {
		t.Fatalf("取模板失败：%v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, groupDRenderScope().VarMap(), map[string]any{}); err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	return buf.String()
}

func assertContainsAll(t *testing.T, name, html string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("%s 缺少 %s\n实际：%s", name, want, html)
		}
	}
}

func TestCardShellRendersStructure(t *testing.T) {
	html := renderShell(t, "admin/partials/card_shell.html", `{{import "shell.html"}}{{yield cardOpen(title="概览", hint="近 7 天")}}<p>内容</p>{{yield cardClose()}}`)
	assertContainsAll(t, "card_shell", html, []string{
		`<section class="card">`,
		`<header class="card-header">`,
		`<h2 class="card-title">概览</h2>`,
		`<p class="form-hint">近 7 天</p>`,
		`<div class="card-body">`,
		`<p>内容</p>`,
		`</section>`,
	})
}

func TestCardShellWithoutTitleSkipsHeader(t *testing.T) {
	html := renderShell(t, "admin/partials/card_shell.html", `{{import "shell.html"}}{{yield cardOpen()}}<p>图表</p>{{yield cardClose()}}`)
	if strings.Contains(html, "card-header") {
		t.Errorf("无标题时不应渲染 header，实际：%s", html)
	}
	if !strings.Contains(html, `<p>图表</p>`) {
		t.Errorf("内容槽丢了，实际：%s", html)
	}
}

func TestTabsShellWiresAriaAndHidden(t *testing.T) {
	caller := `{{import "shell.html"}}{{yield tabsOpen(id="dash-tabs")}}` +
		`{{yield tabListOpen()}}` +
		`{{yield tabButton(panel="panel-a", label="销售", active=true)}}` +
		`{{yield tabButton(panel="panel-b", label="浏览")}}` +
		`{{yield tabListClose()}}` +
		`{{yield tabPanelOpen(panel="panel-a", active=true)}}A{{yield tabPanelClose()}}` +
		`{{yield tabPanelOpen(panel="panel-b")}}B{{yield tabPanelClose()}}` +
		`{{yield tabsClose()}}`
	html := renderShell(t, "admin/partials/tabs_shell.html", caller)
	assertContainsAll(t, "tabs_shell", html, []string{
		`<div class="tabs" data-tabs id="dash-tabs">`,
		`<div class="tab-list" role="tablist">`,
		`id="panel-a-tab" aria-controls="panel-a" aria-selected="true"`,
		`id="panel-b-tab" aria-controls="panel-b" aria-selected="false" tabindex="-1"`,
		`<div class="tab-panel" id="panel-a" role="tabpanel" aria-labelledby="panel-a-tab">`,
	})
	// 非激活面板必须带 hidden：否则两个面板同时显示，切换就成了纯装饰。
	if !strings.Contains(html, `aria-labelledby="panel-b-tab" hidden>`) {
		t.Errorf("非激活面板应带 hidden，实际：%s", html)
	}
}

func TestModalShellMatchesControlContract(t *testing.T) {
	caller := `{{import "shell.html"}}{{yield modalOpen(id="ml-cat", title="新建分类", static=true)}}` +
		`<p>表单</p>{{yield modalFoot()}}<button type="submit">保存</button>{{yield modalClose()}}`
	html := renderShell(t, "admin/partials/modal_shell.html", caller)
	assertContainsAll(t, "modal_shell", html, []string{
		`<dialog class="wb-modal" id="ml-cat" data-modal data-modal-static>`,
		`<div class="wb-modal-inner">`,
		`<header class="wb-modal-head">`,
		`<button type="button" class="wb-modal-x" data-modal-close`,
		`<div class="wb-modal-body">`,
		`<p>表单</p>`,
		`<footer class="wb-modal-foot">`,
		`<button type="submit">保存</button>`,
		`</dialog>`,
	})
	// 关闭按钮必须可被读屏识别：× 本身不是文本。
	if !strings.Contains(html, `aria-label="关闭"`) && !strings.Contains(html, `aria-label="Close"`) {
		t.Errorf("关闭按钮缺少 aria-label，实际：%s", html)
	}
}
