package spacefit

import (
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

func TestDimensionsAndLinks(t *testing.T) {
	const raw = `{"width":120,"depth":80,"initial":2,"items":[{"label":"Ø 38","width":"38","url":"/table","options":"size=s"},{"label":"木柜","width":"60.1","depth":"70"}]}`
	validate := func(value string) error {
		return Widget.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(value)}, map[string]bool{})
	}
	if err := validate(raw); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"0", "999.1", "1.22", "-5", "NaN"} {
		if validate(strings.Replace(raw, "60.1", bad, 1)) == nil {
			t.Errorf("未拒绝尺寸 %s", bad)
		}
	}
	if validate(strings.Replace(raw, "/table", "javascript:alert(1)", 1)) == nil {
		t.Fatal("未拒绝危险链接")
	}
	if validate(strings.Replace(raw, "size=s", "size s", 1)) == nil {
		t.Fatal("未拒绝无效规格")
	}
	p, err := core.DecodeProps[Props]([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	view := BuildView(&p, func(path string) string { return "/shop" + path })
	if p.Items[0].URL != "/table" {
		t.Fatal("渲染不应改写存储值")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"spacefit.html": {Data: []byte(componentTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("spacefit.html")
	if err != nil {
		t.Fatal(err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var html strings.Builder
	if err := tpl.Execute(&html, vars, &core.NodeView{Classes: "sky-fit", V: view}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-space-fit="2"`, `data-fit-depth="38"`, `data-fit-depth="70"`, `href="/shop/table"`, `data-plan-options="size=s"`, `{gap}`, `{items}`} {
		if !strings.Contains(html.String(), want) {
			t.Fatalf("缺失 %s: %s", want, html.String())
		}
	}
	var css core.CSSBuckets
	CompileCSS("n1", &p, &css)
	if !strings.Contains(css.String(), "border-radius:50%") {
		t.Fatal(css.String())
	}
}
