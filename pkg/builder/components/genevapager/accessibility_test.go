package genevapager

import (
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
	"strings"
	"testing"
	"testing/fstest"
)

func TestPagerButtonsHaveNamesAndTargets(t *testing.T) {
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"genevapager.html": {Data: []byte(componentTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("genevapager.html")
	if err != nil {
		t.Fatal(err)
	}
	data := &core.NodeView{Classes: "pager", V: BuildView(&Props{Items: []Item{{Title: "拿取方便"}, {Title: "留白"}}})}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var out strings.Builder
	if err := tpl.Execute(&out, vars, data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, label := range []string{`role="group"`, `aria-label="拿取方便"`, `aria-label="留白"`, `aria-pressed="true"`} {
		if !strings.Contains(html, label) {
			t.Error(label)
		}
	}
	if strings.Contains(html, `role="tablist"`) {
		t.Fatal("分页按钮不使用tablist")
	}
	var b core.CSSBuckets
	CompileCSS("p", &Props{}, &b)
	css := b.String()
	for _, want := range []string{"width: 24px;", "height: 30px;", ".sky-gp-dot::before", "width: 7px;", "width: 20px;"} {
		if !strings.Contains(css, want) {
			t.Error(want)
		}
	}
}
