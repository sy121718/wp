package productplan

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

// 使用实际 Jet、组件及高级属性编译 CSS，不能用 dialog.open 代替可见性验收。
func TestModalMountBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置GOWP_JET_BROWSER=1验收清单模态挂载")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"productplan.html": {Data: []byte(componentTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	template, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("productplan.html")
	if err != nil {
		t.Fatal(err)
	}
	rows := catalogRows{{"slug": "mount", "name": "挂载测试商品", "url": "/products/mount", "options": selectionOptions, "variants": selectionVariants}}
	ctx := &core.RenderContext{Context: context.Background(), ProjectID: "project", Collection: rows}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	css := core.NewCSSBuckets()
	CompileCSS("hub", &Props{Mode: "list"}, css)
	CompileCSS("detail", &Props{Mode: "detail"}, css)
	core.CompileAdvanced("hidden-parent", &core.AdvancedProps{HideOn: core.HideOn{Mobile: true}}, css)
	core.CompileAdvanced("hub", &core.AdvancedProps{HideOn: core.HideOn{Mobile: true}}, css)
	if err := css.Err(); err != nil {
		t.Fatal(err)
	}
	var doc strings.Builder
	doc.WriteString(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>` + css.String() + `</style><style>body{margin:0;padding:20px}.theme-boundary{--sky-c-primary:#28623f;--sky-c-bg:#fcfaf4;--sky-c-text:#172b20;--sky-c-on-primary:#fff;--sky-radius-lg:19px} @media(min-width:768px){.theme-boundary{--sky-c-primary:#59418d}}</style><main class="theme-boundary"><header class="` + core.NodeClass("hidden-parent") + `">`)
	render := func(id, mode string) {
		t.Helper()
		p := Props{Mode: mode, Text: mode, Currency: "¥", Items: []Pick{{Slug: "mount"}}}
		v, err := BuildView(&p, ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := template.Execute(&doc, vars, &core.NodeView{Classes: core.NodeClass(id), Props: p, V: v}); err != nil {
			t.Fatal(err)
		}
	}
	render("hub", "list")
	doc.WriteString(`</header>`)
	render("detail", "detail")
	doc.WriteString(`<button id="preview" type="button">卡片快览</button></main><script>` + enhanceJS + `;initProductplan();document.querySelector('#preview').onclick=()=>document.dispatchEvent(new CustomEvent('sky:product-preview',{cancelable:true,detail:{url:'/products/mount'}}));</script>`)
	file := filepath.Join(t.TempDir(), "mount.html")
	if err := os.WriteFile(file, []byte(doc.String()), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/modal_mount.py", file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("清单挂载浏览器验收失败 %v\n%s", err, out)
	}
}
