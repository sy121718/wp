package engine

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func testSugarRegistry(t *testing.T) *SugarRegistry {
	t.Helper()
	reg, err := NewSugarRegistry([]SugarComponent{
		{
			Tag: "x-search", Element: "input",
			Import: "/admin/partials/filter_controls.html",
			Kind:   SugarLeaf,
			Block:  "searchField",
			Props:  []string{"id", "name", "value", "placeholder", "ariaLabel", "label", "btnMode", "debounce"},
		},
		{
			Tag: "x-filter-reset", Element: "a",
			Import:   "/admin/partials/filter_controls.html",
			Kind:     SugarLeaf,
			Block:    "filterReset",
			Props:    []string{"href", "active"},
			Required: []string{"href"},
		},
		{
			Tag: "x-segmented", Element: "select",
			Import:      "/admin/partials/filter_controls.html",
			Kind:        SugarPair,
			Block:       "segmentedOpen",
			CloseBlock:  "segmentedClose",
			Props:       []string{"label", "ariaLabel"},
			OptionKind:  "segmented",
			OptionProps: []string{"name", "value", "options"},
		},
		{
			Tag: "x-multiselect", Element: "select", FixedAttr: "multiple", FixedValue: "multiple",
			Import:         "/admin/partials/filter_controls.html",
			Kind:           SugarPair,
			Block:          "multiFilterOpen",
			CloseBlock:     "multiFilterClose",
			Props:          []string{"id", "label", "placeholder", "searchPlaceholder", "searchable", "threshold", "debounce"},
			AutoIDPrefix:   "flt-",
			OptionKind:     "multiselect",
			OptionNilEmpty: true,
			OptionProps:    []string{"name", "value", "options"},
		},
		{
			Tag: "x-list-filter", Element: "section",
			Import:     "/admin/partials/list_shell.html",
			Kind:       SugarPair,
			Block:      "listFilterOpen",
			CloseBlock: "listFilterClose",
		},
		{
			Tag: "x-list-card", Element: "section",
			Import:     "/admin/partials/list_shell.html",
			Kind:       SugarPair,
			Block:      "listCardOpen",
			CloseBlock: "listCardClose",
			OpenSuffix: "{{yield listCardTools()}}{{yield listCardHeadClose()}}",
			Props:      []string{"title"},
			Slots: []SugarSlotSpec{
				{Name: "actions", Placement: SlotBeforeOpen},
				{Name: "toolbar", Placement: SlotAfterOpen},
				{Name: "footer", Placement: SlotBeforeClose},
			},
		},
		{
			Tag: "x-card", Element: "section",
			Import:     "/admin/partials/card_shell.html",
			Kind:       SugarPair,
			Block:      "cardOpen",
			CloseBlock: "cardClose",
			Props:      []string{"title", "hint"},
			Slots: []SugarSlotSpec{
				{Name: "header", Placement: SlotBeforeOpen},
				{Name: "actions", Placement: SlotBeforeOpen},
				{Name: "footer", Placement: SlotBeforeClose},
			},
		},
		{
			Tag: "x-widget", Element: "div",
			Import:   "/admin/partials/widget_shell.html",
			Kind:     SugarLeaf,
			Block:    "widgetSlot",
			Props:    []string{"src", "id", "trigger", "swap", "lines", "includeSel", "className", "retryLabel", "authz"},
			Required: []string{"src"},
			Aliases: map[string]string{
				"class":   "className",
				"include": "includeSel",
			},
			IntProps: []string{"lines"},
			Forbidden: map[string]string{
				"perm": `不按权限码鉴权，请省略（默认校验 src 路径）或使用 authz="/api/..." 指定权限路径`,
			},
			Defaults: map[string]string{
				"retryLabel": `t("wbEditorRetry", "重试")`,
			},
		},
	})
	if err != nil {
		t.Fatalf("NewSugarRegistry: %v", err)
	}
	return reg
}

func TestCoalesceMissingMapKeyAndUnsetVar(t *testing.T) {
	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `[{{ .SessionsAction ?? "/admin/ai/sessions" }}][{{ .Nested.Missing ?? "fallback" }}][{{ unsetLocal ?? 7 }}][{{ .Map["absent"] ?? "ok" }}][{{ .FalseVal ?? true }}][{{ .ZeroVal ?? 9 }}][{{ .EmptyStr ?? "nonempty" }}]`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	data := map[string]any{
		"Nested":   map[string]any{},
		"Map":      map[string]string{"present": "v"},
		"FalseVal": false,
		"ZeroVal":  0,
		"EmptyStr": "",
	}
	if err := tpl.Execute(&out, nil, data); err != nil {
		t.Fatalf("Execute failed on missing map key: %v", err)
	}
	if got, want := out.String(), `[/admin/ai/sessions][fallback][7][ok][false][0][]`; got != want {
		t.Fatalf("coalesce mismatch: got=%q want=%q", got, want)
	}
}

func TestCoalesceStructFieldTypoStillErrors(t *testing.T) {
	type pageResp struct {
		SessionsAction string
	}
	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `{{ .SessionActonTypo ?? "/default" }}`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, pageResp{SessionsAction: "/ok"}); err == nil {
		t.Fatal("expected struct field typo to report runtime error, got nil")
	}
}

func TestRangeContextBindingTwoVarVsImplicit(t *testing.T) {
	type row struct{ Name string }
	type vm struct {
		Outer string
		Rows  []row
	}
	loader := NewInMemLoader()
	loader.Set("t", `two:[{{range _, r := .Rows}}{{r.Name}}@{{.Outer}};{{end}}] implicit:[{{range .Rows}}{{.Name}};{{end}}]`)
	set := NewSet(loader)
	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, vm{Outer: "TOP", Rows: []row{{Name: "A"}, {Name: "B"}}}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := `two:[A@TOP;B@TOP;] implicit:[A;B;]`
	if got := out.String(); got != want {
		t.Fatalf("range context mismatch: got=%q want=%q", got, want)
	}
}

func TestTagSugarFilterBarAndSlots(t *testing.T) {
	reg := testSugarRegistry(t)
	loader := NewInMemLoader()
	loader.Set("/admin/partials/filter_controls.html", `
{{block searchField(id="", name="keyword", value="", placeholder="", ariaLabel="", label="", btnMode="none", debounce="800")}}<input type="search" name="{{name}}" value="{{value}}" placeholder="{{placeholder}}">{{end}}
{{block segmentedOpen(label="", ariaLabel="")}}<div class="seg" aria-label="{{label}}">{{end}}
{{block segmentedOpt(name, value, label, checked=false)}}<input type="radio" name="{{name}}" value="{{value}}"{{if checked}} checked{{end}}><span>{{label}}</span>{{end}}
{{block segmentedClose()}}</div>{{end}}
{{block multiFilterOpen(id, label="", placeholder="", searchPlaceholder="", searchable="auto", threshold="4", debounce="800")}}<div id="{{id}}" data-label="{{label}}" data-ph="{{placeholder}}">{{end}}
{{block multiFilterOpt(name, value, label, checked=false)}}<input type="checkbox" name="{{name}}" value="{{value}}"{{if checked}} checked{{end}}><b>{{label}}</b>{{end}}
{{block multiFilterClose()}}</div>{{end}}
{{block filterReset(href, active=false)}}<a href="{{safeURL(href)}}"{{if !active}} hidden{{end}}>reset</a>{{end}}
`)
	loader.Set("/admin/partials/list_shell.html", `
{{block listFilterOpen()}}<section class="flt">{{end}}
{{block listFilterClose()}}</section>{{end}}
{{block listCardOpen(title="")}}<section class="lst"><div class="acts">{{if hasSlot("actions")}}{{yieldSlot("actions")}}{{end}}{{end}}
{{block listCardTools()}}<span class="tools"></span>{{end}}
{{block listCardHeadClose()}}</div>{{end}}
{{block listCardClose()}}{{if hasSlot("footer")}}<footer>{{yieldSlot("footer")}}</footer>{{end}}</section>{{end}}
`)

	pageSrc := `<section x-list-filter>
<input x-search name="keyword" :value="f.Keyword" t:placeholder="aiSessSearchPh|搜索标题" />
<select x-segmented name="status" :value="f.Status" t:label="aiSessColStatus|状态">
    <option value="-1" t="aiSessStatusAll">全部状态</option>
    <option value="1"  t="aiSessStActive">进行中</option>
</select>
<select x-multiselect multiple name="provider" :options=".Providers" :value="f.ProviderKeys"
               t:label="aiSessColProv|供应商" t:placeholder="aiSessAllProv|全部供应商"></select>
<select x-multiselect multiple x-if="!.MineOnly" name="user" :options=".Creators" :value="f.CreateBys"
               t:label="aiSessUser|创建人" t:placeholder="aiSessAllUser|全部创建人"></select>
<a x-filter-reset :href='.SessionsAction ?? "/admin/ai/sessions"' :active="f.HasFilter"></a>
</section>
<section x-list-card>
    <template x-slot='actions'>
        <a x-if="!.MineOnly" :href=".OverviewURL" t="aiOverviewLink">用量概览</a>
    </template>
    <table><tr><th t="aiSessColTitle">标题</th></tr></table>
</section>`

	expanded, err := ExpandSugar("admin/ai/sessions.html", pageSrc, reg)
	if err != nil {
		t.Fatalf("ExpandSugar: %v", err)
	}
	if gotNL, wantNL := strings.Count(expanded, "\n"), strings.Count(pageSrc, "\n"); gotNL != wantNL {
		t.Fatalf("newline preservation broken: got=%d want=%d\nexpanded:\n%s", gotNL, wantNL, expanded)
	}

	set := NewSet(loader, WithSugarRegistry(reg))
	set.AddGlobal("safeURL", func(s string) string {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "javascript:") {
			return "#"
		}
		return s
	})
	vars := make(VarMap)
	vars.Set("t", func(key, fallback string) string {
		if key == "aiOverviewLink" {
			return `概览</a><script>alert(1)</script>`
		}
		return fallback
	})

	type creator struct {
		ID   int64
		Name string
	}
	type filter struct {
		Keyword      string
		Status       int
		ProviderKeys []string
		CreateBys    []int64
		HasFilter    bool
	}
	vars.Set("f", filter{
		Keyword:      "chat",
		Status:       -1,
		ProviderKeys: []string{"openai"},
		CreateBys:    []int64{42},
		HasFilter:    true,
	})
	data := struct {
		MineOnly       bool
		SessionsAction string
		OverviewURL    string
		Providers      []string
		Creators       []creator
	}{
		MineOnly:       false,
		SessionsAction: "/admin/ai/sessions",
		OverviewURL:    "javascript:alert(1)",
		Providers:      []string{"openai", "claude"},
		Creators:       []creator{{ID: 42, Name: "张工"}},
	}

	loader.Set("/admin/ai/sessions.html", pageSrc)
	tpl, err := set.GetTemplate("/admin/ai/sessions.html")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, vars, data); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	html := out.String()
	for _, must := range []string{
		`value="chat"`,
		`placeholder="搜索标题"`,
		`value="-1" checked><span>全部状态</span>`,
		`id="flt-provider"`,
		`name="provider" value="openai" checked`,
		`name="user" value="42" checked><b>张工</b>`,
		`href="#"`,
		`&lt;script&gt;alert(1)&lt;/script&gt;`,
		`<th>标题</th>`,
	} {
		if !strings.Contains(html, must) {
			t.Fatalf("missing expected fragment %q in output:\n%s", must, html)
		}
	}
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Fatalf("XSS payload was not escaped inside <template x-slot='actions'>:\n%s", html)
	}
}

func TestTagSugarStrictAttributeValidationAndLines(t *testing.T) {
	reg := testSugarRegistry(t)
	cases := []struct {
		name     string
		file     string
		src      string
		wantLine int
		wantSubs []string
	}{
		{
			name:     "unknown attribute typo placehoder on x-search",
			file:     "admin/list.html",
			src:      "<div>\n<input x-search\n  name=\"q\"\n  placehoder=\"bad\" />\n</div>",
			wantLine: 4,
			wantSubs: []string{"<input x-search>", "placehoder"},
		},
		{
			name:     "duplicate attribute name on x-search",
			file:     "admin/list.html",
			src:      "<input x-search name=\"a\" name=\"b\" />",
			wantLine: 1,
			wantSubs: []string{"<input x-search>", "name"},
		},
		{
			name:     "static value and dynamic :value conflict",
			file:     "admin/list.html",
			src:      "<input x-search\n  value=\"a\"\n  :value=\".B\" />",
			wantLine: 3,
			wantSubs: []string{"<input x-search>", ":value", "value"},
		},
		{
			name:     "static placeholder and t:placeholder conflict",
			file:     "admin/list.html",
			src:      "<input x-search placeholder=\"a\" t:placeholder=\"k|fb\" />",
			wantLine: 1,
			wantSubs: []string{"<input x-search>", "t:placeholder", "placeholder"},
		},
		{
			name:     "normalized aria-label and ariaLabel conflict",
			file:     "admin/list.html",
			src:      "<input x-search aria-label=\"a\" ariaLabel=\"b\" />",
			wantLine: 1,
			wantSubs: []string{"<input x-search>", "ariaLabel", "aria-label"},
		},
		{
			name:     "alias conflict class and className on x-widget",
			file:     "admin/dash.html",
			src:      "<div x-widget src=\"/w\"\n  class=\"a\"\n  className=\"b\"></div>",
			wantLine: 3,
			wantSubs: []string{"<div x-widget>", "className", "class"},
		},
		{
			name:     "alias conflict include and include-sel on x-widget",
			file:     "admin/dash.html",
			src:      "<div x-widget src=\"/w\" include=\"#a\" include-sel=\"#b\"></div>",
			wantLine: 1,
			wantSubs: []string{"<div x-widget>", "include-sel", "include"},
		},
		{
			name:     "empty dynamic expression",
			file:     "admin/list.html",
			src:      "line1\n<input x-search :value=\"   \" />",
			wantLine: 2,
			wantSubs: []string{"<input x-search>", ":value"},
		},
		{
			name:     "missing required href on x-filter-reset",
			file:     "admin/list.html",
			src:      "a\nb\n<a x-filter-reset :active=\"true\"></a>",
			wantLine: 3,
			wantSubs: []string{"<a x-filter-reset>", "href"},
		},
		{
			name:     "unsupported t= on leaf component",
			file:     "admin/list.html",
			src:      "<input x-search t=\"k\">",
			wantLine: 1,
			wantSubs: []string{"<input x-search>", "t"},
		},
		{
			name:     "duplicate named slot reports line",
			file:     "admin/list.html",
			src:      "<section x-card title=\"a\">\n<template x-slot='actions'>1</template>\n<template x-slot='actions'>2</template>\n</section>",
			wantLine: 3,
			wantSubs: []string{"<section>", "actions"},
		},
		{
			name:     "unknown named slot reports line",
			file:     "admin/list.html",
			src:      "<section x-card title=\"a\">\n<template x-slot='bogus'>1</template>\n</section>",
			wantLine: 2,
			wantSubs: []string{"<section>", "bogus"},
		},
		{
			name:     "error after slot preserves exact original line",
			file:     "admin/list.html",
			src:      "<section x-card title=\"a\">\n<template x-slot='actions'>\n  <span>ok</span>\n</template>\n<input x-search placehoder=\"x\" />\n</section>",
			wantLine: 5,
			wantSubs: []string{"<input x-search>", "placehoder"},
		},
		{
			name:     "normal html duplicate static and dynamic attr rejected",
			file:     "admin/page.html",
			src:      "<input\n  value=\"a\"\n  :value=\".B\" />",
			wantLine: 3,
			wantSubs: []string{"<input>", ":value", "value"},
		},
		{
			name:     "normal html duplicate static and t:attr rejected",
			file:     "admin/page.html",
			src:      "<input placeholder=\"a\" t:placeholder=\"k|fb\" />",
			wantLine: 1,
			wantSubs: []string{"<input>", "t:placeholder", "placeholder"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ExpandSugar(tc.file, tc.src, reg)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			var te *TemplateError
			if !errors.As(err, &te) {
				t.Fatalf("expected *TemplateError, got %T: %v", err, err)
			}
			if te.Template != tc.file || te.Line != tc.wantLine {
				t.Fatalf("location mismatch: got %s:%d, want %s:%d (err=%v)", te.Template, te.Line, tc.file, tc.wantLine, err)
			}
			msg := err.Error()
			for _, sub := range tc.wantSubs {
				if !strings.Contains(msg, sub) {
					t.Fatalf("error %q missing %q", msg, sub)
				}
			}
		})
	}
}

func TestTagSugarNormalHTMLAndScriptNotFalsePositive(t *testing.T) {
	reg := testSugarRegistry(t)
	src := `<!-- <x-fake bogus="1"> -->
{* <input x-search placehoder="1" /> import "/admin/partials/list_shell.html" *}
<div data-custom="v" aria-live="polite" :data-id=".ID">ok</div>
<script>
const tpl = '<input x-search placehoder="1" /> {{import "/admin/partials/filter_controls.html"}}';
</script>
<a
:href=".URL">go</a>`
	got, err := ExpandSugar("/admin/safe.html", src, reg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, `href="{{ safeURL((.URL)) }}"`) {
		t.Fatalf("expected newline-prefixed :href to expand:\n%s", got)
	}
	if !strings.Contains(got, `data-custom="v"`) {
		t.Fatalf("expected custom HTML attr preserved:\n%s", got)
	}
	if strings.Count(got, "\n") != strings.Count(src, "\n") {
		t.Fatalf("line count changed: got=%d want=%d", strings.Count(got, "\n"), strings.Count(src, "\n"))
	}
}

func TestTagSugarImportDedupUsesRealTopLevelDeclarations(t *testing.T) {
	reg := testSugarRegistry(t)

	t.Run("relative import resolves to canonical target and deduplicates", func(t *testing.T) {
		src := "{{extends \"../layout.html\"}}\n{{import \"../partials/list_shell.html\"}}\n<section x-list-card></section>"
		got, err := ExpandSugar("/admin/product/products.html", src, reg)
		if err != nil {
			t.Fatalf("ExpandSugar: %v", err)
		}
		if strings.Count(got, "list_shell.html") != 1 {
			t.Fatalf("expected single list_shell import, got:\n%s", got)
		}
	})

	t.Run("different directory with same basename does NOT suppress auto-import", func(t *testing.T) {
		src := "{{extends \"../layout.html\"}}\n{{import \"../other/list_shell.html\"}}\n<section x-list-card></section>"
		got, err := ExpandSugar("/admin/product/products.html", src, reg)
		if err != nil {
			t.Fatalf("ExpandSugar: %v", err)
		}
		if !strings.Contains(got, `{{import "/admin/partials/list_shell.html"}}`) {
			t.Fatalf("expected auto-import for canonical /admin/partials/list_shell.html:\n%s", got)
		}
		if !strings.Contains(got, `{{import "../other/list_shell.html"}}`) {
			t.Fatalf("expected original import preserved:\n%s", got)
		}
		// 保持 extends 在所有 import 之前，且原手工 import 顺序在前
		extIdx := strings.Index(got, "extends")
		otherIdx := strings.Index(got, "../other/list_shell.html")
		autoIdx := strings.Index(got, "/admin/partials/list_shell.html")
		if !(extIdx < otherIdx && otherIdx < autoIdx) {
			t.Fatalf("import order broken: ext=%d other=%d auto=%d\n%s", extIdx, otherIdx, autoIdx, got)
		}
	})

	t.Run("comment and literal text mentioning import do NOT suppress auto-import", func(t *testing.T) {
		src := "{* {{import \"/admin/partials/list_shell.html\"}} *}\n<p>import \"list_shell.html\"</p>\n<section x-list-card></section>"
		got, err := ExpandSugar("/admin/frag.html", src, reg)
		if err != nil {
			t.Fatalf("ExpandSugar: %v", err)
		}
		if !strings.Contains(got, `{{import "/admin/partials/list_shell.html"}}`) {
			t.Fatalf("expected auto-import despite comment/text literal:\n%s", got)
		}
		if strings.Count(got, "\n") != strings.Count(src, "\n") {
			t.Fatalf("line count changed: got=%d want=%d", strings.Count(got, "\n"), strings.Count(src, "\n"))
		}
	})
}

func TestSugarRegistryVariants(t *testing.T) {
	base := SugarComponent{Tag: "x-demo", WrapElements: []string{"input"}, Import: "/demo.html", Kind: SugarPair, Block: "open", CloseBlock: "close"}
	marker := base
	marker.VariantAttr = "compact"
	fixed := SugarComponent{Tag: base.Tag, Element: "input", Import: base.Import, Block: "fixed", VariantAttr: "type", FixedAttr: "type", FixedValue: "text"}
	invalid := fixed
	invalid.VariantAttr = "name"
	for _, defs := range [][]SugarComponent{{marker}, {base, marker, marker}, {base, invalid}} {
		if _, err := NewSugarRegistry(defs); err == nil {
			t.Errorf("应拒绝形态声明 %+v", defs)
		}
	}
	reg, err := NewSugarRegistry([]SugarComponent{base, marker, fixed})
	if err != nil {
		t.Fatal(err)
	}
	if tags := reg.Tags(); len(tags) != 1 || tags[0] != base.Tag {
		t.Fatalf("形态不应额外注册标签：%v", tags)
	}
	if _, err := ExpandSugar("page.html", "\n"+`<input type="text" compact x-demo>`, reg); err == nil || !strings.Contains(err.Error(), "page.html:2") {
		t.Fatalf("冲突应定位到属性所在行：%v", err)
	}
}

func TestSugarRegistryValidationAndSetIsolation(t *testing.T) {
	if _, err := NewSugarRegistry([]SugarComponent{
		{Tag: "x-wrap", Import: "/a.html", Kind: SugarPair, Block: "open", CloseBlock: "close", AllowBodyT: true},
	}); err == nil || !strings.Contains(err.Error(), "x-wrap") {
		t.Fatalf("容器指令不能声明叶子组件的正文取词，实际 %v", err)
	}

	if _, err := NewSugarRegistry([]SugarComponent{
		{Tag: "x-dup", Import: "/a.html", Kind: SugarLeaf, Block: "a"},
		{Tag: "x-dup", Import: "/b.html", Kind: SugarLeaf, Block: "b"},
	}); err == nil || !strings.Contains(err.Error(), "x-dup") {
		t.Fatalf("expected duplicate tag error naming x-dup, got %v", err)
	}

	regA, err := NewSugarRegistry([]SugarComponent{
		{
			Tag:        "x-demo",
			Import:     "/parts/demo.html",
			Kind:       SugarPair,
			Block:      "demoOpen",
			CloseBlock: "demoClose",
			Props:      []string{"title"},
			Slots:      []SugarSlotSpec{{Name: "badge", Placement: SlotBeforeOpen}},
		},
	})
	if err != nil {
		t.Fatalf("NewSugarRegistry regA: %v", err)
	}
	loader := NewInMemLoader()
	loader.Set("/parts/demo.html", `{{block demoOpen(title="")}}<div class="d"><h3>{{title}}</h3>{{if hasSlot("badge")}}<span>{{yieldSlot("badge")}}</span>{{end}}{{end}}{{block demoClose()}}</div>{{end}}`)
	loader.Set("/page.html", `<x-demo title="outer"><template x-slot='badge'>B1</template><x-demo title="inner"><template x-slot='badge'>B2</template>{{.Msg}}</x-demo></x-demo>`)

	setA := NewSet(loader, WithSugarRegistry(regA))
	setB := NewSet(loader) // 无注册表

	if _, err := setB.GetTemplate("/page.html"); err == nil {
		t.Fatal("expected set without registry to reject <x-demo>")
	}
	tpl, err := setA.GetTemplate("/page.html")
	if err != nil {
		t.Fatalf("setA GetTemplate: %v", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			msg := fmt.Sprintf("msg-%d", id)
			var out strings.Builder
			if err := tpl.Execute(&out, nil, map[string]any{"Msg": msg}); err != nil {
				errCh <- err
				return
			}
			got := out.String()
			for _, want := range []string{"<h3>outer</h3><span>B1</span>", "<h3>inner</h3><span>B2</span>", msg} {
				if !strings.Contains(got, want) {
					errCh <- fmt.Errorf("id=%d missing %q in %q", id, want, got)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func TestTagSugarCompileErrorsAndLineAccuracy(t *testing.T) {
	reg := testSugarRegistry(t)
	t.Run("unclosed component tag reports exact opening line", func(t *testing.T) {
		src := "line1\nline2\n<section x-card title=\"a\">\n<div>ok</div>"
		_, err := ExpandSugar("probe.html", src, reg)
		if err == nil {
			t.Fatal("expected unclosed <section x-card> error")
		}
		var te *TemplateError
		if !errors.As(err, &te) || te.Line != 3 {
			t.Fatalf("expected TemplateError on line 3, got %T %v", err, err)
		}
	})

	t.Run("bad t:attr format reports exact attribute line", func(t *testing.T) {
		src := "<div\n  class=\"a\"\n  t:title=\"missingPipe\">\n</div>"
		_, err := ExpandSugar("probe.html", src, reg)
		if err == nil {
			t.Fatal("expected invalid t:title error")
		}
		var te *TemplateError
		if !errors.As(err, &te) || te.Line != 3 {
			t.Fatalf("expected TemplateError on line 3, got %T %v", err, err)
		}
	})

	t.Run("unknown x-component rejected at compile time", func(t *testing.T) {
		_, err := ExpandSugar("probe.html", "<x-nonexistent />", reg)
		if err == nil {
			t.Fatal("expected unknown component error")
		}
	})

	t.Run("jet expression syntax error after multiline x-tag preserves line number", func(t *testing.T) {
		loader := NewInMemLoader()
		loader.Set("/admin/partials/filter_controls.html", `{{block searchField(id="", name="keyword", value="", placeholder="", ariaLabel="", label="", btnMode="none", debounce="800")}}{{end}}`)
		src := strings.Join([]string{
			`<div>`,
			`<input x-search name="k"`,
			`          :value=".K"`,
			`          placeholder="p" />`,
			`{{ if }}`,
			`</div>`,
		}, "\n")
		loader.Set("/page.html", src)
		set := NewSet(loader, WithSugarRegistry(reg))
		_, err := set.GetTemplate("/page.html")
		if err == nil {
			t.Fatal("expected syntax error on line 5")
		}
		var te *TemplateError
		if !errors.As(err, &te) || te.Line != 5 {
			t.Fatalf("expected syntax error at line 5, got %v", fmt.Sprintf("%+v", err))
		}
	})
}

func TestXWidgetSugarExpansionAndErrors(t *testing.T) {
	reg := testSugarRegistry(t)
	t.Run("minimal div x-widget", func(t *testing.T) {
		got, err := ExpandSugar("/admin/dashboard.html", `<div x-widget src="/admin/orders/widgets/recent"></div>`, reg)
		if err != nil {
			t.Fatalf("ExpandSugar: %v", err)
		}
		for _, want := range []string{
			`{{import "/admin/partials/widget_shell.html"}}`,
			`{{yield widgetSlot(src="/admin/orders/widgets/recent", retryLabel=t("wbEditorRetry", "重试"))}}`,
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("missing %q in:\n%s", want, got)
			}
		}
	})

	t.Run("full options with dynamic :src, lines integer, authz and x-if preserve newlines", func(t *testing.T) {
		src := strings.Join([]string{
			`<div x-widget`,
			`  :src=".RecentOrdersURL"`,
			`  trigger="intersect once"`,
			`  lines="4"`,
			`  include="#date-filter"`,
			`  class="span-2"`,
			`  authz="/api/order/overview"`,
			`  x-if=".ShowOrders"`,
			`></div>`,
		}, "\n")
		got, err := ExpandSugar("/admin/dashboard.html", src, reg)
		if err != nil {
			t.Fatalf("ExpandSugar: %v", err)
		}
		if strings.Count(got, "\n") != strings.Count(src, "\n") {
			t.Fatalf("newline mismatch: want %d, got %d\n%s", strings.Count(src, "\n"), strings.Count(got, "\n"), got)
		}
		for _, want := range []string{
			`{{import "/admin/partials/widget_shell.html"}}`,
			`.ShowOrders)}}{{yield widgetSlot(`,
			`src=(.RecentOrdersURL)`,
			`trigger="intersect once"`,
			`lines=4`,
			`includeSel="#date-filter"`,
			`className="span-2"`,
			`authz="/api/order/overview"`,
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("missing %q in:\n%s", want, got)
			}
		}
	})

	t.Run("missing src, non-empty body, or deprecated perm attribute fails at compile time", func(t *testing.T) {
		if _, err := ExpandSugar("probe.html", `<div x-widget trigger="load"></div>`, reg); err == nil {
			t.Fatal("expected error when src is missing")
		}
		if _, err := ExpandSugar("probe.html", `<div x-widget src="/x">inner</div>`, reg); err == nil {
			t.Fatal("expected error when body is non-empty")
		}
		if _, err := ExpandSugar("probe.html", `<div x-widget src="/x" perm="order.view"></div>`, reg); err == nil {
			t.Fatal("expected error when perm attribute is used on x-widget")
		}
	})
}

func TestConditionalSlotsRenderActualHTML(t *testing.T) {
	reg, err := NewSugarRegistry([]SugarComponent{
		{
			Tag: "x-table", Element: "table",
			Import:     "/parts/table.html",
			Kind:       SugarPair,
			Block:      "tableOpen",
			CloseBlock: "tableClose",
			OpenSuffix: "{{yield tableHeadClose()}}",
			Props:      []string{"id"},
			Slots: []SugarSlotSpec{
				{Name: "head", Placement: SlotAfterOpen},
			},
		},
		{
			Tag: "x-panel", Element: "section",
			Import:     "/parts/panel.html",
			Kind:       SugarPair,
			Block:      "panelOpen",
			CloseBlock: "panelClose",
			Props:      []string{"id"},
			Required:   []string{"id"},
			Slots: []SugarSlotSpec{
				{Name: "header", Placement: SlotBeforeOpen},
				{Name: "footer", Placement: SlotBeforeClose},
			},
		},
	})
	if err != nil {
		t.Fatalf("NewSugarRegistry: %v", err)
	}
	loader := NewInMemLoader()
	loader.Set("/parts/table.html", `{{block tableOpen(id="")}}<table id="{{id}}"><thead><tr>{{end}}{{block tableHeadClose()}}{{if hasSlot("head")}}{{yieldSlot("head")}}{{end}}</tr></thead><tbody>{{end}}{{block tableClose()}}</tbody></table>{{end}}`)
	loader.Set("/parts/panel.html", `{{block panelOpen(id)}}<section id="{{id}}"><header>{{if hasSlot("header")}}{{yieldSlot("header")}}{{end}}</header><main>{{end}}{{block panelClose()}}</main><footer>{{if hasSlot("footer")}}{{yieldSlot("footer")}}{{end}}</footer></section>{{end}}`)
	loader.Set("/page.html", `<table x-table id="t1"><template x-slot='head' x-if="true"><th>HEAD1</th></template><tr><td>R1</td></tr></table>
<table x-table id="t2"><template x-slot='head' x-if="false"><th>HEAD2</th></template><tr><td>R2</td></tr></table>
<table x-table id="t3"><template x-slot='head' x-if=".ShowHead"><th>HEAD3</th></template><tr><td>R3</td></tr></table>
<section x-panel id="m1"><template x-slot='header'>H1</template><p>BODY</p><template x-slot='footer' x-if=".ShowFoot"><button>OK</button></template></section>`)

	set := NewSet(loader, WithSugarRegistry(reg))
	tpl, err := set.GetTemplate("/page.html")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			show := idx%2 == 0
			var out strings.Builder
			if err := tpl.Execute(&out, nil, map[string]any{"ShowHead": show, "ShowFoot": show}); err != nil {
				errCh <- err
				return
			}
			got := out.String()
			if !strings.Contains(got, `<th>HEAD1</th>`) {
				errCh <- fmt.Errorf("idx=%d missing HEAD1: %s", idx, got)
			}
			if strings.Contains(got, `HEAD2`) {
				errCh <- fmt.Errorf("idx=%d unexpected HEAD2: %s", idx, got)
			}
			if strings.Contains(got, `HEAD3`) != show {
				errCh <- fmt.Errorf("idx=%d HEAD3 mismatch (show=%v): %s", idx, show, got)
			}
			if strings.Contains(got, `<button>OK</button>`) != show {
				errCh <- fmt.Errorf("idx=%d panel foot mismatch (show=%v): %s", idx, show, got)
			}
			if !strings.Contains(got, `<header>H1</header><main><p>BODY</p></main><footer>`) {
				errCh <- fmt.Errorf("idx=%d panel body/slots broken: %s", idx, got)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func TestAutoImportRespectsLoaderExtensionsAndTrimDelims(t *testing.T) {
	reg := testSugarRegistry(t)
	loader := NewInMemLoader()
	loader.Set("/admin/partials/list_shell.html", `{{block listCardOpen(title="")}}{{end}}{{block listCardTools()}}{{end}}{{block listCardHeadClose()}}{{end}}{{block listCardClose()}}{{end}}`)
	loader.Set("/admin/partials/list_shell.jet", `{{block listCardOpen(title="")}}WRONG{{end}}`)
	loader.Set("/admin/layout.html", `{{block body()}}{{end}}`)

	// 手工 import 无扩展名时，若扩展名优先级首先命中 .jet，则不应错误去重 .html！
	loader.Set("/admin/conflict.html", "{{- extends \"layout.html\" -}}\n{{- import \"partials/list_shell\" -}}\n<section x-list-card></section>")
	set := NewSet(loader, WithTemplateNameExtensions([]string{"", ".jet", ".html"}), WithSugarRegistry(reg))
	expanded, err := expandSugarWith("/admin/conflict.html", "{{- extends \"layout.html\" -}}\n{{- import \"partials/list_shell\" -}}\n<section x-list-card></section>", reg, set.extensions, loader.Exists)
	if err != nil {
		t.Fatalf("expandSugarWith: %v", err)
	}
	if !strings.Contains(expanded, `{{import "/admin/partials/list_shell.html"}}`) {
		t.Fatalf("expected auto-import when extensionless import resolves to .jet instead of .html:\n%s", expanded)
	}

	// 同扩展名（.html 优先）则正确去重，不重复注入！
	setHTML := NewSet(loader, WithTemplateNameExtensions([]string{"", ".html", ".jet"}), WithSugarRegistry(reg))
	deduped, err := expandSugarWith("/admin/same.html", "{{- extends \"layout.html\" -}}\n{{- import \"partials/list_shell\" -}}\n<section x-list-card></section>", reg, setHTML.extensions, loader.Exists)
	if err != nil {
		t.Fatalf("expandSugarWith html-first: %v", err)
	}
	if strings.Count(deduped, "list_shell") != 1 {
		t.Fatalf("expected dedup when extensionless import resolves to exact same .html:\n%s", deduped)
	}
}

func TestSugarNativeWrapper(t *testing.T) {
	spec := SugarComponent{
		Tag: "x-wrap", Import: "/frame.html", WrapElements: []string{"aside"},
		Kind: SugarPair, Block: "frameOpen", CloseBlock: "frameClose",
		Props: []string{"title"}, SharedProps: []string{"id"}, BindProps: []string{"id"},
	}
	reg, err := NewSugarRegistry([]SugarComponent{spec})
	if err != nil {
		t.Fatal(err)
	}
	spec.WrapElements[0] = "div"
	src := `<aside x-wrap title="A &amp; B" id="panel" class="keep"><span :data-key=".Key">正文</span></aside>`
	got, err := ExpandSugar("box.html", src, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`frameOpen(title="A & B", id="panel")`, `<aside id="panel" class="keep"><span data-key="{{ .Key }}">正文</span></aside>`, `frameClose(id="panel")`} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s：%s", want, got)
		}
	}
	spec.Kind, spec.CloseBlock, spec.SharedProps = SugarLeaf, "", nil
	if _, err := NewSugarRegistry([]SugarComponent{spec}); err == nil {
		t.Fatal("叶组件不能用作原生容器")
	}
}

func TestNativeTemplateSlotBoundaries(t *testing.T) {
	reg := testSugarRegistry(t)
	const normal = `<template id="menu"><template><button>按钮</button></template></template>`
	const src = `<section x-list-card>
<template x-if="true &&
 true"
 x-slot="actions">` + normal + `</template>
` + normal + `
</section>`
	got, err := ExpandSugar("card.html", src, reg)
	if err != nil || strings.Count(got, normal) != 2 || strings.Count(got, "\n") != strings.Count(src, "\n") || strings.Count(got, `slotOpen("actions")`) != 1 || strings.Contains(got, "x-slot") {
		t.Fatalf("插槽嵌套或行号错误 %v：%s", err, got)
	}
	for _, bad := range []string{
		`<x-slot:actions>按钮</x-slot:actions>`, `<div x-slot="actions"></div>`,
		`<template x-slot></template>`, `<template x-slot=""></template>`,
		`<template :x-slot=".Name"></template>`, `<template x-slot="{{.Name}}"></template>`,
		`<template x-slot="actions" class="x"></template>`,
		`<template x-slot="actions" x-slot="toolbar"></template>`,
		`<template x-slot="actions" x-if="true" x-if="false"></template>`,
		`<template x-slot="actions"/>`, `<template x-slot="actions">`,
		`<div><template x-slot="actions"></template></div>`,
	} {
		if _, err := ExpandSugar("bad.html", `<section x-list-card>`+bad+`</section>`, reg); err == nil {
			t.Errorf("应拒绝 %s", bad)
		}
	}
	if _, err := ExpandSugar("bad.html", `<template x-slot="actions"></template>`, reg); err == nil {
		t.Fatal("应拒绝无宿主的插槽")
	}
}

func TestBoundOptionRejectsChecked(t *testing.T) {
	reg := testSugarRegistry(t)
	for _, attr := range []string{"checked", `:checked=".Flag"`} {
		if _, err := ExpandSugar("options.html", `<select x-segmented name="s"><option `+attr+`>条件</option></select>`, reg); err == nil || !strings.Contains(err.Error(), "checked") {
			t.Errorf("应拒绝 %s：%v", attr, err)
		}
	}
}

func TestBodyTranslationAcrossElements(t *testing.T) {
	reg, err := NewSugarRegistry([]SugarComponent{
		{Tag: "x-caption", Element: "button", Import: "/controls.jet", Block: "caption", Kind: SugarLeaf, AllowBodyT: true, Props: []string{"label"}},
		{Tag: "x-options", Element: "select", Import: "/controls.jet", Block: "open", CloseBlock: "close", Kind: SugarPair, OptionKind: "select"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, tag, open, close string }{
		{"普通标签", "span", "<span", "</span>"},
		{"绑定选项", "option", "<select x-options><option", "</option></select>"},
		{"组件", "button x-caption", "<button x-caption", "</button>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := tc.open + "\n  t=\"confirm\">\n"
			for _, body := range []string{"<b>确认</b>", "{{.Label}}", "\u3000\u00a0"} {
				_, err := ExpandSugar("body.html", prefix+body+tc.close, reg)
				var te *TemplateError
				if !errors.As(err, &te) || te.Line != 2 || !strings.Contains(err.Error(), tc.tag) || !strings.Contains(err.Error(), `t="confirm"`) {
					t.Errorf("正文 %q 应在 t 属性第 2 行报错，实际 %v", body, err)
				}
			}
			src := prefix + "\u3000确认\n操作 " + `"A" \ { B` + "\u00a0\n" + tc.close
			got, err := ExpandSugar("body.html", src, reg)
			if err != nil || !strings.Contains(got, `t("confirm", "确认\n操作 \"A\" \\ { B")`) || strings.Count(got, "\n") != strings.Count(src, "\n") {
				t.Fatalf("多行取词正文或行号错误：%v，展开为 %q", err, got)
			}
		})
	}
}

func TestNativeAttributeDiagnostics(t *testing.T) {
	set := NewSet(NewInMemLoader(), WithSugarRegistry(testSugarRegistry(t)))
	for _, tc := range []struct{ tag, attr string }{
		{"div", "x-iff"},
		{"input", "x-serach"},
		{"input", "X-search"},
		{"button", "x-search"},
		{"input", `:x-search="true"`},
		{"div", `t:x-can="key|文本"`},
		{"div", `:x-if=".OK"`},
		{"div", `x-if="bad`},
		{"input name=q", `NAME="b"`},
		{"input :value=\".V\"", `t:value="test|测试"`},
		{"div aria-label=\"A\"", `:aria-label=".Text"`},
		{"div data-a=\"x\"", `data-a="y"`},
	} {
		src := "<" + tc.tag + "\n  " + tc.attr + ">"
		_, err := set.Parse("attr.html", src)
		var te *TemplateError
		attr, _, _ := strings.Cut(tc.attr, "=")
		if !errors.As(err, &te) || te.Template != "/attr.html" || te.Line != 2 || !strings.Contains(te.Error(), attr) {
			t.Errorf("%s 应提示第二行的 %s，得到 %v", src, attr, err)
		}
	}
	src := `<!-- <div x-bad> -->{* <div x-bad> *}<script>const h='<div x-bad>'</script><style>/* <div x-bad> */</style>
<input data-x-bad="ok" aria-label="示例" {{if .OK}}value="1"{{else}}value="2"{{end}}>`
	if got, err := ExpandSugar("plain.html", src, nil); err != nil || got != src {
		t.Fatalf("原生 HTML 或注释被改动 %q, %v", got, err)
	}
}
