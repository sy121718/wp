package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/ui"
)

func TestNativeControlsKeepFormSemantics(t *testing.T) {
	loader := NewFSLoader(ui.TemplatesFS(), []string{
		"admin/partials/date_range.html", "admin/partials/empty_state_shell.html",
		"admin/partials/form_shell.html", "admin/partials/csrf_field.html",
	})
	set := NewJetSetFromLoader(loader)
	set.AddGlobal("canAccess", func(path, method string) bool { return path == "/items" && method == "GET" })
	set.AddGlobal("t", func(key, fallback string) string { return "译" + fallback })
	tpl, err := set.Parse("controls.html", `
<form method="get">
    <div x-date-range>
        <label for="since">起</label><input type="date" id="since" name="since" :value=".From">
        <label for="until">止</label><input type="date" id="until" name="until" :value=".To">
        <input type="hidden" name="range" value="custom" data-wb-preset-value>
        <a :href=".Reset">重置</a>
    </div>
    <div x-date-range>
        <input type="date" name="createdFrom">
        <input type="date" name="createdTo">
    </div>
    <noscript><button type="submit">查询</button></noscript>
</form>
<div x-empty><p class="empty-title">{{.Text}}</p></div>
<div x-form-actions form="editor" cancel-href="/items" :allowed=".Allow"></div>
<div x-form-actions></div>
<div x-form-actions form="external" :save-label=".Text" :allowed=".Allow"></div>
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, allow := range []bool{false, true} {
		var out strings.Builder
		err := tpl.Execute(&out, nil, map[string]any{
			"From": "2026-01-01", "To": "2026-02-01", "Reset": "/items?x=1&y=2",
			"Text": "<b>空</b>", "Allow": allow,
		})
		if err != nil {
			t.Fatal(err)
		}
		s := out.String()
		for want, count := range map[string]int{
			`data-wb-daterange`: 2, `data-wb-placeholder="译选择日期区间"`: 2,
			`data-preset="today">译今天`: 2, `data-wb-preset-value`: 1,
			`<label for="since">起</label>`: 1, `name="since" value="2026-01-01"`: 1,
			`name="until" value="2026-02-01"`: 1, `href="/items?x=1&amp;y=2"`: 1,
			`<noscript><button type="submit">查询`: 1, `role="status"`: 1,
			`<p class="empty-title">&lt;b&gt;空&lt;/b&gt;</p>`: 1, `<b>空</b>`: 0,
			`href="/items">译取消`: 1, `x-date-range`: 0, `x-form-actions`: 0, `x-empty`: 0,
		} {
			if strings.Count(s, want) != count {
				t.Errorf("%q 应出现 %d 次，输出 %s", want, count, s)
			}
		}
		if strings.Contains(s, `form="editor"`) != allow || strings.Contains(s, `form="external"`) != allow || strings.Contains(s, "译保存") != allow || strings.Count(s, `data-requires-js`) != map[bool]int{false: 0, true: 2}[allow] {
			t.Errorf("授权为 %v 的操作条输出不符：%s", allow, s)
		}
	}
}

func TestNativeControlsRejectInvalidAttributes(t *testing.T) {
	for _, src := range []string{
		`<section x-date-range></section>`,
		`<div x-date-range from-name="since"></div>`,
		`<div x-form-actions alowed></div>`,
		`<div x-form-actions>重复内容</div>`,
		`<div x-empty x-date-range></div>`,
	} {
		if _, err := ExpandAdminSugar("controls.html", src); err == nil {
			t.Errorf("应拒绝 %s", src)
		}
	}
}
