package productlist

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/internal/builder/extensions/addtocart"
	"go_wp/internal/builder/extensions/productplan"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type purchaseContent struct{}

func (purchaseContent) ResolveString(field string) (string, error) {
	if field == "product.variants" {
		return `[{"id":"v1","enabled":true,"price":"49.00"},{"id":"v2","enabled":true,"price":"51.00"}]`, nil
	}
	return "[]", nil
}

func compileQuickView(t *testing.T, extra ...*core.Node) *builder.CompiledPage {
	t.Helper()
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{{
			ID: "pl1", Type: Type,
			Props: json.RawMessage(`{"dataMode":"collection","collectionSource":"content:product","quickView":true,"quickViewLabel":"快速看看","toolbar":"search,sort,columns","columns":"3","columnsMobile":"2","cardSkin":"journal","showOptions":true,"showBrand":true,"hoverSecondImage":true}`),
		}},
	}
	src := &fakeCollection{items: []map[string]any{{
		"id":        "p1",
		"name":      "亚麻手提包",
		"slug":      "bag",
		"brandName": "织作", "subtitle": "轻便耐用",
		"variants":  `[{"id":"v1","enabled":true,"price":"199","options":{"size":"m"}}]`,
		"options":   `[{"key":"size","name":"尺寸","values":[{"key":"m","label":"中号"}]}]`,
		"price":     "199.00",
		"images":    []any{"https://example.test/bag.jpg"},
		"url":       "/shop/bag",
		"tags":      []any{"新品"},
		"createdAt": 1767225600000,
	}}}
	page.Root = append(page.Root, extra...)
	js, err := templates.StaticJS("enhance.js")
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
	compiled, err := builder.Compile(page,
		builder.WithUIStyle(templates.UICSS()), builder.WithUISources(ui),
		builder.WithContentResolver(purchaseContent{}), builder.WithArchiveEntity("product", "p1"),
		builder.WithCompileMode(builder.CompileModePublish), builder.WithEnhanceSource(js),
		builder.WithComponentSet(set),
		builder.WithCollectionResolver(src),
		builder.WithProjectID("proj-1"))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	return compiled
}

func TestProductListQuickViewPropsAndTemplate(t *testing.T) {
	compiled := compileQuickView(t)
	html := compiled.HTML
	for _, want := range []string{
		"data-quick-view-dialog", "data-quick-view", "data-quick-view-close",
		"data-quick-view-image", "data-quick-view-title", "data-quick-view-price",
		"data-quick-view-link", "快速看看", "data-quick-view-card",
		"data-quick-title=\"亚麻手提包\"", `data-quick-image="https://example.test/bag.jpg"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Quick-View 输出缺少 %q:\n%s", want, html)
		}
	}
	doc, err := builder.RenderDocument(compiled)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc, "function initProductQuickView(") {
		t.Fatal("发布页缺少商品快览增强，核对模板与 DeclareFeatures")
	}
}

func TestProductListQuickViewOffByDefault(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{{
			ID: "pl1", Type: Type,
			Props: json.RawMessage(`{"dataMode":"collection","collectionSource":"content:product"}`),
		}},
	}
	compiled, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCollectionResolver(&fakeCollection{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if strings.Contains(compiled.HTML, "data-quick-view") {
		t.Fatalf("未开启 Quick-View 不应输出预览弹窗:\n%s", compiled.HTML)
	}
}

func TestPublishedProductControlsBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置 GOWP_JET_BROWSER=1 运行离线发布交互验收")
	}
	compiled := compileQuickView(t,
		&core.Node{ID: "buy", Type: addtocart.Type, Props: json.RawMessage(`{"showBuyNow":true,"buyNowUrl":"/checkout?shop=one"}`)},
		&core.Node{ID: "other", Type: addtocart.Type, Props: json.RawMessage(`{"showBuyNow":true,"buyNowUrl":"/checkout?shop=two"}`)},
		&core.Node{ID: "nav", Type: "core.nav", Props: json.RawMessage(`{"items":[{"label":"首页","url":"/"}],"showThemeToggle":true}`)},
		&core.Node{ID: "album", Type: "core.gallery", Props: json.RawMessage(`{"mode":"grid","clickAction":"lightbox","items":[{"url":"http://shop.test/photo.svg","alt":"示例图"}]}`)},
		&core.Node{ID: "chips", Type: "core.filterchips", Props: json.RawMessage(`{"name":"kind","multiple":true,"items":[{"label":"甲","value":"a","active":true},{"label":"乙","value":"b"}]}`)},
	)
	doc, err := builder.RenderDocument(compiled)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "controls.html")
	if err := os.WriteFile(file, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	withPlan := compileQuickView(t, &core.Node{ID: "plan", Type: productplan.Type, Props: json.RawMessage(`{"mode":"list","text":"我的清单","capture":true}`)})
	planDoc, err := builder.RenderDocument(withPlan)
	if err != nil {
		t.Fatal(err)
	}
	planFile := filepath.Join(t.TempDir(), "plan.html")
	if err := os.WriteFile(planFile, []byte(planDoc), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/product_controls.py", file, planFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("发布组件交互失败 %v\n%s", err, out)
	}
}
