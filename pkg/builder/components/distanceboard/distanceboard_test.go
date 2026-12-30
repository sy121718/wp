package distanceboard

import (
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
)

func TestStaticViewAndEnhancement(t *testing.T) {
	n := &core.Node{ID: "item", Type: Type, Props: []byte(`{"span":-1}`)}
	if err := Widget.Validate(n, map[string]bool{}); err == nil {
		t.Fatal("应拒绝无效配置")
	}
	n.Props = []byte(`{"span":480,"left":"A","right":"B","unit":"mm","equal":"等距"}`)
	if err := Widget.Validate(n, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var css core.CSSBuckets
	if err := core.ApplyComponentCSS(&css, ".item", componentCSS); err != nil {
		t.Fatal(err)
	}
	p, err := core.DecodeProps[Props](n.Props)
	if err != nil {
		t.Fatal(err)
	}
	v := BuildView(&p)
	feats, _ := v.DeclareFeatures()
	if len(feats) != 1 || feats[0] != "data-distanceboard" {
		t.Fatalf("增强声明错误 %v", feats)
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"distanceboard.html": {Data: []byte(componentTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("distanceboard.html")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, core.NodeView{Classes: "item", Props: p, V: v}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{feats[0], "disabled", `A 240 mm`, `B 240 mm`, `等距`, `points="60,28 180,28 120,132"`} {
		if !strings.Contains(out.String(), text) {
			t.Fatalf("静态渲染缺少 %q: %s", text, out.String())
		}
	}
}
