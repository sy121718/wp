package productplan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/internal/builder/extensions/productselector"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

const selectionOptions = `[{"key":"size","name":"尺寸","values":[{"key":"m","label":"中号"},{"key":"l","label":"大号"}]},{"key":"color","name":"颜色","values":[{"key":"white","label":"白色"},{"key":"black","label":"黑色"}]}]`
const selectionVariants = `[{"id":"m","enabled":true,"price":"99","options":{"size":"m","color":"white"}},{"id":"l","enabled":true,"price":"109","options":{"size":"l","color":"black"}}]`

type selectionContent struct{ variants string }

func (s selectionContent) ResolveString(field string) (string, error) {
	if field == "product.options" {
		return selectionOptions, nil
	}
	return s.variants, nil
}

func TestCurrentSelectionBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置GOWP_JET_BROWSER=1验收详情收藏承接当前SKU")
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	planTemplate, err := set.GetTemplate("productplan")
	if err != nil {
		t.Fatal(err)
	}
	selectorTemplate, err := set.GetTemplate("product_selector")
	if err != nil {
		t.Fatal(err)
	}
	rows := catalogRows{{"slug": "atk", "name": "当前商品", "url": "/products/atk", "options": selectionOptions, "variants": selectionVariants}, {"slug": "other", "name": "其他商品", "url": "/products/other", "options": selectionOptions, "variants": strings.ReplaceAll(strings.ReplaceAll(selectionVariants, `"id":"m"`, `"id":"other-m"`), `"id":"l"`, `"id":"other-l"`)}}
	ctx := &core.RenderContext{Context: context.Background(), ProjectID: "project", Collection: rows}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var doc strings.Builder
	doc.WriteString(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`)
	renderPlan := func(mode, classes string, items []Pick) {
		t.Helper()
		p := Props{Mode: mode, Text: classes, Currency: "¥", Items: items}
		v, err := BuildView(&p, ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := planTemplate.Execute(&doc, vars, &core.NodeView{Classes: classes, Props: p, V: v}); err != nil {
			t.Fatal(err)
		}
	}
	renderSelector := func(classes, variants, project string) {
		t.Helper()
		v, err := productselector.BuildView(&productselector.Props{Stock: "off"}, selectionContent{variants}, project, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := selectorTemplate.Execute(&doc, vars, &core.NodeView{Classes: classes, V: v}); err != nil {
			t.Fatal(err)
		}
	}
	renderPlan("list", "hub", nil)
	doc.WriteString(`<section class="current-area">`)
	renderSelector("current-selector", selectionVariants, "project")
	renderPlan("detail", "dynamic", nil)
	renderPlan("detail", "specified", []Pick{{Slug: "atk", Options: "size=m&color=white"}})
	doc.WriteString(`</section><section class="other-area">`)
	renderSelector("remote-selector", selectionVariants, "project")
	renderSelector("foreign-selector", rows[1]["variants"].(string), "project")
	renderSelector("cross-project-selector", selectionVariants, "another-project")
	doc.WriteString(`</section><script>` + enhanceJS + `;initProductplan();</script>`)
	file := filepath.Join(t.TempDir(), "selected.html")
	if err := os.WriteFile(file, []byte(doc.String()), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/current_selection.py", file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("详情收藏SKU验收失败 %v\n%s", err, out)
	}
}
