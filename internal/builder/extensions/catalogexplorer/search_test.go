package catalogexplorer

import (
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

func renderSearch(t *testing.T, enabled bool) string {
	t.Helper()
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"catalog_explorer.html": {Data: []byte(ceTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("catalog_explorer.html")
	if err != nil {
		t.Fatal(err)
	}
	p := Props{ShowSearch: enabled, DataMode: ModeStatic, ShowPriceFilter: true, ShowSaleOnly: true}
	view, err := BuildView(&p, &core.RenderContext{})
	if err != nil {
		t.Fatal(err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var out strings.Builder
	if err := tpl.Execute(&out, vars, &core.NodeView{Classes: "sky-c-search", Props: p, V: view}); err != nil {
		t.Fatal(err)
	}
	css := core.NewCSSBuckets()
	CompileCSS("search", &p, css)
	return `<style>` + css.String() + `</style>` + out.String()
}
func TestSearchIsOptional(t *testing.T) {
	if plain := renderSearch(t, false); strings.Contains(plain, "data-ce-search maxlength") || strings.Contains(plain, "data-ce-title=") {
		t.Fatal("缺省不应增加搜索输入")
	}
	html := renderSearch(t, true)
	for _, want := range []string{`data-ce-search`, `maxlength="120" disabled`, `data-ce-title="Studio Pro 降噪头戴耳机"`} {
		if !strings.Contains(html, want) {
			t.Fatal(want)
		}
	}
}
func TestSearchBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置GOWP_JET_BROWSER=1验收目录本地搜索")
	}
	doc := `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{margin:12px;font-family:system-ui}button,input,select{font:inherit;box-sizing:border-box}</style>` + renderSearch(t, true) + "<script>" + enhanceJS + ";initCatalogExplorers();</script>"
	file := filepath.Join(t.TempDir(), "search.html")
	if err := os.WriteFile(file, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/search.py", file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("目录搜索验收失败 %v\n%s", err, out)
	}
}
