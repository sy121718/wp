package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
)

func TestSwitchDirectElementAndText(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/badge_shell.html"}), false, []string{"", ".html"})
	set.AddGlobal("t", func(key, fallback string) string { return key + "<" + fallback })
	const src = `<template x-switch=".State">
	<span x-case="ok" x-badge tone="success" t="yes">启用</span>
	<template x-case="pending" t="waiting">等待</template>
	<input name="other" x-case="edit" :value=".Name">
	<div x-default><template x-switch=".Name"><b x-case="a">A</b><template x-default t="other">其它</template></template></div>
</template>`
	tpl, err := set.Parse("switch.html", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ state, name, want string }{
		{"ok", "", `<span class="badge badge-success">yes&lt;启用</span>`},
		{"pending", "", "waiting&lt;等待"},
		{"edit", "<", `<input name="other" value="&lt;">`},
		{"unknown", "a", "<div><b>A</b></div>"},
		{"unknown", "", "<div>other&lt;其它</div>"},
	} {
		var out strings.Builder
		if err := tpl.Execute(&out, nil, struct{ State, Name string }{tt.state, tt.name}); err != nil || strings.TrimSpace(out.String()) != tt.want {
			t.Errorf("%s/%s 输出 %q，期望 %q，错误 %v", tt.state, tt.name, out.String(), tt.want, err)
		}
	}
}

func TestAssetURLAndScriptSource(t *testing.T) {
	set := engine.NewSet(engine.NewInMemLoader())
	InjectGlobalsForTest(set)
	const script = `const html='<div :title="name" x-bad></div>';`
	const src = `<script defer :src='assetURL(.Path)'>` + script + `</script><link :href='assetURL("/static/ui.css")'>`
	tpl, err := set.Parse("asset.html", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ version, path, want, query string }{
		{"a b&c", "/static/app.js", "/static/app.js?v=a+b%26c", "a+b%26c"},
		{"", "/static/app.js", "/static/app.js?v=0", "0"},
		{"2", "javascript:alert(1)", "#", "2"},
		{"3", "//other.example/x", "#", "3"},
		{"4", "/static/../x", "#", "4"},
		{"4", "/static/..", "#", "4"},
		{"4", "/static/.", "#", "4"},
		{"4", "/static/", "#", "4"},
		{"4", "/static//app.js", "#", "4"},
		{"4", "/static/%2e%2e/x", "#", "4"},
		{"4", "/static/app.js?v=stale", "#", "4"},
		{"4", "/static/app.js#old", "#", "4"},
	} {
		var out strings.Builder
		data := map[string]any{"Path": tt.path}
		if tt.version != "" {
			data["jsVer"] = tt.version
		}
		want := `<script defer src="` + tt.want + `">` + script + `</script><link href="/static/ui.css?v=` + tt.query + `">`
		if err := tpl.Execute(&out, nil, data); err != nil || out.String() != want {
			t.Errorf("%s 输出 %q，期望 %q，错误 %v", tt.path, out.String(), want, err)
		}
	}
	for _, src := range []string{`<script src="x" :src=".URL"></script>`, `<script :src="x" t="key"></script>`} {
		if _, err := set.Parse("bad.html", src); err == nil {
			t.Errorf("非法脚本属性未拒绝 %q", src)
		}
	}
	nested, err := set.Parse("nested.html", `{{range .Items}}{{assetURL("/static/site.css")}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"jsVer": "request", "Items": []any{map[string]any{"jsVer": "local"}}}
	var out strings.Builder
	if err := nested.Execute(&out, attachRequestVars(nil, data), data); err != nil || out.String() != "/static/site.css?v=request" {
		t.Errorf("请求版本丢失 %q %v", out.String(), err)
	}
}

func TestDisplayTextAndList(t *testing.T) {
	set := engine.NewSet(engine.NewInMemLoader())
	InjectGlobalsForTest(set)
	tpl, err := set.Parse("display.html", `{{textOr(.Missing ?? nil, "—")}}/{{textOr("", "—")}}/{{textOr(0, "—")}}/{{textOr(false, "—")}}/{{textOr(" ", "—")}}/{{join(.Tags, ", ")}}`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{"Tags": []string{"<b>", "", "&"}}); err != nil || out.String() != "—/—/0/false/ /&lt;b&gt;, , &amp;" {
		t.Errorf("缺省与转义结果 %q %v", out.String(), err)
	}
}

func TestDisplayFallbackOnlyWhenNeeded(t *testing.T) {
	set := engine.NewSet(engine.NewInMemLoader())
	InjectGlobalsForTest(set)
	tpl, err := set.Parse("text.html", `{{textOr("x", absent())}}/{{t("", "<fallback>")}}/{{join(.Points, " ")}}`)
	if err != nil {
		t.Fatal(err)
	}
	vars := RenderScope{Translate: func(key, fallback string) string { t.Fatalf("空键不应查询词库 %q", key); return "" }}.VarMap()
	var out strings.Builder
	err = tpl.Execute(&out, vars, map[string]any{"Points": []int64{1, 0, -2}})
	if err != nil || out.String() != "x/&lt;fallback&gt;/1 0 -2" {
		t.Fatalf("兜底和数列渲染 %q %v", out.String(), err)
	}
}
