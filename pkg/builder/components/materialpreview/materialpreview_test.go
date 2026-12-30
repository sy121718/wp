package materialpreview

import (
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/builder/core"
	jetpkg "go_wp/pkg/view/jet"
)

func TestPaletteRendering(t *testing.T) {
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"materialpreview.html": {Data: []byte(componentTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("materialpreview.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, shape := range []string{"chair", "swatches"} {
		p := Props{Shape: shape, Primary: "#d4a973", Secondary: "#bb8b59", Accent: "#e8d3ad", Caption: "A <B>"}
		var html strings.Builder
		if err := tpl.Execute(&html, nil, &core.NodeView{NodeID: "test", V: BuildView(&p)}); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{p.Primary, p.Secondary, p.Accent, "A &lt;B&gt;"} {
			if !strings.Contains(html.String(), want) {
				t.Fatalf("缺失 %s: %s", want, html.String())
			}
		}
		if strings.Contains(html.String(), "url(#weave-test)") != (shape == "chair") {
			t.Fatal(html.String())
		}
	}
}
