package jet_test

import (
	"bytes"
	"io"
	"io/fs"
	"strings"
	"testing"

	engine "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

type memAndFSLoader struct {
	mem  map[string]string
	fsys fs.FS
}

func (l memAndFSLoader) Open(name string) (io.ReadCloser, error) {
	if s, ok := l.mem[name]; ok {
		return io.NopCloser(strings.NewReader(s)), nil
	}
	clean := strings.TrimPrefix(name, "/")
	if s, ok := l.mem[clean]; ok {
		return io.NopCloser(strings.NewReader(s)), nil
	}
	f, err := l.fsys.Open(clean)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (l memAndFSLoader) Exists(name string) bool {
	if _, ok := l.mem[name]; ok {
		return true
	}
	clean := strings.TrimPrefix(name, "/")
	if _, ok := l.mem[clean]; ok {
		return true
	}
	f, err := l.fsys.Open(clean)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func TestDataDisplayAndTableFourPermissionCombos(t *testing.T) {
	makeTpl := func(selectable, actions bool, checkForm string) string {
		selAttr := ""
		if selectable {
			selAttr = ` selectable`
		}
		actAttr := ""
		if actions {
			actAttr = ` actions actions-label="操作"`
		}
		formAttr := ""
		if checkForm != "" {
			formAttr = ` check-form="` + checkForm + `"`
		}
		checkCell := ""
		if selectable {
			checkCell = `<td x-row-check value="101" form="` + checkForm + `"></td>`
		}
		actCell := ""
		if actions {
			actCell = `<td x-row-actions><button type="button" class="btn btn-sm">{{.ActionLabel}}</button></td>`
		}
		return `
{{import "/ui/data_display.html"}}
<table x-table` + selAttr + actAttr + formAttr + `>
  <template x-slot="head">
    <th>实体</th>
    <th>进度</th>
    <th>数值</th>
    <th>说明</th>
  </template>
  {{if .Empty}}
  <tr x-empty-row title="暂无数据"></tr>
  {{else}}
  <tr>
    ` + checkCell + `
    <td>{{yield entitySummary(title="杭州总仓", sub="WH-001", fallback="仓")}}</td>
    <td>{{yield progressBar(label="入库进度", value=.Progress, max=100)}}</td>
    <td>{{yield metricValue(valid=.HasCount, text=.CountText, missingLabel="无数据")}}</td>
    <td>{{yield expandableText(preview="超长说明预览…", full="这是完整说明内容，键盘回车可展开。")}}</td>
    ` + actCell + `
  </tr>
  {{end}}
</table>`
	}

	cases := []struct {
		name        string
		selectable  bool
		actions     bool
		empty       bool
		checkForm   string
		actionLabel string
		progress    int
		hasCount    bool
		countText   string
		wantColspan string
		wantChecks  []string
		notWant     []string
	}{
		{
			name: "无权空表", selectable: false, actions: false, empty: true,
			wantColspan: `colspan="4"`,
			wantChecks:  []string{`暂无数据`},
			notWant:     []string{`data-check-all`, `col-actions`},
		},
		{
			name: "只读", selectable: false, actions: true, empty: false, actionLabel: "查看", progress: -1, hasCount: false,
			wantChecks: []string{`class="ui-entity-fallback"`, `aria-label="入库进度"`, `class="ui-val-missing"`, `aria-label="无数据"`, `>查看<`},
			notWant:    []string{`data-check-all`, `data-check-item`, `value="-1"`},
		},
		{
			name: "仅编辑", selectable: false, actions: true, empty: false, actionLabel: "编辑", progress: 65, hasCount: true, countText: "0",
			wantChecks: []string{`value="65"`, `max="100"`, `class="ui-val-zero"`, `>0<`, `>编辑<`, `<details class="ui-text-expand">`},
			notWant:    []string{`data-check-all`, `data-check-item`},
		},
		{
			name: "批量+编辑", selectable: true, actions: true, empty: true, checkForm: "bulk-form",
			wantColspan: `colspan="6"`,
			wantChecks:  []string{`data-check-all`, `form="bulk-form"`, `col-actions`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tpl := makeTpl(tc.selectable, tc.actions, tc.checkForm)
			s := engine.NewSet(memAndFSLoader{mem: map[string]string{"test.html": tpl}, fsys: ui.TemplatesFS()}, viewjet.WithAdminSugar())
			viewjet.InjectGlobalsForTest(s)
			tObj, err := s.GetTemplate("test.html")
			if err != nil {
				t.Fatalf("compile failed: %v", err)
			}
			var buf bytes.Buffer
			vars := make(engine.VarMap)
			vars.Set("t", func(_, fb string, _ ...any) string { return fb })
			data := map[string]any{
				"Selectable":  tc.selectable,
				"Actions":     tc.actions,
				"Empty":       tc.empty,
				"CheckForm":   tc.checkForm,
				"ActionLabel": tc.actionLabel,
				"Progress":    tc.progress,
				"HasCount":    tc.hasCount,
				"CountText":   tc.countText,
			}
			if err := tObj.Execute(&buf, vars, data); err != nil {
				t.Fatalf("execute failed: %v", err)
			}
			out := buf.String()
			if tc.wantColspan != "" && !strings.Contains(out, tc.wantColspan) {
				t.Errorf("want %s, got:\n%s", tc.wantColspan, out)
			}
			for _, w := range tc.wantChecks {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
			for _, nw := range tc.notWant {
				if strings.Contains(out, nw) {
					t.Errorf("unexpected %q in:\n%s", nw, out)
				}
			}
		})
	}
}

func TestDataItemValueAndBody(t *testing.T) {
	for _, attr := range []string{`value="101"`, `:value=".ID"`, `t:value="itemText|文本"`} {
		src := "<dl class=\"kv\">\n" + `<div x-data-item label="ID" ` + attr + `><b>202</b></div></dl>`
		_, err := viewjet.ExpandAdminSugar("item.html", src)
		if err == nil || !strings.Contains(err.Error(), "不能同时声明 value 与正文") || !strings.Contains(err.Error(), "item.html:2") {
			t.Errorf("%s 与正文冲突时应定位到第二行：%v", attr, err)
		}
	}
	set := viewjet.NewJetSetFromLoader(viewjet.NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/data_list_shell.html"}))
	tpl, err := set.Parse("item.html", `<dl class="kv">
<div x-data-item label="ID" :value=".ID">  </div>
<div x-data-item label="状态" wide><b>已发布</b></div>
</dl>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]string{"ID": "<101>"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<dt>ID</dt>`, `<dd>&lt;101&gt;</dd>`, `class="kv-item kv-item--wide"`, `<dt>状态</dt>`, `<dd><b>已发布</b></dd>`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("渲染结果缺少 %s：%s", want, out.String())
		}
	}
}
