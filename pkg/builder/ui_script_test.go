package builder

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"go_wp/internal/templates"
)

func uiAssetsFor(attrs htmlFeatures, css string, sources map[string]string) (string, string, error) {
	return uiAssetsForScan(htmlScan{attrs: attrs}, css, sources, false)
}

func uiSrcForTest() map[string]string {
	return map[string]string{
		"primitives.js":   "/* primitives */",
		"_util.js":        "/* util */ window.WBUI=window.WBUI||{};",
		"site-loop.js":    "/* site-loop */",
		"site-catalog.js": "/* site-catalog */",
		"site-preview.js": "/* site-preview */",
		"site-actions.js": "/* site-actions */",
		"site-data.js":    "/* site-data */",
		"site-product.js": "/* site-product */",
		"site-variant.js": "/* site-variant */",
		"site-user.js":    "/* site-user */",
		"requires_js.js":  "/* requires_js */",
		"request.js":      "/* request */",
		"native-form.js":  "/* native-form */",
		"select.js":       "/* select */ WBUI.register(function(){});",
		"modal.js":        "/* modal */ WBUI.register(function(){});",
		"drawer.js":       "/* drawer */ WBUI.register(function(){});",
		"index.js":        "/* index */ WBUI.scan(document);",
	}
}

func TestUIScriptSkippedWithoutFeature(t *testing.T) {
	got := uiScriptForTest(t, `<section><h1>纯内容</h1></section>`, uiSrcForTest())
	if got != "" {
		t.Errorf("没有 data-ui-* 特征时不该注入控件，got %q", got)
	}
}

func TestUIScriptInjectsSelectWithBase(t *testing.T) {
	got := uiScriptForTest(t, `<select data-ui-select name="city"></select>`, uiSrcForTest())
	for _, want := range []string{"/* util */", "/* select */", "/* index */"} {
		if !strings.Contains(got, want) {
			t.Errorf("拼装结果缺少 %q\n%s", want, got)
		}
	}

	if strings.Contains(got, "<script") || strings.Contains(got, "</script>") {
		t.Errorf("拼装结果不应包含 script 标签（外层模板已提供）:\n%s", got)
	}

	if strings.Index(got, "/* util */") > strings.Index(got, "/* select */") {
		t.Errorf("基座助手应在控件之前")
	}
	if strings.Index(got, "/* index */") < strings.Index(got, "/* select */") {
		t.Errorf("入口应在控件之后")
	}
}

func TestUIScriptInjectsModalOnTrigger(t *testing.T) {
	for _, html := range []string{
		`<button data-modal-open="f1">打开</button>`,
		`<dialog id="f1" data-modal><button type="button" data-modal-close>×</button></dialog>`,
	} {
		got := uiScriptForTest(t, html, uiSrcForTest())
		if !strings.Contains(got, "/* modal */") {
			t.Errorf("命中弹窗特征时应注入 modal.js；输入 %s；结果 %s", html, got)
		}
	}
}

func TestUIStyleFromClassOnly(t *testing.T) {
	css, script, err := uiAssetsForScan(collectHTMLScan(`<button class="btn btn-primary">提交</button>`), "/* css */", uiSrcForTest(), false)
	if err != nil {
		t.Fatal(err)
	}
	if css != "/* css */" {
		t.Errorf("基座 class 应注入 ui.css，got css=%q", css)
	}
	if script != "" {
		t.Errorf("仅 class 不应注入控件脚本，got %q", script)
	}
}

func TestUIStyleClassWithoutSources(t *testing.T) {
	css, script, err := uiAssetsForScan(collectHTMLScan(`<input class="form-input" />`), "/* css */", nil, false)
	if err != nil || css != "/* css */" || script != "" {
		t.Fatalf("css=%q script=%q err=%v", css, script, err)
	}
}

func TestUIStyleFollowsControls(t *testing.T) {
	for _, tt := range []struct{ html, want string }{
		{`<button data-modal-open="f1">打开</button>`, "/* css */"},
		{`<h1>纯内容</h1>`, ""},
	} {
		css, _, err := uiAssetsFor(collectHTMLFeatures(tt.html), "/* css */", uiSrcForTest())
		if err != nil || css != tt.want {
			t.Fatalf("样式 = %q, err = %v", css, err)
		}
	}
}

func TestUIScriptIgnoresSelfReference(t *testing.T) {
	html := `<h1>纯内容</h1><script>var s = "data-ui-select";</script>`
	if got := uiScriptForTest(t, html, uiSrcForTest()); got != "" {
		t.Errorf("script 块内的字样不应触发注入，got %q", got)
	}
}

func uiScriptForTest(t *testing.T, content string, sources map[string]string) string {
	t.Helper()
	_, script, err := uiAssetsFor(collectHTMLFeatures(content), "/* css */", sources)
	if err != nil {
		t.Fatal(err)
	}
	return script
}

func TestUIAssetVariantScriptOnlyWhenMarked(t *testing.T) {
	_, script, err := uiAssetsFor(collectHTMLFeatures(`<div class="sky-c-price"><span data-sky-variant-field="price">¥1</span></div>`), "", uiSrcForTest())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, "/* site-variant */") {
		t.Fatalf("通用组件带规格联动标记时应注入 site-variant.js，实际:\n%s", script)
	}
	_, plain, err := uiAssetsFor(collectHTMLFeatures(`<div class="sky-c-price"><span>¥1</span></div>`), "", uiSrcForTest())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain, "/* site-variant */") {
		t.Fatalf("没有联动标记时不应注入 site-variant.js，实际:\n%s", plain)
	}
}

func TestUIAssetRegistryAndSelection(t *testing.T) {
	want := []string{
		"_util.js", "primitives.js", "site-pointer.js", "site-preview.js", "site-actions.js", "site-data.js", "site-loop.js", "site-catalog.js",
		"site-product.js", "site-variant.js", "request.js", "read.js", "native-form.js", "site-business.js", "site-recent.js", "site-saved.js", "site-user.js", "site-gift-payment.js", "site-commerce.js", "site-order-tools.js", "site-orders.js",
		"requires_js.js", "spring.js", "scrub.js", "vernier.js", "segmented.js", "reset_dot.js", "swipe_check.js",
		"guarded_switch.js", "count_ring.js", "inline_edit.js", "split_button.js", "push_range.js", "aspect_lock.js",
		"priority_toolbar.js", "token_search.js", "privacy_mask.js", "micro_charts.js", "select.js", "showif.js",
		"modal.js", "drawer.js", "confirm.js", "colorfield.js", "iconfield.js", "themetoggle.js", "index.js",
	}
	got := UIAssetFiles()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("资源清单 = %v", got)
	}
	got[0] = "mutated"
	if !reflect.DeepEqual(UIAssetFiles(), want) {
		t.Fatal("调用方改变了资源注册表")
	}
	_, script, err := uiAssetsFor(collectHTMLFeatures(`<dialog data-modal></dialog><SELECT DATA-UI-SELECT></SELECT><select data-ui-select></select>`), "/* css */", uiSrcForTest())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(script, "/* select */") != 1 || strings.Count(script, "/* modal */") != 1 || strings.Index(script, "/* select */") > strings.Index(script, "/* modal */") {
		t.Fatal("控件必须去重且按注册顺序输出")
	}

	sources := uiSrcForTest()
	delete(sources, "modal.js")
	_, script, err = uiAssetsFor(collectHTMLFeatures(`<select data-ui-select></select>`), "/* css */", sources)
	if err != nil || strings.Contains(script, "/* modal */") {
		t.Fatalf("不应要求无关控件：%v", err)
	}
}

func TestUIAssetsExplicitNoScriptMode(t *testing.T) {
	css, script, err := uiAssetsFor(collectHTMLFeatures(`<select data-ui-select></select>`), "/* css */", nil)
	if err != nil || script != "" || css != "/* css */" {
		t.Fatalf("无脚本模式失效：css=%q js=%q err=%v", css, script, err)
	}
	_, _, err = uiAssetsFor(collectHTMLFeatures(`<select data-ui-select></select>`), "/* css */", map[string]string{})
	if err == nil {
		t.Fatal("已启用增强却缺全部资源时必须报错")
	}
	css, script, err = uiAssetsFor(collectHTMLFeatures(`<p>内容</p>`), "", map[string]string{})
	if err != nil || css != "" || script != "" {
		t.Fatal("纯内容页不应依赖控件资源")
	}
}

func TestRetiredHXAttributesDoNotLoadScripts(t *testing.T) {
	for _, html := range []string{
		`<div hx-get="/_fragments/ordersList" hx-trigger="load"></div>`,
		`<button HX-POST="/_fragments/returnRequest">加购</button>`,
		`<form hx-swap="outerHTML"><input name="q"></form>`,
		`<section><h1>纯内容</h1></section>`,
		`<div data-hx-get="/x"></div>`,
		`<script>var s = 'hx-get';</script>`,
		`<p title="hx-get">示例</p>`,
	} {
		if got := uiScriptForTest(t, html, uiSrcForTest()); got != "" {
			t.Errorf("无原生行为声明时不该引入脚本；输入 %s；结果 %q", html, got)
		}
	}
}

func TestNativeWriteDoesNotDragControlBase(t *testing.T) {
	got := uiScriptForTest(t, `<form data-write></form>`, uiSrcForTest())
	for _, unwanted := range []string{"/* util */", "/* index */", "/* select */"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("纯写入页面不该注入 %q\n%s", unwanted, got)
		}
	}

	mixed := uiScriptForTest(t, `<form data-write></form><select data-ui-select></select>`, uiSrcForTest())
	for _, want := range []string{"/* util */", "/* native-form */", "/* select */", "/* index */"} {
		if !strings.Contains(mixed, want) {
			t.Fatalf("混用页面缺少 %q\n%s", want, mixed)
		}
	}
	if strings.Index(mixed, "/* native-form */") > strings.Index(mixed, "/* index */") {
		t.Error("原生写表单应在控件扫描入口之前就位")
	}
}

func TestNativeWriteOnlyPageNeedsNoUIStyle(t *testing.T) {
	css, script, err := uiAssetsFor(collectHTMLFeatures(`<form data-write></form>`), "", uiSrcForTest())
	if err != nil {
		t.Fatalf("原生写表单页面不该因缺少控件样式而失败：%v", err)
	}
	if css != "" || !strings.Contains(script, "/* native-form */") {
		t.Fatalf("css=%q script=%q", css, script)
	}

	if _, _, err := uiAssetsFor(collectHTMLFeatures(`<select data-ui-select></select>`), "", uiSrcForTest()); err == nil {
		t.Fatal("控件页面缺 ui.css 必须报错")
	}
}

func TestRenderDocumentRejectsIncompleteUIAssets(t *testing.T) {
	for _, missing := range []string{"_util.js", "primitives.js", "select.js", "modal.js", "index.js", "ui.css"} {
		t.Run(missing, func(t *testing.T) {
			sources, css := uiSrcForTest(), "/* ui css */"
			if missing == "ui.css" {
				css = ""
			} else {
				delete(sources, missing)
			}
			out, err := RenderDocument(&CompiledPage{HTML: `<select data-ui-select></select><dialog data-modal></dialog>`, UISources: sources, UIStyle: css})
			if err == nil || !strings.Contains(err.Error(), missing) || out != "" {
				t.Fatalf("缺失 %s 应阻断文档产出并给出资源名，got html=%q err=%v", missing, out, err)
			}
		})
	}
}

func TestUIAssetsRejectBlankSource(t *testing.T) {
	sources := uiSrcForTest()
	sources["select.js"] = " \n\t"
	_, _, err := uiAssetsFor(collectHTMLFeatures(`<select data-ui-select></select>`), "/* css */", sources)
	if err == nil || !strings.Contains(err.Error(), "select.js") {
		t.Fatalf("空白源码必须视作缺失：%v", err)
	}
}

func TestRenderDocumentUIUsesAttributesOnly(t *testing.T) {
	for _, content := range []string{
		`<p>data-ui-select / data-modal 示例</p>`,
		`<!-- <select data-ui-select></select> -->`,
		`<script>var sample = '<dialog data-modal></dialog>';</script>`,
		`<div title="data-modal" data-modal-example=""></div>`,
		`<style>.example::before { content: 'data-ui-select' }</style>`,
	} {
		out, err := RenderDocument(&CompiledPage{HTML: content, UISources: uiSrcForTest(), UIStyle: "/* ui css */"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "/* util */") || strings.Contains(out, "/* ui css */") {
			t.Errorf("正文、脚本、样式、注释或属性值不应触发控件注入：%s", content)
		}
	}
}

// TestLocalOverlayAssetsWithoutWrites 防止纯客户端浮层在初始化前因写入扩展缺少依赖而中断。
func TestLocalOverlayAssetsWithoutWrites(t *testing.T) {
	for _, attr := range []string{"data-modal", "data-drawer"} {
		script := uiScriptForTest(t, `<dialog `+attr+`></dialog>`, uiSrcForTest())
		if script == "" || strings.Contains(script, "/* native-form */") || strings.Contains(script, "/* request */") {
			t.Errorf("%s 应保留浮层脚本且不引入写入链路：%s", attr, script)
		}
	}
}

func TestWriteAssetsRequireBaseAndNativeFormsInOrder(t *testing.T) {
	content := `<form data-write method="post" action="/products/create" data-write-target="#result" data-write-swap="innerHTML"></form>`
	script := uiScriptForTest(t, content, uiSrcForTest())
	previous := -1
	for _, marker := range []string{"/* request */", "/* native-form */"} {
		position := strings.Index(script, marker)
		if position <= previous || strings.Count(script, marker) != 1 {
			t.Fatalf("写依赖必须唯一且顺序正确：%s", marker)
		}
		previous = position
	}
	for _, missing := range []string{"request.js", "native-form.js"} {
		sources := uiSrcForTest()
		delete(sources, missing)
		_, _, err := uiAssetsFor(collectHTMLFeatures(content), "", sources)
		if err == nil || !strings.Contains(err.Error(), missing) {
			t.Fatalf("缺少写依赖 %s 应阻止构建：%v", missing, err)
		}
	}
}

func TestSiteUserScriptOnlyInAccountArtifact(t *testing.T) {
	set, sources := frontendComponentSet(t), realUISources(t)
	for _, tc := range []struct {
		name, nodes string
		account     bool
	}{
		{"账号组件", `[{"id":"auth","type":"core.userForms","props":{"mode":"login"}}]`, true},
		{"普通访客表单", `[{"id":"contact","type":"core.form","props":{"fields":[{"name":"email","label":"邮箱","type":"email"}]}}]`, false},
		{"普通正文", `[{"id":"headline","type":"core.heading","props":{"text":"data-user-form 是示例文字"}}]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compiled, err := Compile(frontendPage(t, tc.nodes), WithComponentSet(set), WithCompileMode(CompileModePublish), WithUIStyle(templates.UICSS()), WithUISources(sources))
			if err != nil {
				t.Fatal(err)
			}
			out, err := RenderDocument(compiled)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.account {
				if strings.Contains(out, sources["site-user.js"]) {
					t.Fatal("无账号组件的页面不应包含账号脚本")
				}
				return
			}
			previous := -1
			for _, file := range []string{"site-data.js", "request.js", "native-form.js", "site-user.js"} {
				position := strings.Index(out, sources[file])
				if position <= previous || strings.Count(out, sources[file]) != 1 {
					t.Fatalf("账号产物依赖缺失、重复或顺序错误：%s", file)
				}
				previous = position
			}
		})
	}
}

func TestSiteUserPreviewIncludesControlLifecycle(t *testing.T) {
	set, sources := frontendComponentSet(t), realUISources(t)
	compiled, err := Compile(frontendPage(t, `[{"id":"auth","type":"core.userForms","props":{"mode":"account"}}]`), WithComponentSet(set), WithCompileMode(CompileModePreview), WithUIStyle(templates.UICSS()), WithUISources(sources))
	if err != nil {
		t.Fatal(err)
	}
	out, err := RenderDocument(compiled)
	if err != nil {
		t.Fatal(err)
	}
	previous := -1
	for _, file := range []string{"_util.js", "site-user.js", "index.js"} {
		position := strings.Index(out, sources[file])
		if position <= previous || strings.Count(out, sources[file]) != 1 {
			t.Fatalf("账号预览生命周期依赖缺失、重复或顺序错误：%s", file)
		}
		previous = position
	}
}

func TestUIAssetExportsShareEmbeddedSources(t *testing.T) {
	// 公共 UI 属主在 pkg/view/ui；应用侧不再保留副本。
	entry, err := os.ReadFile("../../pkg/view/ui/templates/partials/ui_scripts.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(entry), `assetURL("/static/js/ui/admin-ui.bundle.min.js")`) != 1 {
		t.Fatal("控制面入口必须且只能加载一次合并后的 admin-ui.bundle.min.js")
	}
	if bundle, err := templates.StaticJS("ui/admin-ui.bundle.min.js"); err != nil || strings.TrimSpace(bundle) == "" {
		t.Fatalf("控制面入口引用的 admin-ui.bundle.min.js 缺少同源嵌入产物: %v", err)
	}
	for _, name := range UIAssetFiles() {
		if strings.Contains(name, "form-json") || strings.Contains(name, "json_swap") {
			t.Fatalf("构建出口仍登记旧 JSON UI 执行器：%s", name)
		}
		source, err := templates.StaticJS("ui/" + name)
		if err != nil || strings.TrimSpace(source) == "" {
			t.Fatalf("构建资产缺少同源运行时嵌入：%s，%v", name, err)
		}
		for _, retired := range []string{"registerResultHandler", "WPJsonWrite"} {
			if strings.Contains(source, retired) {
				t.Fatalf("构建出口不得登记依赖已退役 JSON UI 接口的脚本：%s (%s)", name, retired)
			}
		}
		count := strings.Count(string(entry), `/static/js/ui/`+name+`"`)
		if name == "htmx.min.js" {
			t.Fatal("发布资产不得重新登记 HTMX")
		}
		// W5-01 起常见控件已并入 admin-ui.bundle.min.js，入口不再逐个外链；
		// 发布侧仍以同源单文件拼装，两者共享同一份嵌入源。
		if count != 0 {
			t.Fatalf("已并入控制面 bundle 的脚本不得在入口重复外链：%s", name)
		}
	}
}

func TestActionAndPreviewDependencyOrder(t *testing.T) {
	scan := collectHTMLScan(`<div data-site-read="/api/site/user/account" data-component-instance="one"><button data-component-action="go" data-write></button></div>`)
	_, script, err := uiAssetsForScan(scan, "", uiSrcForTest(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"/* site-preview */", "/* site-actions */", "/* site-data */", "/* request */", "/* native-form */"} {
		if !strings.Contains(script, marker) {
			t.Fatalf("缺少唯一依赖%s", marker)
		}
	}
	if strings.Index(script, "/* site-preview */") > strings.Index(script, "/* site-data */") || strings.Index(script, "/* site-preview */") > strings.Index(script, "/* request */") {
		t.Fatal("预览事实必须先于真实读写基座")
	}
}

func TestUISharedMotionDependency(t *testing.T) {
	files, _ := usedUIFiles(htmlScan{attrs: htmlFeatures{"data-wb-seg": {}, "data-modal": {}}}, false)
	if strings.Join(files, ",") != "_util.js,primitives.js,spring.js,segmented.js,modal.js,index.js" {
		t.Fatalf("交互原语需先于动效扩展且只加载一次 %v", files)
	}
	files, _ = usedUIFiles(htmlScan{attrs: htmlFeatures{"data-wb-scrub": {}}}, false)
	if strings.Contains(strings.Join(files, ","), "primitives.js") {
		t.Fatalf("无依赖控件不应加载浮层原语 %v", files)
	}
}
