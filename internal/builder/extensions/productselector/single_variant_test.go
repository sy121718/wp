package productselector

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "go_wp/internal/builder/extensions/addtocart"
	_ "go_wp/internal/builder/extensions/productplan"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

const singleOptions = `[{"key":"type","name":"分类","values":[{"key":"peas","label":"豌豆"},{"key":"carrots","label":"胡萝卜"}]},{"key":"size","name":"包装","values":[{"key":"one","label":"一份"}]}]`
const singleVariants = `[{"id":"only","sku":"PEAS-ONE","enabled":true,"price":"2.50","options":{"type":"peas","size":"one"}},{"id":"disabled","sku":"CARROT-OFF","enabled":false,"price":"8","options":{"type":"carrots","size":"one"}}]`

func TestSingleEnabledSKUSelectorSemantics(t *testing.T) {
	for _, tc := range []struct {
		name, options, variants    string
		optionsVisible, incomplete bool
	}{
		{"单个有效规格有属性", singleOptions, singleVariants, true, false},
		{"单个规格无属性", `[]`, `[{"id":"only","enabled":true,"price":"2.50","options":{}}]`, false, false},
		{"零规格", singleOptions, `[]`, false, true},
		{"全部禁用", singleOptions, `[{"id":"disabled","enabled":false,"options":{"type":"peas","size":"one"}}]`, false, true},
		{"属性不完整", singleOptions, `[{"id":"incomplete","enabled":true,"options":{"type":"peas"}}]`, false, true},
		{"多个有效规格", testOptions, testVariants, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, err := BuildView(&Props{EmptyText: "该商品暂无可选规格"}, stubResolver{values: map[string]string{"product.options": tc.options, "product.variants": tc.variants}}, testProjectID, "")
			if tc.incomplete {
				if !errors.Is(err, core.ErrIncompleteNode) {
					t.Fatalf("零有效组合应维持未完成状态：%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if v.HasOptions != tc.optionsVisible || v.HasEmpty == tc.optionsVisible {
				t.Fatalf("规格显隐错误：%+v", v)
			}
			if tc.name != "单个有效规格有属性" {
				return
			}
			if len(v.VariantOptions) != 1 || v.VariantOptions[0].ID != "only" || len(v.SwatchGroups) != 2 {
				t.Fatalf("单有效SKU未保留属性：%+v", v)
			}
			attrs, _ := v.DeclareFeatures()
			if !strings.Contains(strings.Join(attrs, ","), "data-site-product") {
				t.Fatal("单SKU选择器未声明共享增强")
			}
			set, err := templates.NewEmbeddedComponentSet()
			if err != nil {
				t.Fatal(err)
			}
			tpl, err := set.GetTemplate("product_selector")
			if err != nil {
				t.Fatal(err)
			}
			vars := jet.VarMap{}
			vars.Set("t", func(_, fallback string) string { return fallback })
			var out strings.Builder
			if err := tpl.Execute(&out, vars, &core.NodeView{Classes: "single", V: v}); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			if strings.Contains(html, "暂无可选规格") || strings.Contains(html, `value="carrots"`) || strings.Contains(html, `data-variant-row="disabled"`) {
				t.Fatal(html)
			}
			if strings.Count(html, " checked") != 2 || !strings.Contains(html, `data-variant-row="only"`) {
				t.Fatalf("每个唯一有效值应静态选定：%s", html)
			}
		})
	}
}

type singleCollection struct{}

func (singleCollection) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return []map[string]any{{"id": "product-only", "slug": "peas", "name": "豌豆", "url": "/products/peas", "defaultImage": "/peas.jpg", "options": singleOptions, "variants": singleVariants}}, nil
}

func TestSingleEnabledSKUPublishedBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置GOWP_JET_BROWSER=1验收单有效SKU详情")
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	enhance, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	ui := map[string]string{}
	for _, name := range builder.UIAssetFiles() {
		ui[name], err = templates.StaticJS("ui/" + name)
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[
        {"id":"selector","type":"core.productSelector","props":{"currency":"$","stock":"off","emptyText":"该商品暂无可选规格"}},
        {"id":"price","type":"core.heading","props":{"text":"价格","tag":"h2"},"bindings":{"text":{"field":"product.priceRange","before":"$"}}},
        {"id":"buy","type":"core.addToCart","props":{}},
        {"id":"list","type":"core.productplan","props":{"mode":"list","text":"我的清单","currency":"$"}},
        {"id":"detail","type":"core.productplan","props":{"mode":"detail","text":"查看规格","currency":"$"}}
    ]}`))
	if err != nil {
		t.Fatal(err)
	}
	resolver := stubResolver{values: map[string]string{"product.options": singleOptions, "product.variants": singleVariants, "product.priceRange": "2.50"}}
	compiled, err := builder.Compile(page, builder.WithUIStyle(templates.UICSS()), builder.WithUISources(ui), builder.WithEnhanceSource(enhance), builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish), builder.WithContentResolver(resolver), builder.WithCollectionResolver(singleCollection{}), builder.WithProjectID(testProjectID), builder.WithArchiveEntity("product", "product-only"))
	if err != nil {
		t.Fatal(err)
	}
	html, err := builder.RenderDocument(compiled)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "single.html")
	if err := os.WriteFile(file, []byte(html), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/single_variant.py", file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("单有效SKU发布页验收失败 %v\n%s", err, out)
	}
}
