package engine

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCoalesceMissingMapKeyAndUnsetVar(t *testing.T) {
	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `[{{ .SessionsAction ?? "/admin/ai/sessions" }}][{{ .Nested.Missing ?? "fallback" }}][{{ unsetLocal ?? 7 }}][{{ .Map["absent"] ?? "ok" }}]`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	data := map[string]any{
		"Nested": map[string]any{},
		"Map":    map[string]string{"present": "v"},
	}
	if err := tpl.Execute(&out, nil, data); err != nil {
		t.Fatalf("Execute failed on missing map key: %v", err)
	}
	if got, want := out.String(), `[/admin/ai/sessions][fallback][7][ok]`; got != want {
		t.Fatalf("coalesce missing map key mismatch: got=%q want=%q", got, want)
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

func TestTagSugarFilterBarAndSlots(t *testing.T) {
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

	pageSrc := `<x-list-filter>
<x-search name="keyword" :value="f.Keyword" t:placeholder="aiSessSearchPh|搜索标题" />
<x-segmented name="status" :value="f.Status" t:label="aiSessColStatus|状态">
    <option value="-1" t="aiSessStatusAll">全部状态</option>
    <option value="1"  t="aiSessStActive">进行中</option>
</x-segmented>
<x-multiselect name="provider" :options=".Providers" :value="f.ProviderKeys"
               t:label="aiSessColProv|供应商" t:placeholder="aiSessAllProv|全部供应商" />
<x-multiselect x-if="!.MineOnly" name="user" :options=".Creators" :value="f.CreateBys"
               t:label="aiSessUser|创建人" t:placeholder="aiSessAllUser|全部创建人" />
<x-filter-reset :href='.SessionsAction ?? "/admin/ai/sessions"' :active="f.HasFilter" />
</x-list-filter>
<x-list-card>
    <x-slot:actions>
        <a x-if="!.MineOnly" :href=".OverviewURL" t="aiOverviewLink">用量概览</a>
    </x-slot:actions>
    <table><tr><th t="aiSessColTitle">标题</th></tr></table>
</x-list-card>`

	expanded, err := ExpandSugar("admin/ai/sessions.html", pageSrc)
	if err != nil {
		t.Fatalf("ExpandSugar: %v", err)
	}
	if gotNL, wantNL := strings.Count(expanded, "\n"), strings.Count(pageSrc, "\n"); gotNL != wantNL {
		t.Fatalf("newline preservation broken: got=%d want=%d\nexpanded:\n%s", gotNL, wantNL, expanded)
	}

	set := NewSet(loader)
	set.AddGlobal("safeURL", func(s string) string {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "javascript:") {
			return "#"
		}
		return s
	})
	// 模拟恶意运营自定义译文含 XSS 载荷，验证 <x-slot:actions> 块级捕获仍自动 HTML 转义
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
		`href="#"`,                              // javascript: 被 :href 自动 safeURL 拦截
		`&lt;script&gt;alert(1)&lt;/script&gt;`, // slot 内动态译文被自动 HTML 转义
		`<th>标题</th>`,
	} {
		if !strings.Contains(html, must) {
			t.Fatalf("missing expected fragment %q in output:\n%s", must, html)
		}
	}
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Fatalf("XSS payload was not escaped inside <x-slot:actions>:\n%s", html)
	}
}

func TestTagSugarCompileErrorsAndLineAccuracy(t *testing.T) {
	t.Run("unclosed component tag reports exact opening line", func(t *testing.T) {
		src := "line1\nline2\n<x-card title=\"a\">\n<div>ok</div>"
		_, err := ExpandSugar("probe.html", src)
		if err == nil {
			t.Fatal("expected unclosed <x-card> error")
		}
		var te *TemplateError
		if !errors.As(err, &te) || te.Line != 3 {
			t.Fatalf("expected TemplateError on line 3, got %T %v", err, err)
		}
	})

	t.Run("bad t:attr format reports exact attribute line", func(t *testing.T) {
		src := "<div\n  class=\"a\"\n  t:title=\"missingPipe\">\n</div>"
		_, err := ExpandSugar("probe.html", src)
		if err == nil {
			t.Fatal("expected invalid t:title error")
		}
		var te *TemplateError
		if !errors.As(err, &te) || te.Line != 3 {
			t.Fatalf("expected TemplateError on line 3, got %T %v", err, err)
		}
	})

	t.Run("unknown x-component rejected at compile time", func(t *testing.T) {
		_, err := ExpandSugar("probe.html", "<x-nonexistent />")
		if err == nil {
			t.Fatal("expected unknown component error")
		}
	})

	t.Run("jet expression syntax error after multiline x-tag preserves line number", func(t *testing.T) {
		loader := NewInMemLoader()
		loader.Set("/admin/partials/filter_controls.html", `{{block searchField(id="", name="keyword", value="", placeholder="", ariaLabel="", label="", btnMode="none", debounce="800")}}{{end}}`)
		src := strings.Join([]string{
			`<div>`,
			`<x-search name="k"`,
			`          :value=".K"`,
			`          placeholder="p" />`,
			`{{ if }}`, // line 5 syntax error
			`</div>`,
		}, "\n")
		loader.Set("/page.html", src)
		set := NewSet(loader)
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
	t.Run("minimal self-closing x-widget", func(t *testing.T) {
		got, err := ExpandSugar("/admin/dashboard.html", `<x-widget src="/admin/orders/widgets/recent" />`)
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
			`<x-widget`,
			`  :src=".RecentOrdersURL"`,
			`  trigger="intersect once"`,
			`  lines="4"`,
			`  include="#date-filter"`,
			`  class="span-2"`,
			`  authz="/api/order/overview"`,
			`  x-if=".ShowOrders"`,
			`/>`,
		}, "\n")
		got, err := ExpandSugar("/admin/dashboard.html", src)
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
		if _, err := ExpandSugar("probe.html", `<x-widget trigger="load" />`); err == nil {
			t.Fatal("expected error when src is missing")
		}
		if _, err := ExpandSugar("probe.html", `<x-widget src="/x">inner</x-widget>`); err == nil {
			t.Fatal("expected error when body is non-empty")
		}
		if _, err := ExpandSugar("probe.html", `<x-widget src="/x" perm="order.view" />`); err == nil {
			t.Fatal("expected error when perm attribute is used on x-widget")
		}
	})
}
