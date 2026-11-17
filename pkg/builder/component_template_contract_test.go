package builder

import (
	"context"
	"strings"
	"testing"

	"github.com/CloudyKit/jet/v6"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	json "go_wp/pkg/jsonx"
)

type contractContent struct{}

func (contractContent) ResolveString(field string) (string, error) {
	switch field {
	case "product.options":
		return `[{"key":"color","name":"颜色","values":[{"key":"red","label":"红"},{"key":"blue","label":"蓝"}]}]`, nil
	case "product.variants":
		return `[{"id":"v1","sku":"SKU-1","price":"99","enabled":true,"options":{"color":"red"}}]`, nil
	default:
		return "示例值", nil
	}
}

type contractBlocks struct{}

func (contractBlocks) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	return []*core.Node{{ID: "block-heading", Type: "core.heading", Props: json.RawMessage(`{"text":"块内标题"}`)}}, nil
}

type contractCollections struct{}

func (contractCollections) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return []map[string]any{{
		"id":                "row-1",
		"item.name":         "示例商品",
		"item.priceRange":   "¥99",
		"item.comparePrice": "¥129",
		"item.images":       []any{map[string]any{"url": "https://example.test/p.jpg", "alt": "商品图"}},
		"item.tags":         []any{"新品"},
		"item.url":          "/shop/p1",
		"item.options":      []any{map[string]any{"name": "颜色", "values": []any{"红"}}},
		"item.variants":     []any{map[string]any{"id": "v1", "title": "默认", "price": "99"}},
		"title":             "示例文章",
		"excerpt":           "摘要",
		"url":               "/article/1",
		"image":             "https://example.test/a.jpg",
	}}, nil
}

func (contractCollections) CollectionSchemas(context.Context) ([]source.CollectionSchema, error) {
	return []source.CollectionSchema{
		{Source: "content:product", Label: "商品", Fields: []string{"item.name", "item.priceRange"}},
		{Source: "content:article", Label: "文章", Fields: []string{"title", "excerpt"}},
	}, nil
}

func (contractCollections) CollectionFilterOptions(context.Context, string, string) (source.CollectionFilterOptions, error) {
	return source.CollectionFilterOptions{}, nil
}

type contractNavigation struct{}

func (contractNavigation) ResolveMenu(string, string) ([]core.NavigationItem, error) {
	return []core.NavigationItem{{Label: "首页", URL: "/"}, {Label: "产品", URL: "/shop"}}, nil
}

func (contractNavigation) ResolveNavigation(string, string) ([]core.NavigationItem, error) {
	return []core.NavigationItem{{Label: "首页", URL: "/"}}, nil
}

func fieldContractContext() *core.RenderContext {
	ctx := &core.RenderContext{
		Context:         context.Background(),
		CSS:             core.NewCSSBuckets(),
		Features:        core.NewFeatureSet(),
		IncompleteNodes: map[string]bool{},
		Content:         contractContent{},
		Block:           contractBlocks{},
		Collection:      contractCollections{},
		Product:         contractCollections{},
		Navigation:      contractNavigation{},
		ProjectID:       "project-1",
		CurrentPath:     "/",
		Lang:            "zh-CN",
		Locales:         []core.LocaleLink{{Lang: "zh-CN", Href: "/", Current: true}, {Lang: "en-US", Href: "/en"}},
		Translate: func(key, fallback string) string {
			if fallback != "" {
				return fallback
			}
			return key
		},
		ImageDefaults: core.ImageDefaults{LazyLoad: true, Skeleton: true},
		Checkout: core.CheckoutInput{
			Countries:      []core.CheckoutCountry{{Code: "CN", Label: "中国"}},
			DefaultCountry: "CN",
		},
	}
	ctx.SetSiteLinkResolver(func(path string) string { return "https://site.test" + path })
	ctx.SetArchiveEntity("product", "product-1")
	return ctx
}

type templateFieldFixture struct {
	name     string
	typ      string
	props    string
	children []string
	want     []string
}

func fixtureDoc(f templateFieldFixture) string {
	children := ""
	if len(f.children) > 0 {
		children = `,"children":[` + strings.Join(f.children, ",") + `]`
	}
	return `{"id":"n1","type":"` + f.typ + `","props":` + f.props + children + `}`
}

const contractTextChild = `{"id":"c1","type":"core.text","props":{"text":"子内容"}}`

var templateFieldFixtures = []templateFieldFixture{
	{name: "heading-highlight", typ: "core.heading", props: `{"text":"高亮标题","tag":"h2","highlightColor":"#fff000","subtitle":"副标题","advanced":{"customId":"hid"}}`, want: []string{"sky-heading-highlight", "副标题", `id="hid"`}},
	{name: "heading-segments", typ: "core.heading", props: `{"text":"逐字标题","textAnim":"chars"}`, want: []string{"sky-h-seg"}},
	{name: "heading-plain", typ: "core.heading", props: `{"text":"普通标题"}`, want: []string{"普通标题"}},
	{name: "image-lightbox", typ: "core.image", props: `{"src":"https://example.test/a.jpg","clickAction":"lightbox","caption":"图注"}`, want: []string{"sky-lightbox", "图注"}},
	{name: "image-link", typ: "core.image", props: `{"src":"https://example.test/b.jpg","clickAction":"link","link":"https://example.test","linkTarget":"blank","linkRel":"nofollow"}`, want: []string{`href="https://example.test"`, "nofollow"}},
	{name: "image-plain", typ: "core.image", props: `{"src":"https://example.test/c.jpg","alt":"图片资源"}`, want: []string{`src="https://example.test/c.jpg"`}},
	{name: "button-suffix", typ: "core.button", props: `{"text":"按钮","icon":{"source":"builtin","name":"arrow-right","position":"suffix"},"advanced":{"customId":"b1"}}`, want: []string{"bt-icon", `id="b1"`}},
	{name: "button-media-prefix", typ: "core.button", props: `{"text":"按钮","icon":{"source":"media","url":"https://example.test/i.png","position":"prefix"}}`, want: []string{"bt-icon"}},
	{name: "container", typ: "core.container", props: `{"tag":"div"}`, children: []string{contractTextChild}},
	{name: "accordion", typ: "core.accordion", props: `{"items":[{"title":"一"}]}`, children: []string{contractTextChild}},
	{name: "tabs", typ: "core.tabs", props: `{"tabs":[{"label":"一"},{"label":"二"}]}`, children: []string{contractTextChild, `{"id":"c2","type":"core.text","props":{"text":"子内容二"}}`}},
	{name: "marquee", typ: "core.marquee", props: `{"direction":"right"}`, children: []string{contractTextChild}},
	{name: "slider", typ: "core.slider", props: `{"showArrows":true,"showDots":true}`, children: []string{contractTextChild}},
	{name: "globalref", typ: "core.globalref", props: `{"blockId":"shared"}`},
	{name: "layoutslot", typ: "core.layoutSlot", props: `{"slot":"header","blockId":"shared"}`},
	{name: "cardstack", typ: "core.cardstack", props: `{"trigger":"hover"}`, children: []string{contractTextChild}},
	{name: "productlist", typ: "core.productList", props: `{"collectionSource":"content:product","layout":"grid","columns":"auto"}`},
	{name: "articlelist", typ: "core.articleList", props: `{"collectionSource":"content:article"}`},
	{name: "product", typ: "core.product", props: `{}`},
	{name: "productcard", typ: "core.productCard", props: `{}`},
	{name: "userforms", typ: "core.userForms", props: `{"mode":"login"}`},
	{name: "checkoutform", typ: "core.checkoutForm", props: `{}`},
	{name: "form", typ: "core.form", props: `{}`},
	{name: "gallery", typ: "core.gallery", props: `{"items":[{"url":"https://example.test/g.jpg","alt":"图集"}],"mode":"grid"}`},
	{name: "table", typ: "core.table", props: `{}`},
	{name: "faq", typ: "core.faq", props: `{"items":[{"question":"问","answer":"答"}]}`},
	{name: "list", typ: "core.list", props: `{"items":[{"text":"项"}]}`},
	{name: "nav", typ: "core.nav", props: `{}`},
	{name: "card-image", typ: "core.card", props: `{"title":"卡片","text":"正文","imageSrc":"https://example.test/c.jpg","label":"查看","buttonLink":"/shop"}`},
	{name: "video-local", typ: "core.video", props: `{"url":"https://example.test/v.mp4","poster":"https://example.test/p.jpg","captionsSrc":"https://example.test/c.vtt","autoplay":true,"loop":true,"muted":true,"controls":true}`},
	{name: "breadcrumb-items", typ: "core.breadcrumb", props: `{"items":[{"label":"产品","url":"/shop"},{"label":"详情"}]}`},
	{name: "divider-text", typ: "core.divider", props: `{"text":"分隔"}`},
	{name: "quote-source", typ: "core.quote", props: `{"text":"引用内容","author":"作者","source":"https://example.test"}`},
	{name: "counter-prefix", typ: "core.counter", props: `{"prefix":"$","suffix":"+","end":100}`},
	{name: "languages", typ: "core.languages", props: `{}`},
}

func TestComponentTemplateFieldContract(t *testing.T) {
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	fixtures := make([]templateFieldFixture, 0, len(core.Types()))
	covered := map[string]bool{}
	for _, f := range templateFieldFixtures {
		fixtures = append(fixtures, f)
		covered[f.typ] = true
	}
	for _, typeName := range core.Types() {
		if !covered[typeName] {
			fixtures = append(fixtures, templateFieldFixture{
				name: typeName, typ: typeName, props: `{}`,
			})
		}
	}

	notConstructed := map[string]bool{}
	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			page := frontendPage(t, "["+fixtureDoc(fixture)+"]")
			node := page.Root[0]
			ctx := fieldContractContext()
			view, verr := NodeViewOf(node, true, ctx)
			if verr != nil {
				t.Fatalf("构建视图失败: %v", verr)
			}
			if view.Template == "incomplete" {
				notConstructed[fixture.typ] = true
				t.Skipf("组件 %s 当前夹具仍为未完成状态，未执行组件模板", fixture.typ)
			}
			html, xerr := executeComponentTemplate(t, set, view)
			if xerr != nil {
				t.Fatalf("直接执行组件模板失败（字段契约错误）: %v", xerr)
			}
			for _, want := range fixture.want {
				if !strings.Contains(html, want) {
					t.Fatalf("分支未按预期执行：缺少 %q\n%s", want, html)
				}
			}
		})
	}
	if len(notConstructed) > 0 {
		t.Logf("明确未构造的组件夹具（不计为覆盖通过）: %v", notConstructed)
	}
}

func executeComponentTemplate(t *testing.T, set *jet.Set, view *core.NodeView) (string, error) {
	t.Helper()
	tpl, err := set.GetTemplate(view.Template)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, view); err != nil {
		return "", err
	}
	return out.String(), nil
}

func TestComponentTemplateFieldContractRejectsTypo(t *testing.T) {
	original, ok := core.OwnedTemplate("heading")
	if !ok {
		t.Fatal("heading 模板未注册")
	}
	page := frontendPage(t, `[{"id":"h1","type":"core.heading","props":{"text":"标题","highlightColor":"#fff"}}]`)
	view, err := NodeViewOf(page.Root[0], true, fieldContractContext())
	if err != nil {
		t.Fatalf("构建 heading 视图: %v", err)
	}

	loader := jet.NewInMemLoader()
	loader.Set("heading", original)
	loader.Set("heading_bad_plain", strings.Replace(original, ".V.Subtitle", ".V.NoSuchSubtitle", 1))
	loader.Set("heading_bad_exclusive", strings.Replace(original, ".V.Highlight", ".V.NoSuchHighlight", 1))
	badSet := jet.NewSet(loader)

	if _, xerr := executeComponentTemplate(t, badSet, &core.NodeView{Template: "heading", V: view.V}); xerr != nil {
		t.Fatalf("原模板执行失败: %v", xerr)
	}
	for _, name := range []string{"heading_bad_plain", "heading_bad_exclusive"} {
		bad := &core.NodeView{Template: name, V: view.V}
		_, xerr := executeComponentTemplate(t, badSet, bad)
		if xerr == nil {
			t.Fatalf("%s 的字段拼写错误未被捕获", name)
		}
		want := "NoSuchSubtitle"
		if name == "heading_bad_exclusive" {
			want = "NoSuchHighlight"
		}
		if !strings.Contains(xerr.Error(), want) {
			t.Fatalf("错误未指向字段 %s: %v", want, xerr)
		}
	}
}
