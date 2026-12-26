package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/ui"
)

func TestFilterLinkAndOptionRendering(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/filter_controls.html", "admin/partials/form_field.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	calls := 0
	set.AddGlobal("readSelection", func() int { calls++; return 2 })
	const src = `<div x-filter-links name="stage" :url=".Base" :value="readSelection()" t:aria-label="stage|状态">
	<a value="" t="all">全部</a>
	<a x-for="item in .Choices" :value="item.ID">{{item.Label}}</a>
	<a x-if="false" value="hidden">隐藏</a>
	<a value="a&amp;b">A &amp; B</a>
</div>
<div x-filter-links name="stage" url="javascript:alert(1)" aria-label="状态"><a value="">全部</a></div>
<select x-segmented name="stage" :value="readSelection()">
	<option x-for="item in .Choices" :value="item.ID">{{t("stage", "状态")}} ({{item.Label}})</option>
</select>
<select x-multiselect multiple name="other" :value=".IDs">
	<option :value=".Code"><template x-switch=".Code"><template x-case="two">选中</template><template x-default>错误</template></template></option>
</select>
<select :value="readSelection()">
	<option x-for="item in .Choices" :value="item.ID" :disabled="item.ID == 1" data-extra="ok">{{item.Label}}</option>
</select>
<select x-filter-field id="field-a" name="field-a" label="状态" :value=".Selected">
	{{range _, item := .Choices}}<option :value="item.ID" t="two">二</option>{{end}}
</select>
<select x-field label="状态" id="field-b" :value=".Selected">
	<option value="2" t="second">第二</option>
</select>
<select multiple :value=".IDs"><optgroup label="选项"><option value="a&amp;b">甲乙</option><option value="two">二</option></optgroup></select>
<select><option value="2">普通</option></select>`
	tpl, err := set.Parse("filter.html", src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{
		"Base": "/list?project=3", "Selected": 2, "Code": "two", "IDs": []string{"two", "a&b"},
		"Choices": []map[string]any{{"ID": 1, "Label": "一"}, {"ID": 2, "Label": "<二>"}},
	}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{
		`<div class="filter-row" role="group" aria-label="状态">`,
		`href="/list?project=3&amp;stage=" class="btn btn-sm" aria-current="false">全部</a>`,
		`href="/list?project=3&amp;stage=2" class="btn btn-sm btn-primary" aria-current="page">&lt;二&gt;</a>`,
		`href="/list?project=3&amp;stage=a%26b" class="btn btn-sm" aria-current="false">A &amp; B</a>`,
		`href="#" class="btn btn-sm btn-primary" aria-current="page">全部</a>`,
		`name="stage" value="2" checked><span>状态 (&lt;二&gt;)</span>`,
		`name="other" value="two" checked><span class="wbms-option-label">选中</span>`,
		`<option value="2" data-extra="ok" selected>&lt;二&gt;</option>`,
		`<option value="2" selected>二</option>`,
		`<option value="2" selected>第二</option>`,
		`<option value="a&amp;b" selected>甲乙</option><option value="two" selected>二</option>`,
		`<select><option value="2">普通</option></select>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s", want)
		}
	}
	if calls != 3 || strings.Contains(got, "javascript:") || strings.Contains(got, "隐藏") || strings.Contains(got, "<template") || strings.Contains(got, "{{") || strings.Contains(got, "<select value=") {
		t.Errorf("父值调用 %d 次或非预期输出", calls)
	}
	if t.Failed() {
		t.Log(got)
	}
}

func TestFilterLinkAndOptionDiagnostics(t *testing.T) {
	for _, src := range []string{
		`<input x-checkbox-field type="text" label="发布">`,
		`<input x-checkbox-field type="checkbox">`,
		`<input x-checkbox-field type="checkbox" label="发布" data-show-if-field="mode">`,
		`<select x-filter-links name="status" url="/" aria-label="状态"></select>`,
		`<div x-filter-links name="status" aria-label="状态"></div>`,
		`<div x-filter-links name="status" url="/" aria-label="状态"><a>未提供值</a></div>`,
		`<div x-filter-links name="status" url="/" aria-label="状态"><a value="a" href="/other">重复链接</a></div>`,
		`<div x-filter-links name="status" url="/" aria-label="状态"><a value="a" :value=".A">重复值</a></div>`,
		`<div x-filter-links name="status" url="/" aria-label="状态"><option value="a">错误子项</option></div>`,
		`<select :value=".Status"><option value="a" selected>不能重复</option></select>`,
		`<select :value=".Status"><option value="a" :selected="true">不能重复</option></select>`,
		`<select :value=".Status"><option>缺少值</option></select>`,
	} {
		if _, err := ExpandAdminSugar("invalid.html", src); err == nil {
			t.Errorf("应拒绝 %s", src)
		}
	}
}

func TestNavigationLinksAndCheckboxField(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/filter_controls.html", "admin/partials/form_field.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	const src = `<div x-filter-links role="navigation" name="category" url="/list?project=3" value="product" aria-label="分类">
	<a value="">全部</a>
	<a value="product">商品</a>
	<a x-if=".Extra" :href=".Link">邮件</a>
</div>
<input x-checkbox-field type="checkbox" wide name="published" value="1" :checked=".Extra" t:label="publish|发布" t:help="hint|操作提示" data-show-if-field="mode" data-show-if-value="advanced" :field-hidden="!.Extra">`
	tpl, err := set.Parse("navigation.html", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, extra := range []bool{false, true} {
		var out strings.Builder
		if err := tpl.Execute(&out, nil, map[string]any{"Extra": extra, "Link": "/mail?x=1&y=2"}); err != nil {
			t.Fatal(err)
		}
		got := strings.Join(strings.Fields(out.String()), " ")
		for _, want := range []string{
			`class="tab-bar" role="navigation" aria-label="分类"`,
			`href="/list?project=3" class="btn btn-sm btn-ghost" aria-current="false">全部`,
			`href="/list?project=3&amp;category=product" class="btn btn-sm btn-primary" aria-current="page">商品`,
			`class="form-field form-field--wide" data-show-if-field="mode" data-show-if-value="advanced"`,
			`<label class="checkbox"><input type="checkbox" name="published" value="1"`,
			`发布</label> <p class="hint">操作提示</p>`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("缺少 %q，输出 %s", want, got)
			}
		}
		if strings.Contains(got, `href="/mail?x=1&amp;y=2">邮件`) != extra || strings.Contains(got, " checked") != extra || strings.Contains(got, " hidden") == extra {
			t.Errorf("链接可见性或复选框状态异常 %s", got)
		}
	}
}
