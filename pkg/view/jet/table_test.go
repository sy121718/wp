package jet

import (
	"strings"
	"testing"

	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
)

func TestTableScopeDiagnostics(t *testing.T) {
	for _, src := range []string{
		`<table x-table></table>`,
		`<table x-table check-form=""><template x-slot="head"><th>A</th></template></table>`,
		`<table x-table check-form="bad id"><template x-slot="head"><th>A</th></template></table>`,
		`<table x-table :check-form=".ID"><template x-slot="head"><th>A</th></template></table>`,
		`<table x-table check-form="{{.ID}}"><template x-slot="head"><th>A</th></template></table>`,
		`<table x-table actions="off"><template x-slot="head"><th>A</th></template></table>`,
		`<td x-row-actions></td>`,
		`<td x-row-check value="1" name=""></td>`,
		`<td x-row-check value="1" name="  "></td>`,
		`<td x-row-check value="1" name="{{.Key}}"></td>`,
		`<td x-row-check-for value="1" form="save" :name=".Key"></td>`,
		`<td x-row-check value="1" t:name="label"></td>`,
		`<td x-empty-cell></td>`,
		`<tr x-empty-row title="空" cols="0"></tr>`,
		`<table x-table><template x-slot="head"><td x-row-actions></td></template></table>`,
		`<table x-table><template x-slot="head"><th>A</th></template><tr><td><table><tr><td x-row-actions></td></tr></table></td></tr></table>`,
	} {
		if _, err := ExpandAdminSugar("table.html", src); err == nil {
			t.Errorf("应拒绝 %s", src)
		}
	}
}

func TestTableLazySpanAndGuard(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/table_shell.html", "admin/partials/empty_state_shell.html"}), false, []string{"", ".html", ".jet"})
	tpl, err := set.Parse("table.html", `<table x-table :actions=".Actions" :actions-label="label()">
 <template x-slot="head"><th :colspan=".Width">{{head()}}<!-- <th> --><template><th>隐藏</th></template><table><tr><td>内层</td></tr></table></th></template>
 <tr><td x-row-check :value="unexpected()"></td><td>名称</td><td x-row-actions>操作</td></tr>
 <tr x-if=".Empty"><td x-empty-cell :cols="unexpected()" :selectable="unexpected()">空</td></tr>
 </table>`)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	heads, labels := 0, 0
	vars.Set("head", func() string { heads++; return "<th>" })
	vars.Set("label", func() string { labels++; return "编辑" })
	vars.Set("unexpected", func() int { t.Error("不应求值"); return 7 })
	render := func(actions any, width int, empty bool) (string, error) {
		var out strings.Builder
		err := tpl.Execute(&out, vars, map[string]any{"Actions": actions, "Width": width, "Empty": empty})
		return out.String(), err
	}
	if _, err := render(false, 0, false); err != nil || heads != 1 || labels != 0 {
		t.Fatalf("无空态时不解析跨度、无操作时不求标题：%v，%d/%d", err, heads, labels)
	}
	if body, err := render(true, 3, true); err != nil || heads != 2 || labels != 1 || !strings.Contains(body, `colspan="4"`) {
		t.Fatalf("表头计数或求值异常：%v，%d/%d，%s", err, heads, labels, body)
	}
	if _, err := render(false, 0, true); err == nil {
		t.Error("应拒绝非法 colspan")
	}
	if _, err := render("false", 1, false); err == nil {
		t.Error("应拒绝非布尔条件")
	}
}

func TestRowCheckFieldNamesAndDisabled(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/table_shell.html", "admin/partials/empty_state_shell.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(_, fallback string) string { return fallback })
	tpl, err := set.Parse("rows.html", `<table x-table selectable>
        <template x-slot="head"><th>名称</th></template>
        <tr><td x-row-check value="1"></td><td>A</td></tr>
        <tr><td x-row-check value="2" name="paths" disabled></td><td>B</td></tr>
        <tr><td x-row-check-for value="3" name="modelIds" form="save" :disabled=".Locked"></td><td>C</td></tr>
        <tr><td x-row-check value="4" :selectable="false" disabled></td><td>D</td></tr>
    </table>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, locked := range []bool{true, false} {
		var out strings.Builder
		if err := tpl.Execute(&out, nil, map[string]any{"Locked": locked}); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		ext := `name="modelIds" value="3" form="save" data-check-item`
		if locked {
			ext += " disabled"
		}
		for _, want := range []string{`name="ids" value="1" data-check-item aria-label=`, `name="paths" value="2" data-check-item disabled aria-label=`, ext + " aria-label=", `<td class="col-check"></td><td>D</td>`} {
			if !strings.Contains(got, want) {
				t.Errorf("缺少 %q：%s", want, got)
			}
		}
	}
}
