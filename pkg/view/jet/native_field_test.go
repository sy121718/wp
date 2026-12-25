package jet

import (
	"fmt"
	"strings"
	"testing"

	"go_wp/pkg/view/ui"
)

func TestNativeFieldRender(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_field.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	src := `<input x-field id="name" required :label='t("title","名称")' :help=".Help" :error=".Error" wide
  type="text" name="name" value="{{.Value}}" {{if .Locked}}readonly{{end}} aria-describedby="name-hint name-error" data-custom="keep">
<select x-field id="choice" label="选项" multiple><option :selected=".Locked" value="a">{{.Value}}</option></select>
<textarea x-field id="memo" label="备注" rows="4" :disabled=".Locked">{{.Value}}</textarea>`
	expanded, err := ExpandAdminSugar("test.html", src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(expanded, `{{import "/admin/partials/form_field.html"}}`) != 1 || strings.Count(src, "\n") != strings.Count(expanded, "\n") {
		t.Fatalf("自动导入或行号错误：%s", expanded)
	}
	tpl, err := set.Parse("test.html", src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Help": "请填写", "Error": "<重复>", "Value": "<正文>", "Locked": true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`class="form-field form-field--wide"`, `for="name">名称`, `id="name" required`, `value="&lt;正文&gt;" readonly`, `aria-describedby="name-hint name-error"`, `data-custom="keep"`, `aria-invalid="true"`, `id="name-hint">请填写`, `id="name-error" role="alert">&lt;重复&gt;`, `<select id="choice" multiple><option selected value="a">&lt;正文&gt;</option></select>`, `<textarea id="memo" rows="4" disabled>&lt;正文&gt;</textarea>`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
	if strings.Count(got, `class="req"`) != 1 || strings.Count(got, `class="form-error"`) != 3 || strings.Contains(got, "x-field") || strings.Contains(got, " label=") || strings.Contains(got, " help=") || strings.Contains(got, " error=") || strings.Contains(got, " wide") {
		t.Fatalf("字段属性泄漏或重复：%s", got)
	}
}

func TestNativeFieldScopeAndSingleEvaluation(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_field.html"}), false, []string{"", ".html"})
	ids, checks := 0, 0
	set.AddGlobal("newID", func(i int) string { ids++; return fmt.Sprintf("id-%d", i) })
	set.AddGlobal("needed", func(i int) bool { checks++; return i == 2 })
	src := `<input x-for="i in .Rows" x-if="i != 0" x-field :id="newID(i)" label="行" :required="needed(i)" :value="i">`
	tpl, err := set.Parse("loop.html", src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Rows": []int{0, 1, 2}}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if ids != 2 || checks != 2 || strings.Count(got, `class="form-field"`) != 2 || strings.Count(got, " required") != 1 || strings.Count(got, `class="req"`) != 1 {
		t.Fatalf("id=%d required=%d，输出 %s", ids, checks, got)
	}
	for _, id := range []string{"id-1", "id-2"} {
		for _, want := range []string{`for="` + id + `"`, `id="` + id + `"`, `id="` + id + `-error"`} {
			if !strings.Contains(got, want) {
				t.Fatalf("缺少 %s：%s", want, got)
			}
		}
	}
}

func TestNativeFieldContract(t *testing.T) {
	for _, bad := range []string{
		`<x-field id="f" label="名称"><input id="f"></x-field>`,
		`<div x-field id="f" label="名称"></div>`,
		`<input x-field="name" id="f" label="名称">`,
		`<input x-field x-field id="f" label="名称">`,
		`<input x-field x-search id="f" label="名称">`,
		`<input x-field id="f" label="名称" :label=".Title">`,
		`<input x-field id="f" label="名称" :required=".Need" required>`,
		`<input x-field id label="名称">`, `<select x-field id="f" label></select>`,
		`<textarea x-field id="f" label="名称">`,
		`<input x-field id="a" label="名称" data-show-if-field="mode">`,
		`<input x-field id="a" label="名称" data-show-if-value="">`,
		`<input x-field id="a" label="名称" data-show-if-field=" " data-show-if-value="">`,
		`<input x-field id="a" label="名称" data-show-if-field="mode" data-show-if-value="a" :data-show-if-value=".ID">`,
		`<input x-field id="a" label="名称" field-hidden="maybe">`,
		`<input x-field id="a" label="名称" field-hidden :field-hidden=".Hide">`,
	} {
		if _, err := ExpandAdminSugar("bad.html", bad); err == nil {
			t.Errorf("应拒绝 %s", bad)
		}
	}
	src := `<input label="不变" wide required id="plain"><textarea id="a">{{.Text}}</textarea>`
	if got, err := ExpandAdminSugar("ordinary.html", src); err != nil || got != src {
		t.Fatalf("未标记控件被改写：%s %v", got, err)
	}
}

func TestNativeFieldAndOptions(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_field.html", "ui/select.jet"}), false, []string{"", ".html", ".jet"})
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	tpl, err := set.Parse("combo.html", `<select x-field :label='t("navFieldTarget", "打开方式")' x-options :current=".Target" id="target" name="target" class="form-select">
<option x-choice value="self" t="navTargetSelf">当前窗口</option>
<option x-choice value="blank" t="navTargetBlank">新标签页</option></select>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Target": "blank"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`for="target">打开方式`, `<select data-ui-select id="target" name="target" class="form-select">`, `<option value="self">当前窗口</option>`, `<option value="blank" selected>新标签页</option>`, `id="target-error"`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
}

func TestNativeFieldDynamicAttributes(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_field.html"}), false, []string{"", ".html"})
	tpl, err := set.Parse("price.html", `<input x-for="v in .Rows" x-field :id='sprintf("ve-price-%s", v.ID)' label="价格" :required='!(.IsEdit)' :readonly=".IsEdit" value="{{if .IsEdit}}{{v.Price}}{{end}}">`)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []bool{false, true} {
		var out strings.Builder
		if err = tpl.Execute(&out, nil, map[string]any{"IsEdit": edit, "Rows": []map[string]string{{"ID": "A", "Price": "22"}}}); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		value := `value=""`
		if edit {
			value = `value="22"`
		}
		if !strings.Contains(got, value) || !strings.Contains(got, `for="ve-price-A"`) || !strings.Contains(got, `id="ve-price-A"`) || !strings.Contains(got, `id="ve-price-A-error"`) || strings.Contains(got, " readonly") != edit || strings.Contains(got, " required") == edit || strings.Contains(got, `class="req"`) == edit {
			t.Fatalf("IsEdit=%t 时控件与外层字段不一致：%s", edit, got)
		}
	}
}

func TestNativeFieldDescriptions(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_field.html", "ui/select.jet"}), false, []string{"", ".html"})
	calls := 0
	set.AddGlobal("message", func(s string) string { calls++; return s })
	tpl, err := set.Parse("field.html", `<input x-field :id=".ID" label="名称" :help="message(.Help)" :error="message(.Error)" :aria-describedby=".Existing" :aria-invalid="false">
 <textarea x-field id="memo" label="备注" :error=".Error"></textarea>
 <select x-field x-options :current=".ID" name="pick" id="choice" label="选项" :help=".Help"></select>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, show := range []bool{true, false} {
		var out strings.Builder
		value := ""
		if show {
			value = "<test>"
		}
		if err = tpl.Execute(&out, nil, map[string]any{"ID": "name", "Help": value, "Error": value, "Existing": "other other name-hint"}); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		if show {
			for _, want := range []string{`aria-describedby="other name-hint name-error"`, `aria-describedby="memo-error"`, `aria-describedby="choice-hint"`} {
				if !strings.Contains(got, want) {
					t.Errorf("缺少 %q：%s", want, got)
				}
			}
			if strings.Count(got, `aria-invalid="true"`) != 2 || strings.Count(got, "aria-invalid=") != 2 {
				t.Errorf("错误状态：%s", got)
			}
		} else if strings.Count(got, "aria-describedby=") != 1 || !strings.Contains(got, `aria-invalid="false"`) || strings.Count(got, "aria-invalid=") != 1 {
			t.Errorf("空状态：%s", got)
		}
	}
	if calls != 4 {
		t.Fatalf("重复求值 %d", calls)
	}
}

func TestNativeFieldConditionalContainer(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_field.html"}), false, []string{"", ".html"})
	tpl, err := set.Parse("field.html", `<input x-field id="a" label="名称" name="name" data-show-if-field="mode" data-show-if-value="" data-show-if-key="alias" field-hidden>
<select x-field id="b" label="类型" :data-show-if-field=".Source" :data-show-if-value=".Modes" :field-hidden=".Hide" wide disabled></select>
<textarea x-field id="c" label="备注" hidden></textarea>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{"Source": "mode", "Modes": `a,b"&`, "Hide": false}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{
		`<div class="form-field" data-show-if-field="mode" data-show-if-value="" hidden>`,
		`<input id="a" name="name" data-show-if-key="alias">`,
		`<div class="form-field form-field--wide" data-show-if-field="mode" data-show-if-value="a,b&#34;&amp;">`,
		`<select id="b" disabled></select>`,
		`<div class="form-field"> <label class="form-label" for="c">备注</label><textarea id="c" hidden></textarea>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
}

func TestNativeFilterField(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/filter_controls.html", "admin/partials/date_range.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(key, fallback string) string { return "译" + fallback })
	calls := 0
	set.AddGlobal("filterID", func() string { calls++; return "keyword" })
	tpl, err := set.Parse("filters.html", `
<input x-filter-field :id="filterID()" name="q" :label=".Text" :value=".Text" data-filter-input>
<select x-filter-field sr-only id="project" name="project" label="工程" data-auto-submit><option value="1" selected>商城</option></select>
<textarea x-filter-field id="memo" name="memo" label="备注" required>{{.Text}}</textarea>
<div x-date-range>
<input x-filter-field sr-only type="date" t:label="uiFilterFrom|开始" id="start" name="from" :value=".From">
<input x-filter-field sr-only type="date" t:label="uiFilterTo|结束" id="end" name="to" :value=".To">
<input type="hidden" name="preset" value="custom" data-wb-preset-value>
</div>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{"Text": "<标题>", "From": "2026-01-01", "To": "2026-02-02"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`<div class="filter-field"><label for="keyword">&lt;标题&gt;</label><input id="keyword" name="q" value="&lt;标题&gt;" data-filter-input></div>`, `<label class="sr-only" for="project">工程</label><select id="project" name="project" data-auto-submit><option value="1" selected>商城</option></select>`, `<textarea id="memo" name="memo" required>&lt;标题&gt;</textarea></div>`, `data-wb-daterange`, `for="start">译开始</label><input type="date" id="start" name="from" value="2026-01-01">`, `for="end">译结束</label><input type="date" id="end" name="to" value="2026-02-02">`, `data-wb-preset-value`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
	if calls != 1 || strings.Count(got, `class="filter-field"`) != 2 || strings.Count(got, `class="sr-only"`) != 3 || strings.Contains(got, "form-error") || strings.Contains(got, "x-filter-field") {
		t.Fatal(got)
	}
}
func TestNativeFilterFieldContract(t *testing.T) {
	for _, src := range []string{`<input x-filter-field label="名称">`, `<input x-filter-field id="name">`, `<button x-filter-field id="name" label="名称"></button>`, `<input x-filter-field x-field id="name" label="名称">`, `<input x-filter-field id="name" label="名称" sr-only="wrong">`} {
		if _, err := ExpandAdminSugar("invalid.html", src); err == nil {
			t.Errorf("应拒绝 %s", src)
		}
	}
}
