package productplan

import (
	"context"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCurrentProductBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置GOWP_JET_BROWSER=1验收当前商品规格")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"productplan.html": {Data: []byte(componentTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	template, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("productplan.html")
	if err != nil {
		t.Fatal(err)
	}
	rows := catalogRows{{"slug": "atk", "name": "ATK鼠标", "url": "/__ITEM_URL__", "options": `[{"key":"size","name":"尺寸","values":[{"key":"m","label":"中号"},{"key":"l","label":"大号"}]}]`, "variants": `[{"id":"m","enabled":true,"price":"99","options":{"size":"m"}},{"id":"l","enabled":true,"price":"109","options":{"size":"l"}}]`}}
	ctx := &core.RenderContext{Context: context.Background(), ProjectID: "project", Collection: rows}
	var doc strings.Builder
	doc.WriteString(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`)
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	for _, mode := range []string{"list", "detail", "group"} {
		p := Props{Mode: mode, Text: mode, Currency: "¥"}
		view, err := BuildView(&p, ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := template.Execute(&doc, vars, &core.NodeView{Classes: mode, Props: p, V: view}); err != nil {
			t.Fatal(err)
		}
	}
	doc.WriteString("<script>" + enhanceJS + ";initProductplan();</script>")
	file := filepath.Join(t.TempDir(), "current.html")
	if err := os.WriteFile(file, []byte(doc.String()), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/current_product.py", file)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("当前商品验收失败 %v\n%s", err, output)
	}
}
