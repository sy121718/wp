package templates

import (
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"
)

// 公共表单骨架（form_shell / form_field / drawer_shell）的渲染契约。
//
// 这里走真实片段源 + 真实的 import/include 解析路径：页面 import 片段、
// 片段自己 import csrf_field 并 include form_actions —— 与生产同一条链。
// 断言的是「标准声明在场」：写属性门禁只做静态扫描，执行期行为（write-base
// 找 statusOf、htmx 找 target）要靠这些真实产物钉住。

func shellProbeSet(t *testing.T, page string) *jetSetForShell {
	t.Helper()
	files := map[string]string{
		"admin/partials/form_shell.html":   layeredTemplateSource(t, "admin/partials/form_shell.html"),
		"admin/partials/form_field.html":   layeredTemplateSource(t, "admin/partials/form_field.html"),
		"admin/partials/drawer_shell.html": layeredTemplateSource(t, "admin/partials/drawer_shell.html"),
		"admin/partials/csrf_field.html":   layeredTemplateSource(t, "admin/partials/csrf_field.html"),
		"admin/partials/form_actions.html": layeredTemplateSource(t, "admin/partials/form_actions.html"),
		"admin/probe_page.html":            page,
	}
	return &jetSetForShell{set: memSet(t, files), page: "admin/probe_page.html"}
}

type jetSetForShell struct {
	set  *jet.Set
	page string
}

func (p *jetSetForShell) render(t *testing.T, data map[string]any) string {
	t.Helper()
	out, err := render(t, p.set, p.page, data)
	if err != nil {
		t.Fatalf("渲染探针页失败: %v", err)
	}
	return out
}

func TestFormShellRendersStandardWriteContract(t *testing.T) {
	page := `{{import "partials/form_shell.html"}}` +
		`{{yield formOpen(id="probe-form", action="/admin/probe/save", next="/admin/back")}}` +
		`BODY-IN-FORM` +
		`{{yield formClose(cancelHref="/admin/back", cancelLabel="Cancel", saveLabel="Save", allowed=true)}}`
	out := shellProbeSet(t, page).render(t, map[string]any{"csrf_token": "tok-1"})

	for _, want := range []string{
		`<form data-write id="probe-form"`,
		`hx-post="/admin/probe/save"`,
		`hx-target="find [data-write-result]"`,
		`hx-swap="innerHTML"`,
		`hx-sync="this:drop"`,
		`hx-disable="findAll button:not(:disabled)"`,
		`data-write-next="/admin/back"`,
		`<input type="hidden" name="csrf_token" value="tok-1">`,
		`<div data-write-result></div>`,
		`data-write-status`,
		`BODY-IN-FORM`,
		`class="form-actions"`,
		`href="/admin/back"`,
		`data-requires-js hidden`,
		`>Save<`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("form_shell 产物缺少 %q：\n%s", want, out)
		}
	}
	if strings.Count(out, "hx-post=") != 1 {
		t.Fatalf("写表单必须只声明一个 HTMX 写方法：\n%s", out)
	}
	// 错误槽必须在字段之前、表单之内；底栏动作必须在表单之内。
	if !(strings.Index(out, "data-write-result") < strings.Index(out, "BODY-IN-FORM") &&
		strings.Index(out, "BODY-IN-FORM") < strings.Index(out, `class="form-actions"`)) {
		t.Fatalf("错误槽 / 内容 / 底栏顺序不对：\n%s", out)
	}
	if strings.Index(out, "</form>") < strings.Index(out, `class="form-actions"`) {
		t.Fatalf("底栏动作应在关闭表单之前：\n%s", out)
	}
}

func TestFormShellOptionalSuccessActions(t *testing.T) {
	page := `{{import "partials/form_shell.html"}}` +
		`{{yield formOpen(id="f1", action="/admin/x/save", reload=true)}}` +
		`{{yield formClose(cancelHref="/admin/back", cancelLabel="Cancel", saveLabel="Save", allowed=false)}}`
	out := shellProbeSet(t, page).render(t, map[string]any{})
	if !strings.Contains(out, "data-write-reload") {
		t.Fatalf("reload=true 应渲染裸属性 data-write-reload：\n%s", out)
	}
	if strings.Contains(out, "data-write-next=") {
		t.Fatalf("next 为空不应渲染 data-write-next（门禁要求非空值）：\n%s", out)
	}
	if strings.Contains(out, `type="submit"`) {
		t.Fatalf("allowed=false 时不应渲染保存按钮：\n%s", out)
	}
	if !strings.Contains(out, `class="btn btn-ghost"`) {
		t.Fatalf("取消按钮应始终可用（无 JS 也能返回）：\n%s", out)
	}
}

func TestFormFieldRendersLabelRequiredAndHelp(t *testing.T) {
	page := `{{import "partials/form_field.html"}}` +
		`{{yield fieldOpen(id="field-a", label="名称", required=true)}}` +
		`<input class="form-input" id="field-a" name="a">` +
		`{{yield fieldClose(help="帮助文案")}}` +
		`{{yield fieldOpen(id="field-b", label="备注", wide=true)}}` +
		`<input class="form-input" id="field-b" name="b">` +
		`{{yield fieldClose()}}`
	out := shellProbeSet(t, page).render(t, map[string]any{})

	for _, want := range []string{
		`<div class="form-field">` + "\n" + `    <label class="form-label" for="field-a">名称 <span class="req" aria-hidden="true">*</span></label>`,
		`<input class="form-input" id="field-a" name="a">`,
		`<p class="hint">帮助文案</p>`,
		`<div class="form-field form-field--wide">`,
		`<label class="form-label" for="field-b">备注</label>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("form_field 产物缺少 %q：\n%s", want, out)
		}
	}
	if strings.Count(out, `class="req"`) != 1 {
		t.Fatalf("必填号只应出现在 required=true 的字段上：\n%s", out)
	}
	if strings.Count(out, `class="hint"`) != 1 {
		t.Fatalf("help 为空时不应渲染空提示段：\n%s", out)
	}
}

func TestDrawerShellRendersFragmentContract(t *testing.T) {
	page := `{{import "partials/drawer_shell.html"}}` +
		`{{yield drawerOpen(id="drawer-form", action="/admin/inventory/warehouse/update?x=1")}}` +
		`DRAWER-BODY` +
		`{{yield drawerClose(saveLabel="Save", cancelLabel="Cancel", allowed=true)}}`
	out := shellProbeSet(t, page).render(t, map[string]any{"csrf_token": "tok-2"})

	for _, want := range []string{
		`<form data-drawer-fragment data-write id="drawer-form"`,
		`hx-post="/admin/inventory/warehouse/update?x=1"`,
		`hx-target="find [data-write-result]"`,
		`hx-swap="innerHTML"`,
		`hx-sync="this:drop"`,
		`hx-disable="findAll button:not(:disabled)"`,
		`data-write-close="[data-drawer]"`,
		`data-write-reload`,
		`name="csrf_token" value="tok-2"`,
		`DRAWER-BODY`,
		`data-drawer-close`,
		`>Cancel<`,
		`>Save<`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("drawer_shell 产物缺少 %q：\n%s", want, out)
		}
	}
	if strings.Count(out, "hx-post=") != 1 {
		t.Fatalf("抽屉写表单必须只声明一个 HTMX 写方法：\n%s", out)
	}
	// 片段根必须是 data-drawer-fragment（write-base 的 drawerFragmentOf 按这个根识别）。
	if !strings.HasPrefix(strings.TrimSpace(out), "<form data-drawer-fragment") {
		t.Fatalf("drawer 片段根必须是 data-drawer-fragment 表单：\n%s", out)
	}
	// 标题栏 / 关闭按钮归 layout 的全局抽屉壳，片段不重复渲染双标题。
	if strings.Contains(out, `class="drawer-head"`) || strings.Contains(out, `class="drawer-close"`) {
		t.Fatalf("片段不应复制全局抽屉的标题栏 / 关闭按钮：\n%s", out)
	}
}
