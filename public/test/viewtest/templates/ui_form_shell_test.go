package templates

import (
	imbotdto "go_wp/internal/module/imbot/dto"
	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/im"
	jet "go_wp/pkg/view/engine"
	"golang.org/x/net/html"
	"strings"
	"testing"
)

func shellProbeSet(t *testing.T, page string) *jetSetForShell {
	t.Helper()
	files := map[string]string{
		"admin/partials/form_shell.html":   layeredTemplateSource(t, "admin/partials/form_shell.html"),
		"admin/partials/form_field.html":   layeredTemplateSource(t, "admin/partials/form_field.html"),
		"admin/partials/drawer_shell.html": layeredTemplateSource(t, "admin/partials/drawer_shell.html"),
		"admin/partials/csrf_field.html":   layeredTemplateSource(t, "admin/partials/csrf_field.html"),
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

func canReadCancelTarget(path, method string) bool { return path == "/admin/back" && method == "GET" }

func TestFormShellRendersStandardWriteContract(t *testing.T) {
	page := `{{import "partials/form_shell.html"}}` +
		`{{yield formOpen(id="probe-form", action="/admin/probe/save", next="/admin/back")}}` +
		`BODY-IN-FORM` +
		`{{yield formClose(cancelHref="/admin/back", cancelLabel="Cancel", saveLabel="Save", allowed=true)}}`
	out := shellProbeSet(t, page).render(t, map[string]any{"csrf_token": "tok-1", "canAccess": canReadCancelTarget})

	for _, want := range []string{
		`<form data-write id="probe-form"`,
		`action="/admin/probe/save"`,
		`data-write-target="result"`,
		`data-write-swap="innerHTML"`,
		`method="post"`,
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
	if strings.Count(out, "action=") != 1 || strings.Contains(out, "hx-post=") {
		t.Fatalf("写表单必须只声明一个原生 action：\n%s", out)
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
	probe := shellProbeSet(t, page)
	denied := probe.render(t, map[string]any{"canAccess": func(string, string) bool { return false }})
	if strings.Contains(denied, "/admin/back") {
		t.Fatal("不得生成无权读取的返回地址")
	}
	out := probe.render(t, map[string]any{"canAccess": canReadCancelTarget})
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
		t.Fatalf("有列表读取权时取消按钮应可用（无 JS 也能返回）：\n%s", out)
	}
}

func TestNativeFieldRendersWithFormFieldBlocks(t *testing.T) {
	const page = `<input x-field :label='t("invLabelName", "仓库名称")' wide :help=".Hint" :error=".Error" class="form-input" id="wh-name" type="text" name="name" :value=".Name" required maxlength="50" aria-describedby="wh-name-hint wh-name-error">
<select x-field label="方向" id="direction" name="direction" class="form-select" data-mode="manual">
    <option value="in" :selected=".Inbound">入库</option>
    <option value="out">出库</option>
</select>
<textarea x-field :label=".Label" id="remarks" class="form-textarea" name="remarks" rows="4" required>{{.Remarks}}</textarea>`
	const explicit = `{{import "partials/form_field.html"}}
{{yield fieldOpen(id="wh-name", label=t("invLabelName", "仓库名称"), required=true, wide=true)}}
<input class="form-input" id="wh-name" type="text" name="name" :value=".Name" required maxlength="50" aria-describedby="wh-name-hint wh-name-error" aria-invalid="true">
{{yield fieldClose(id="wh-name", help=.Hint, error=.Error)}}
{{yield fieldOpen(id="direction", label="方向")}}
<select id="direction" name="direction" class="form-select" data-mode="manual">
    <option value="in" :selected=".Inbound">入库</option>
    <option value="out">出库</option>
</select>
{{yield fieldClose(id="direction")}}
{{yield fieldOpen(id="remarks", label=.Label, required=true)}}
<textarea id="remarks" class="form-textarea" name="remarks" rows="4" required>{{.Remarks}}</textarea>
{{yield fieldClose(id="remarks")}}`
	data := map[string]any{"Hint": "允许多语言", "Name": `a"b<c`, "Error": "重名 <test>", "Inbound": true, "Label": "备注 & 说明", "Remarks": "</textarea><script>"}
	// 编译增强与显式调用应产生相同的表单结构和原生控件，统一排版空白后比较。
	compact := func(out string) string {
		return strings.ReplaceAll(strings.Join(strings.Fields(out), " "), "> <", "><")
	}
	got := compact(shellProbeSet(t, page).render(t, data))
	want := compact(shellProbeSet(t, explicit).render(t, data))
	if got != want {
		t.Fatalf("原生字段与显式表单项不一致：\n%s\n期望：\n%s", got, want)
	}
	for _, part := range []string{`id="wh-name-hint">允许多语言`, `id="wh-name-error" role="alert">重名 &lt;test&gt;`, `id="direction-error" role="alert" hidden`, `&lt;/textarea&gt;&lt;script&gt;`} {
		if !strings.Contains(got, part) {
			t.Fatalf("原生字段缺少 %q：\n%s", part, got)
		}
	}
}

func TestNativeFieldInventoryReasonDrawer(t *testing.T) {
	data := defectPageData(&inventorydto.ReasonFormPageResp{
		SelectedProject: "project-a", ListQuery: "project=project-a",
		Directions: []inventorydto.OptionResp{{Value: "in"}, {Value: "out"}},
	})
	out, err := render(t, newAdminTestSet(), "admin/inventory/drawers/inventory_reason_new.html", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"rs-new-code", "rs-new-name", "rs-new-direction", "rs-new-sort"} {
		for _, part := range []string{`for="` + id + `"`, `id="` + id + `"`, `id="` + id + `-error"`} {
			if strings.Count(out, part) != 1 {
				t.Errorf("库存原因抽屉应各有一个 %s：\n%s", part, out)
			}
		}
	}
	if strings.Count(out, `class="req"`) != 3 || strings.Count(out, `name="csrf_token" value="tok"`) != 1 ||
		!strings.Contains(out, `<option value="in">`) || !strings.Contains(out, `<option value="out">`) || strings.Contains(out, "x-field") {
		t.Fatalf("库存原因抽屉的必填号、选项、CSRF 或字段展开错误：\n%s", out)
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
		`action="/admin/inventory/warehouse/update?x=1"`,
		`data-write-target="result"`,
		`data-write-swap="innerHTML"`,
		`method="post"`,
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
	if strings.Count(out, "action=") != 1 || strings.Contains(out, "hx-post=") {
		t.Fatalf("抽屉写表单必须只声明一个原生 action：\n%s", out)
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

func TestNativeFieldImbotDrawers(t *testing.T) {
	labelsFor := func(root *html.Node, id string) []*html.Node {
		return peAll(root, func(n *html.Node) bool { return peEl(n, "label") && peAttr(n, "for") == id })
	}
	t.Run("汇报指标和简评", func(t *testing.T) {
		data := defectPageData(&imbotdto.ReportFormPageResp{Job: imbotdto.ReportJobResp{AISummary: true}, HasTraffic: true})
		root := defectDOM(t, "admin/imbot/drawers/report_form.html", data)
		groups := peAll(root, func(n *html.Node) bool { return peEl(n, "fieldset") && peAttr(n, "id") == "rpt-metrics" })
		if len(groups) != 1 || len(labelsFor(root, "rpt-metrics")) != 0 {
			t.Fatal("汇报指标应由 fieldset 分组，不能给整组绑定 label")
		}
		children := peKids(groups[0])
		if len(children) == 0 || !peEl(children[0], "legend") || strings.TrimSpace(peText(children[0])) == "" {
			t.Fatal("汇报指标组开头缺少可读的 legend")
		}
		for _, name := range []string{"metricTraffic", "metricOrders", "metricInventory"} {
			boxes := peAll(groups[0], func(n *html.Node) bool {
				return peEl(n, "input") && peAttr(n, "type") == "checkbox" && peAttr(n, "name") == name
			})
			if len(boxes) != 1 || !peEl(boxes[0].Parent, "label") || peHasAttr(boxes[0], "checked") != (name == "metricTraffic") {
				t.Errorf("指标 %s 缺少复选框、标签或选中态错误", name)
			}
		}
		ai := peAll(root, func(n *html.Node) bool { return peEl(n, "input") && peAttr(n, "id") == "rpt-ai" })
		if len(ai) != 1 || peAttr(ai[0], "name") != "aiSummary" || peAttr(ai[0], "type") != "checkbox" || peAttr(ai[0], "value") != "1" || !peHasAttr(ai[0], "checked") {
			t.Fatal("AI 简评复选框应保留字段名、提交值及已勾选状态")
		}
		label := ai[0].Parent
		if !peEl(label, "label") || strings.TrimSpace(peText(label)) != "AI 经营简评" || len(labelsFor(root, "rpt-ai")) != 0 || len(peAll(label, func(n *html.Node) bool { return peEl(n, "input") })) != 1 {
			t.Fatal("复选框公共部件应以唯一的可见标签包裹 AI 简评，不重复生成外部标签")
		}
	})
	for _, hasMembers := range []bool{false, true} {
		page := &imbotdto.DirectBindDrawerResp{Admins: []imbotdto.AdminChoice{{ID: 1, Username: "admin"}}}
		if hasMembers {
			page.Members = []im.ExternalUser{{OpenID: "member-a", Name: "成员甲", Activated: true}}
		}
		root := defectDOM(t, "admin/imbot/drawers/binding_picker.html", defectPageData(page))
		labels := labelsFor(root, "imbot-bind-ext")
		controls := peAll(root, func(n *html.Node) bool { return peAttr(n, "id") == "imbot-bind-ext" })
		submit := peAll(root, func(n *html.Node) bool { return peEl(n, "button") && peAttr(n, "type") == "submit" })
		if !hasMembers {
			if len(labels)+len(controls)+len(submit) != 0 || len(defectTexts(root, "form-hint")) == 0 {
				t.Fatal("空通讯录应保留提示，隐藏选择器、关联标签与保存按钮")
			}
			continue
		}
		if len(labels) != 1 || len(controls) != 1 || !peEl(controls[0], "select") || !peHasAttr(controls[0], "required") || len(submit) != 1 || !strings.Contains(peText(controls[0]), "成员甲") {
			t.Fatal("有成员时应关联必填选择器，保留候选成员与保存按钮")
		}
	}
}
