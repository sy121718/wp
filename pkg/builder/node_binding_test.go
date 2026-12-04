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
