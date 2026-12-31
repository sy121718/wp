package builder

import (
	"strings"
	"sync"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/publish"
)

// 段选择和资源登记测试比对原始源码，发布压缩由下方整页用例覆盖。
func uiCSSFor(css string, scan htmlScan) (string, error) {
	return selectUIStyles(css, scan, false)
}

func uiAssetsForScan(scan htmlScan, css string, sources map[string]string, previewReadOnly bool) (string, string, error) {
	return documentUIAssets(scan, css, sources, previewReadOnly, false)
}

func TestPublishedUIStylesKeepScopeAndPreview(t *testing.T) {
	page := &CompiledPage{
		HTML:    `<select data-ui-select></select><button class="btn btn-primary">提交</button>`,
		UIStyle: fullUICSS(t), UISources: realUISources(t),
		CSS:          "/* 作者样式 */ .page { color: var(--ink); }",
		ThemeVarsCSS: ":root { --ink: #223344; }",
	}
	render := func() string {
		t.Helper()
		html, err := RenderDocumentWithRuntime(page, func(script string) (string, error) {
			return publish.RuntimeScriptURL(script), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return html
	}
	const marker = "/* ui.css —"
	page.PreviewReadOnly = true
	preview := render()
	page.PreviewReadOnly = false
	published := render()
	if !strings.Contains(preview, marker) || strings.Contains(published, marker) {
		t.Fatal("公共控件源码注释只应保留在预览中")
	}
	if published != render() || !strings.Contains(renderOrFatal(t, page), marker) {
		t.Fatal("同一产物重复发布结果不同或内联预览误用了已压缩段")
	}
	for _, part := range []string{page.HTML, page.CSS, page.ThemeVarsCSS, "@layer sky-base.controls", ".btn-primary", ".wbs-trigger", "--ui-sp-sm:", "[hidden]{display:none!important}"} {
		if !strings.Contains(published, part) {
			t.Errorf("发布缺少 %q", part)
		}
	}
	if strings.Contains(published, ".data-table") || strings.Contains(published, ".lang-select") {
		t.Fatal("无关样式进入产物")
	}
	page.UIStyle = "/* 第三方 */ .btn { display: flex; }"
	if !strings.Contains(render(), page.UIStyle) {
		t.Fatal("未分段来源不应改写")
	}
}

func TestPublishedUIStylesSeparateSources(t *testing.T) {
	src := fullUICSS(t)
	page := &CompiledPage{HTML: `<button class="btn"></button>`, UIStyle: src}
	render := func(page *CompiledPage) (string, error) {
		return RenderDocumentWithRuntime(page, func(string) (string, error) { return "/runtime.js", nil })
	}
	var wg sync.WaitGroup
	for _, name := range []string{"ink-one", "ink-two", "ink-one", "ink-two"} {
		wg.Go(func() {
			p := *page
			p.UIStyle = ":root { --" + name + ": 1; }\n" + src
			doc, err := render(&p)
			if err != nil || !strings.Contains(doc, "--"+name+":") || strings.Count(doc, "--ink-") != 1 {
				t.Errorf("公共源 %s 串用，错误 %v", name, err)
			}
		})
	}
	wg.Wait()
	// 等长修改也必须按自定义源处理，不能误复用基座的段索引。
	page.UIStyle = strings.Replace(src, ".btn-primary", ".btn-changed", 1)
	if doc, err := render(page); err != nil || page.UIStyle == src || !strings.Contains(doc, page.UIStyle) {
		t.Fatalf("等长自定义源没有完整保留: %v", err)
	}
}

// 同一份真实表单文档反复发布，包含脚本装配及 URL 计算，不计文件落盘。
func BenchmarkPublishedUIForm(b *testing.B) {
	page := &CompiledPage{
		HTML:    `<form data-write><input class="form-input"><select data-ui-select></select><button class="btn btn-primary">提交</button></form>`,
		UIStyle: templates.UICSS(), UISources: realUISources(b),
	}
	render := func() string {
		doc, err := RenderDocumentWithRuntime(page, func(script string) (string, error) { return publish.RuntimeScriptURL(script), nil })
		if err != nil {
			b.Fatal(err)
		}
		return doc
	}
	html := render()
	if !strings.Contains(html, ".wbs-trigger") || !strings.Contains(html, ".btn-primary") {
		b.Fatal("未引入控件样式")
	}
	gz, err := publish.GzipDeterministic([]byte(html))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		render()
	}
	b.ReportMetric(float64(len(html)), "html-B")
	b.ReportMetric(float64(len(gz)), "gzip-B")
}
