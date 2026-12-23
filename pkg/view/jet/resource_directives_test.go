package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view"
	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
)

func TestElementAccessAndIteration(t *testing.T) {
	set := NewJetSetFromLoader(engine.NewInMemLoader(), false, []string{"", ".html"})
	calls, urls, body := 0, 0, 0
	set.AddGlobal("canAccess", func(url, method string) bool { calls++; return url == "/edit" && method == "POST" })
	set.AddGlobal("endpoint", func(path string) string { urls++; return path })
	set.AddGlobal("detail", func() string { body++; return "编辑" })
	tpl, err := set.Parse("test.html", `<button x-for="path in .Rows" x-if='path != ""' x-can :hx-post="endpoint(path)">{{detail()}}</button><section x-can="GET /denied">{{detail()}}</section>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Rows": []string{"/edit", "", "/denied"}}); err != nil {
		t.Fatal(err)
	}
	if out.String() != `<button hx-post="/edit">编辑</button>` || calls != 3 || urls != 2 || body != 1 {
		t.Fatalf("%q 检查 %d 地址 %d 正文 %d", out.String(), calls, urls, body)
	}
}
func TestRejectInvalidElementDirectives(t *testing.T) {
	for _, src := range []string{`<a x-can></a>`, `<a x-can href="/a" hx-post="/b"></a>`, `<form x-can action="/a" method="bad"></form>`, `<a x-can href="{{url}}"></a>`, `<a x-can x-can href="/x"></a>`, `<div x-for="a .Items"></div>`, `<x-card x-for="a in "></x-card>`, `<a x-resource href="/a">重复</a>`} {
		if _, err := ExpandAdminSugar("bad.html", src); err == nil {
			t.Errorf("应拒绝 %s", src)
		}
	}
}

func TestResourceControlsRender(t *testing.T) {
	l := NewFSLoader(ui.TemplatesFS(), []string{"ui/controls.jet", "admin/partials/resource.html", "admin/partials/csrf_field.html"})
	set := NewJetSetFromLoader(l, false, []string{"", ".html", ".jet"})
	tpl, err := set.Parse("controls.html", `
 <x-button x-for="n in .Rows" class="tool" :data-key="n" aria-controls="list">{{n}}</x-button>
 <x-input type="search" id="filter" required :value=".Value" autocomplete="off" />
 <x-link href="/items" data-item="open" />
 <a x-resource :href=".URL"></a>
 <x-link href="/hidden" label="保密" />
 <x-drawer-trigger src="/items/new" label="新建" size="wide"/>
 <x-action action="/items/delete" :params='map("id",7)' confirm="确认" reload />
 `)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *view.Resource {
		if u == "/hidden" {
			return nil
		}
		return &view.Resource{URL: u, Title: "仓库", TitleKey: "navWarehouses", Icon: "warehouse"}
	})
	vars.Set("t", func(k, f string) string { return "Warehouses" })
	vars.Set("csrf_token", "abc")
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{"Rows": []string{"a", "b"}, "URL": "/items?q=1&x=2", "Value": `"><script>`, "csrf_token": "abc"}); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, s := range []string{`data-key="a"`, `data-key="b"`, `aria-controls="list"`, `autocomplete="off"`, "required", "Warehouses", "<svg", `href="/items?q=1&amp;x=2"`, `data-item="open"`, `hx-get="/items/new"`, `hx-post="/items/delete"`, `name="id" value="7"`, `value="abc"`} {
		if !strings.Contains(html, s) {
			t.Errorf("缺少 %s: %.620s", s, html)
		}
	}
	if strings.Contains(html, "保密") || strings.Contains(html, "<script>") {
		t.Fatal(html)
	}
}
