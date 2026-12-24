package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/ui"
)

func TestAdminSugarRegistryBuiltins(t *testing.T) {
	reg := AdminSugarRegistry()
	if reg == nil {
		t.Fatal("AdminSugarRegistry returned nil")
	}
	tags := reg.Tags()
	if len(tags) < 30 {
		t.Fatalf("expected built-in admin/ui sugar components, got %d: %v", len(tags), tags)
	}
	got, err := ExpandAdminSugar("/admin/product/products.html", `<div x-widget src="/admin/seo/widget" class="span-2" lines="3"></div>`)
	if err != nil {
		t.Fatalf("ExpandAdminSugar: %v", err)
	}
	for _, want := range []string{
		`{{import "/admin/partials/widget_shell.html"}}`,
		`className="span-2"`,
		`lines=3`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if _, err := ExpandAdminSugar("/admin/product/products.html", `<input x-search type="search" placehoder="oops">`); err == nil {
		t.Fatal("expected typo placehoder to fail strict validation")
	}

	// 审计确认的必填属性契约：缺失与静态空串均报错且定位到组件与属性。
	badCalls := []struct {
		src  string
		want string
	}{
		{`<input x-field>`, "id"},
		{`<input x-field id="f1">`, "label"},
		{`<input x-field id="" label="名称">`, "id"},
		{`<dialog x-modal></dialog>`, "id"},
		{`<dialog x-modal id="   "></dialog>`, "id"},
		{`<form x-write method="post"></form>`, "id"},
		{`<form x-write method="post" id="f1"></form>`, "action"},
		{`<form x-write method="post" id="f1" action=""></form>`, "action"},
		{`<form x-drawer method="post" id="d1"></form>`, "action"},
		{`<button x-bulk-btn type="submit"></button>`, "label"},
		{`<select x-select></select>`, "name"},
		{`<select x-multiselect multiple></select>`, "name"},
		{`<button x-hold-btn></button>`, "label"},
	}
	for _, tc := range badCalls {
		if _, err := ExpandAdminSugar("admin/probe.html", tc.src); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s 应因必填属性 %q 报错，实际 err=%v", tc.src, tc.want, err)
		}
	}
	// 容器态 <button x-hold-btn> 允许不传 label
	if _, err := ExpandAdminSugar("admin/probe.html", `<button x-hold-btn><span>按住删除</span></button>`); err != nil {
		t.Errorf("容器态 <button x-hold-btn> 不应要求 label，实际 err=%v", err)
	}
	// 动态表达式与 bare 共享属性应通过
	gotForm, err := ExpandAdminSugar("admin/probe.html", `<form x-write method="post" id="f1" :action=".SaveURL" bare></form>`)
	if err != nil {
		t.Fatalf("合法 <form x-write> 失败: %v", err)
	}
	if strings.Count(gotForm, "bare=true") != 2 {
		t.Errorf("bare 应同时传给 formOpen 与 formClose，实际:\n%s", gotForm)
	}
}

func TestNativeElementEnhancements(t *testing.T) {
	const ordinary = `<form method="get" action="/search"><input name="q" list="terms"><button>查询</button></form>`
	src := ordinary + `<form x-drawer method="post" id="upload" action="/files" enctype="multipart/form-data" :inert=".Locked" data-test="file"><input type="file" name="file"></form>`
	expanded, err := ExpandAdminSugar("native.html", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{ordinary, "drawerOpen(", "drawerClose(", `canAccess("/files", "POST")`, "multipart/form-data", ".Locked", " inert", "data-test"} {
		if !strings.Contains(expanded, want) {
			t.Errorf("缺少 %s，展开结果 %s", want, expanded)
		}
	}
	for _, invalid := range []string{
		`<x-form id="f" action="/save"></x-form>`, `<x-input />`, `<x-button></x-button>`,
		`<form x-write x-drawer method="post" action="/save" id="f"></form>`,
		`<form x-write :method=".Method" id="f" action="/save"></form>`,
		`<form x-write method="post" method="post" id="f" action="/save"></form>`,
		`<form x-write method="post" id="f" action="/save" :attrs=".Arbitrary"></form>`,
		`<a x-filter-reset x-resource href="/items"></a>`, `<input x-search type="password">`,
		`<x-search />`, `<x-tab panel="p" label="详情" />`,
	} {
		if _, err := ExpandAdminSugar("invalid.html", invalid); err == nil {
			t.Errorf("应拒绝 %s", invalid)
		}
	}
}

func TestNativeListShellDirectives(t *testing.T) {
	src := `<section x-list-filter><form></form></section>
<section x-list-card title="测试">
<template x-slot="actions"><button>新增</button></template>
<template x-slot="toolbar">工具栏</template>
<div x-empty>暂无数据</div>
<template x-slot="footer"><nav x-pagination :page=".Page" path="/items"></nav></template>
</section>`
	got, err := ExpandAdminSugar("native.html", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"listFilterOpen(", "listFilterClose(", "listCardOpen(", "listCardClose(", `slotOpen("actions")`, `slotOpen("toolbar")`, `slotOpen("footer")`, "paginationControl(page=(.Page)", "emptyStateOpen()", "emptyStateClose()"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
	for _, bad := range []string{`<x-list-filter></x-list-filter>`, `<x-list-card></x-list-card>`, `<x-pagination :page=".Page"/>`, `<x-empty></x-empty>`, `<section x-list-card x-list-filter></section>`, `<section x-list-filter><template x-slot="actions"></template></section>`, `<nav x-pagination></nav>`, `<nav x-pagination :page=".Page">内容</nav>`} {
		if _, err := ExpandAdminSugar("bad.html", bad); err == nil {
			t.Errorf("应拒绝 %s", bad)
		}
	}
}

func TestNativeFilterAndBulkBar(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/filter_controls.html", "admin/partials/bulk_bar.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	const src = `<select x-segmented name="stage" :options=".Choices" :value=".Stage">
<option value="x" :selected="false">额外</option></select>
<select x-multiselect multiple name="ids" :options=".Choices" :value=".Selected">
<option value="z" :selected=".Explicit">手动</option>
<option value="fixed" selected>常驻</option></select>
<div x-bulk-bar x-if=".Visible"><button>确认</button></div>
<div x-bulk-bar count="数量"></div>
<select x-segmented x-if="false" name="hidden"><option value="v">隐藏</option></select>
<select x-multiselect multiple x-if="false" name="hidden"></select>`
	tpl, err := set.Parse("filter.html", src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{"Choices": []string{"a", "b"}, "Stage": "a", "Selected": []string{"b"}, "Explicit": true, "Visible": true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`name="stage" value="a" checked`, `name="stage" value="x"><span>额外`, `id="flt-ids"`, `name="ids" value="b" checked`, `name="ids" value="z" checked`, `name="ids" value="fixed" checked`, `data-bulk-template="已选 {n} 项"`, `data-bulk-template="数量"`, `<button>确认</button>`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
	if strings.Count(got, " checked") != 4 || strings.Contains(got, "flt-hidden") || strings.Contains(got, `name="hidden"`) || strings.Contains(got, "x-bulk-bar") {
		t.Fatal(got)
	}
}

func TestNativeFilterElementContract(t *testing.T) {
	for _, attr := range []string{"multiple", `multiple=""`, `multiple="multiple"`} {
		if _, err := ExpandAdminSugar("filters.html", `<select x-multiselect name="ids" `+attr+`></select>`); err != nil {
			t.Error(attr, err)
		}
	}
	for _, attr := range []string{"", `multiple="false"`, `multiple="true"`, `multiple="{{.Enabled}}"`, `:multiple=".Enabled"`, "multiple multiple", `multiple :multiple=".Enabled"`, `multiple MULTIPLE=""`} {
		if _, err := ExpandAdminSugar("filters.html", `<select x-multiselect name="ids" `+attr+`></select>`); err == nil || !strings.Contains(err.Error(), "multiple") {
			t.Errorf("应因 multiple 拒绝 %q，实际 %v", attr, err)
		}
	}
	for _, bad := range []string{
		`<select x-segmented name="stage"><option checked>选项</option></select>`,
		`<select x-select name="stage"><option :checked=".Check">选项</option></select>`,
		`<x-multiselect name="ids"></x-multiselect>`, `<x-segmented name="state"></x-segmented>`, `<x-bulk-bar></x-bulk-bar>`,
		`<select name="ids" x-multiselect multiple />`, `<select x-segmented name="state" />`,
		`<select x-segmented multiple name="state"></select>`, `<div x-segmented name="state"></div>`,
		`<select x-multiselect x-segmented multiple name="ids"></select>`, `<select x-bulk-bar></select>`,
		`<select x-multiselect multiple name="ids"><option value="b" :checked=".Check">正文</option></select>`,
	} {
		if _, err := ExpandAdminSugar("filters.html", bad); err == nil {
			t.Errorf("应拒绝 %s", bad)
		}
	}
}

func TestAdminRequiresNativeHosts(t *testing.T) {
	reg := AdminSugarRegistry()
	for _, tag := range reg.Tags() {
		spec, ok := reg.Lookup(tag)
		if !ok || spec.Element == "" && len(spec.WrapElements) == 0 {
			t.Errorf("%s 未声明原生宿主", tag)
			continue
		}
		if _, err := ExpandAdminSugar("legacy.html", "<"+tag+"></"+tag+">"); err == nil || !strings.Contains(err.Error(), "未知或未注册") {
			t.Errorf("%s 不应再作为独立组件标签，实际 %v", tag, err)
		}
	}
}

func TestNativeHoldButtonAndInputs(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"ui/hold_button.jet", "ui/vernier_range.jet", "ui/reset_dot.jet"}), false, []string{"", ".jet"})
	set.AddGlobal("t", func(key, fallback string) string { return fallback })
	src := `<button x-hold-btn :label=".Label" type="submit" disabled></button>
<button x-hold-btn t="hold">按住</button>
<button x-hold-btn duration="320"><span>{{.Label}}</span></button>
<input x-vernier type="range" name="zoom">
<button x-reset-dot type="button" label="复位"></button>`
	tpl, err := set.Parse("native.jet", src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{"Label": "<删除>"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`<button type="submit"`, `disabled>&lt;删除&gt;</button>`, `>按住</button>`, `data-hold-confirm="320"><span>&lt;删除&gt;</span></button>`, `<input type="range"`, `name="zoom"`, `data-wb-reset-dot="1"`, `>复位</button>`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
	for _, bad := range []string{
		`<input x-vernier>`, `<input x-vernier type="text">`, `<button x-reset-dot type="submit"></button>`, `<button x-reset-dot></button>`,
		`<div x-widget src="/w" />`, `<button x-hold-btn label="按住" />`, `<button x-hold-btn label="按住" t="hold">按住</button>`, `<span x-count-ring max="10" />`, `<nav x-pagination :page=".Page" />`,
		`<span x-scan-ring></span>`, `<div x-count-ring></div>`, `<div x-modal id="m"></div>`,
	} {
		if _, err := ExpandAdminSugar("invalid.html", bad); err == nil {
			t.Errorf("应拒绝 %s", bad)
		}
	}
}

func TestBadgeTranslatedBody(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/badge_shell.html"}), false, []string{"", ".html"})
	calls := 0
	set.AddGlobal("t", func(key, fallback string) string { calls++; return "<" + key + ":" + fallback + ">" })
	src := `<span x-if="r.Status == 1" x-badge tone="success" t="discOn">启用</span>
<span x-if="r.Status != 1" x-badge tone="mute" t="discOff">停用</span>
<span x-badge tone="info"><strong>{{r.Status}}</strong></span>`
	tpl, err := set.Parse("badge.html", "{{r := .Row}}"+src)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Row": map[string]int{"Status": 1}}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if calls != 1 || !strings.Contains(got, `<span class="badge badge-success">&lt;discOn:启用&gt;</span>`) || strings.Contains(got, "discOff") || !strings.Contains(got, "<strong>1</strong>") {
		t.Errorf("取词 %d 次：%s", calls, got)
	}
	for _, body := range []string{"", "{{.Name}}", "<strong>启用</strong>"} {
		if _, err := ExpandAdminSugar("bad.html", `<span x-badge tone="success" t="discOn">`+body+`</span>`); err == nil {
			t.Errorf("未拒绝非法取词兜底 %q", body)
		}
	}
}
