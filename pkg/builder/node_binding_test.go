package builder

import (
	"context"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type stubPropResolver map[string]string

func (r stubPropResolver) ResolveString(field string) (string, error) {
	return r[field], nil
}

type stubDynSource struct {
	typ    string
	fields []string
	items  map[string]map[string]string
}

func (s *stubDynSource) EntityType() string       { return s.typ }
func (s *stubDynSource) FieldWhitelist() []string { return s.fields }
func (s *stubDynSource) ResolverFor(_ context.Context, entityID string) (core.ContentResolver, error) {
	return stubPropResolver(s.items[entityID]), nil
}

func TestNodeBindingsCardCurrentAndExplicitEntity(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewEntitySourceRegistry()
	if err := reg.Register(&stubDynSource{
		typ:    "product",
		fields: []string{"name", "defaultImage", "url", "price", "subtitle"},
		items: map[string]map[string]string{
			"prod-99": {
				"product.name":         "极光机械键盘",
				"product.defaultImage": "https://example.test/kb.jpg",
				"product.url":          "/p/kb",
				"product.price":        "499",
				"product.subtitle":     "",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	doc := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{
			{
				ID:    "card1",
				Type:  "core.card",
				Props: json.RawMessage(`{"layout":"vertical","title":"默认标题","label":"购买"}`),
				Bindings: map[string]core.PropBinding{
					"title":      {Field: "product.name", EntityType: "product", EntityID: "prod-99"},
					"badgeText":  {Field: "product.price", EntityType: "product", EntityID: "prod-99", Before: "¥"},
					"imageSrc":   {Field: "product.defaultImage", EntityType: "product", EntityID: "prod-99"},
					"buttonLink": {Field: "product.url", EntityType: "product", EntityID: "prod-99"},
					"text":       {Field: "product.subtitle", EntityType: "product", EntityID: "prod-99", Fallback: "暂无简介"},
				},
			},
			{
				ID:    "cardHidden",
				Type:  "core.card",
				Props: json.RawMessage(`{"layout":"vertical","title":"可隐藏"}`),
				Bindings: map[string]core.PropBinding{
					"title": {Field: "product.subtitle", EntityType: "product", EntityID: "prod-99", HideWhenEmpty: true},
				},
			},
		},
	}

	compiled, err := Compile(doc, WithComponentSet(set), WithEntitySourceRegistry(reg))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	for _, want := range []string{"极光机械键盘", "¥499", "https://example.test/kb.jpg", "/p/kb", "暂无简介"} {
		if !strings.Contains(compiled.HTML, want) {
			t.Fatalf("编译产物缺少绑定值 %q:\n%s", want, compiled.HTML)
		}
	}
	if !strings.Contains(compiled.CSS, ".sky-c-cardHidden") || !strings.Contains(compiled.CSS, "display: none !important") {
		t.Fatalf("HideWhenEmpty 为空时应输出隐藏规则，实际 CSS:\n%s", compiled.CSS)
	}

	refs := CollectBoundEntities(doc.Root)
	if len(refs) != 1 || refs[0].EntityType != "product" || refs[0].EntityID != "prod-99" {
		t.Fatalf("CollectBoundEntities = %+v", refs)
	}
	if err := ValidateFieldRefs(doc, "", reg); err != nil {
		t.Fatalf("跨实体指定 ID 绑定校验不应失败: %v", err)
	}
}

func TestNodeBindingsVariantMarksOnGenericComponents(t *testing.T) {
	core.RegisterVariantFields(func(entityType, field string) string {
		if entityType != "product" {
			return ""
		}
		switch field {
		case "priceRange":
			return core.VariantFieldPrice
		case "defaultImage":
			return core.VariantFieldImage
		}
		return ""
	})

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewEntitySourceRegistry()
	if err := reg.Register(&stubDynSource{
		typ:    "product",
		fields: []string{"priceRange", "defaultImage"},
		items: map[string]map[string]string{"p1": {
			"product.priceRange":   "199.00",
			"product.defaultImage": "https://example.test/v.png",
		}},
	}); err != nil {
		t.Fatal(err)
	}

	doc := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{
			{
				ID:       "priceText",
				Type:     "core.text",
				Props:    json.RawMessage(`{"text":"价格"}`),
				Bindings: map[string]core.PropBinding{"text": {Field: "product.priceRange", EntityType: "product", EntityID: "p1", Before: "¥", After: "起"}},
			},
			{
				ID:       "mainImage",
				Type:     "core.image",
				Props:    json.RawMessage(`{"src":{"desktop":""},"alt":"主图"}`),
				Bindings: map[string]core.PropBinding{"src": {Field: "product.defaultImage", EntityType: "product", EntityID: "p1"}},
			},
		}}
	cp, err := Compile(doc, WithComponentSet(set), WithEntitySourceRegistry(reg))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	for _, want := range []string{
		"data-sky-variant-field=\"price\"",
		"data-sky-variant-before=\"¥\"",
		"data-sky-variant-after=\"起\"",
		"data-sky-variant-field=\"image\"",
	} {
		if !strings.Contains(cp.HTML, want) {
			t.Fatalf("编译产物缺少规格联动标记 %q:\n%s", want, cp.HTML)
		}
	}
}

func TestNodeBindingsHideWhenEmptyOnNestedContainerProp(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewEntitySourceRegistry()
	if err := reg.Register(&stubDynSource{
		typ:    "product",
		fields: []string{"defaultImage"},
		items:  map[string]map[string]string{"p1": {"product.defaultImage": ""}},
	}); err != nil {
		t.Fatal(err)
	}

	doc := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{{
			ID:       "bgAuto",
			Type:     "core.container",
			Props:    json.RawMessage(`{"visual":{"bgType":{"desktop":"image"},"bgImage":{"desktop":"https://example.test/fallback.png"}}}`),
			Bindings: map[string]core.PropBinding{"visual.bgImage": {Field: "product.defaultImage", EntityType: "product", EntityID: "p1", HideWhenEmpty: true}},
		}},
	}
	cp, err := Compile(doc, WithComponentSet(set), WithEntitySourceRegistry(reg))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if !strings.Contains(cp.CSS, ".sky-c-bgAuto") || !strings.Contains(cp.CSS, "display: none !important") {
		t.Fatalf("嵌套属性为空且 HideWhenEmpty 时应隐藏容器节点，实际 CSS:\n%s", cp.CSS)
	}
	// 隐藏语义是 CSS 隐藏而不是删节点：编辑器与文档仍要保留原 props，这里只守「不占位」。
	if !strings.Contains(cp.HTML, "sky-c-bgAuto") {
		t.Fatalf("节点应照常输出，实际:\n%s", cp.HTML)
	}
}

func TestNodeBindingsImageResponsiveAndRejectsUnlistedField(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewEntitySourceRegistry()
	_ = reg.Register(&stubDynSource{
		typ:    "product",
		fields: []string{"defaultImage"},
		items:  map[string]map[string]string{"p1": {"product.defaultImage": "https://example.test/p1.png"}},
	})

	good := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{{
			ID:       "img1",
			Type:     "core.image",
			Props:    json.RawMessage(`{"src":{"desktop":""},"alt":"pic"}`),
			Bindings: map[string]core.PropBinding{"src": {Field: "product.defaultImage", EntityType: "product", EntityID: "p1"}},
		}},
	}
	cp, err := Compile(good, WithComponentSet(set), WithEntitySourceRegistry(reg))
	if err != nil {
		t.Fatalf("图片响应式动态绑定失败: %v", err)
	}
	if !strings.Contains(cp.HTML, "https://example.test/p1.png") {
		t.Fatalf("图片输出未命中绑定图: %s", cp.HTML)
	}

	bad := &Page{Root: []*core.Node{{
		ID:       "img2",
		Type:     "core.card",
		Bindings: map[string]core.PropBinding{"title": {Field: "product.secretCost", EntityType: "product", EntityID: "p1"}},
	}}}
	if _, err := Compile(bad, WithComponentSet(set), WithEntitySourceRegistry(reg)); err == nil {
		t.Fatal("白名单外字段应拒绝")
	}
}
type variantCurrentResolver struct{}

func (variantCurrentResolver) ResolveString(field string) (string, error) {
	switch field {
	case "product.priceRange":
		return "99.00", nil
	case "product.sku":
		return "SKU-1", nil
	}
	return "", nil
}

// 详情页绑定的是当前实体（没有 entityType/entityId）：字段前缀就是实体类型，
// 通用组件照样要带联动标记，否则买家切换规格时价格不会动。
func TestNodeBindingsVariantMarksCurrentEntity(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{{
			ID: "price", Type: "core.heading",
			Props:    json.RawMessage(`{"text":"价格","tag":"h3"}`),
			Bindings: map[string]core.PropBinding{"text": {Field: "product.priceRange", Before: "¥"}},
		}},
	}
	cp, err := Compile(page, WithComponentSet(set), WithContentResolver(variantCurrentResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	for _, want := range []string{`data-sky-variant-field="price"`, `data-sky-variant-before="¥"`} {
		if !strings.Contains(cp.HTML, want) {
			t.Fatalf("详情页当前实体绑定缺少联动标记 %q:\n%s", want, cp.HTML)
		}
	}
}

// 集合项内绑定的是各自不同的实体：详情页同屏有相关商品卡片时不能跟着当前规格一起换价。
func TestNodeBindingsVariantSkipsCollectionItems(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{{
			ID: "card-price", Type: "core.heading",
			Props:    json.RawMessage(`{"text":"价格","tag":"h3"}`),
			Bindings: map[string]core.PropBinding{"text": {Field: "product.priceRange"}},
		}},
	}
	item := core.ItemScope{Inner: variantCurrentResolver{}, Item: map[string]any{"priceRange": "99.00"}, Prefix: "product"}
	cp, err := Compile(page, WithComponentSet(set), WithContentResolver(item))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if strings.Contains(cp.HTML, "data-sky-variant-field") {
		t.Fatalf("集合项内的绑定不该带页面级联动标记:\n%s", cp.HTML)
	}
	if !strings.Contains(cp.HTML, "99.00") {
		t.Fatalf("集合项绑定仍应解析出自身实体的值:\n%s", cp.HTML)
	}
}

func TestNodeBindingsTableAndListKV(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewEntitySourceRegistry()
	if err := reg.Register(&stubDynSource{
		typ:    "product",
		fields: []string{"attributes", "specs", "emptyAttrs"},
		items: map[string]map[string]string{
			"p1": {
				"product.attributes": `[{"label":"材质","value":"铝合金"},{"label":"重量","value":"180g"}]`,
				"product.specs":      `[{"key":"color","name":"颜色","values":["黑","银"]}]`,
				"product.emptyAttrs": `[]`,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	page := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{
			{
				ID:    "tbl-kv",
				Type:  "core.table",
				Props: json.RawMessage(`{"headers":["项目","参数"],"rows":[["占位","0"]]}`),
				Bindings: map[string]core.PropBinding{
					"rows": {Field: "product.attributes", EntityType: "product", EntityID: "p1"},
				},
			},
			{
				ID:    "list-kv",
				Type:  "core.list",
				Props: json.RawMessage(`{"style":"icon","items":[{"icon":"check","text":"占位"}]}`),
				Bindings: map[string]core.PropBinding{
					"items": {Field: "product.specs", EntityType: "product", EntityID: "p1"},
				},
			},
			{
				ID:    "tbl-empty-hidden",
				Type:  "core.table",
				Props: json.RawMessage(`{"headers":["项目","参数"],"rows":[["占位","0"]]}`),
				Bindings: map[string]core.PropBinding{
					"rows": {Field: "product.emptyAttrs", EntityType: "product", EntityID: "p1", HideWhenEmpty: true},
				},
			},
		},
	}

	cp, err := Compile(page, WithComponentSet(set), WithEntitySourceRegistry(reg))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	for _, want := range []string{"材质", "铝合金", "重量", "180g", "颜色：黑 / 银"} {
		if !strings.Contains(cp.HTML, want) {
			t.Fatalf("编译产物缺少 kv[] 绑定值 %q:\n%s", want, cp.HTML)
		}
	}
	tblStart := strings.Index(cp.HTML, "sky-c-tbl-kv")
	tblEnd := strings.Index(cp.HTML, "sky-c-tbl-empty-hidden")
	if tblStart < 0 || tblEnd < tblStart || strings.Contains(cp.HTML[tblStart:tblEnd], "占位") {
		t.Fatalf("tbl-kv 与 list-kv 占位静态行/项应已被 kv[] 替换，实际 HTML:\n%s", cp.HTML)
	}
	if !strings.Contains(cp.CSS, ".sky-c-tbl-empty-hidden") || !strings.Contains(cp.CSS, "display: none !important") {
		t.Fatalf("空 kv[] 且 HideWhenEmpty 时应输出隐藏 CSS，实际 CSS:\n%s", cp.CSS)
	}
}

func TestVariantTextTargetsAndZeroByteTreeShake(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{
			{
				ID:       "hd-hl",
				Type:     "core.heading",
				Props:    json.RawMessage(`{"text":"价格","tag":"h2","subtitle":"现价","highlightColor":"#fef08a"}`),
				Bindings: map[string]core.PropBinding{"text": {Field: "product.priceRange", Before: "¥"}},
			},
			{
				ID:       "bd-dot",
				Type:     "core.badge",
				Props:    json.RawMessage(`{"text":"¥99","dot":true}`),
				Bindings: map[string]core.PropBinding{"text": {Field: "product.priceRange", Before: "¥"}},
			},
			{
				ID:       "btn-icon",
				Type:     "core.button",
				Props:    json.RawMessage(`{"text":"立即购买","action":"internal","value":"/buy","iconPrefix":"check"}`),
				Bindings: map[string]core.PropBinding{"text": {Field: "product.priceRange", Before: "¥"}},
			},
		},
	}
	cp, err := Compile(page, WithComponentSet(set), WithContentResolver(variantCurrentResolver{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	for _, want := range []string{
		`<span class="sky-heading-highlight" data-sky-variant-text>`,
		`<span class="sky-badge-dot" aria-hidden="true"></span><span data-sky-variant-text>`,
		`<span class="bt-text" data-sky-variant-text>`,
	} {
		if !strings.Contains(cp.HTML, want) {
			t.Fatalf("变体绑定内层文本宿主标记缺失 %q:\n%s", want, cp.HTML)
		}
	}

	plain := &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root: []*core.Node{{
			ID:    "plain-h",
			Type:  "core.heading",
			Props: json.RawMessage(`{"text":"静态文章页","tag":"h1"}`),
		}},
	}
	plainCP, err := Compile(plain, WithComponentSet(set))
	if err != nil {
		t.Fatalf("静态页 Compile 失败: %v", err)
	}
	_, variantJS, err := uiAssetsFor(collectHTMLFeatures(cp.HTML), "", uiSrcForTest())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(variantJS, "/* site-variant */") {
		t.Fatalf("带变体标记的页面应注入 site-variant 增强脚本:\n%s", variantJS)
	}
	_, plainJS, err := uiAssetsFor(collectHTMLFeatures(plainCP.HTML), "", uiSrcForTest())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plainCP.HTML, "data-sky-variant-field") || strings.Contains(plainJS, "/* site-variant */") {
		t.Fatalf("不含变体标记的静态页应为 0 字节变体脚本:\nHTML=%s\nJS=%s", plainCP.HTML, plainJS)
	}
}
