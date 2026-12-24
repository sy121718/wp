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
		`<table x-table actions="off"><template x-slot="head"><th>A</th></template></table>`,
		`<td x-row-actions></td>`,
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
