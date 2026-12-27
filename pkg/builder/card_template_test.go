package builder

import (
	"maps"
	"strings"
	"testing"

	"go_wp/internal/builder/commerceport"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

func cardPage(typ, props string) *Page {
	product := typ == "core.productList"
	title, image, summary, link := "article.title", "article.featuredImage", "article.excerpt", "item.url"
	if product {
		title, image, summary, link = "product.name", "product.defaultImage", "product.price", "product.url"
	}
	bound := func(id, kind, props, key, field string) *core.Node {
		return &core.Node{ID: id, Type: kind, Props: json.RawMessage(props), Bindings: map[string]core.PropBinding{key: {Field: field, HideWhenEmpty: true}}}
	}
	photo := bound("cover", "core.image", "{}", "src", image)
	photo.Bindings["alt"] = core.PropBinding{Field: title}
	body := &core.Node{ID: "card", Type: "core.container", Props: json.RawMessage(`{"tag":"div","layout":{"engine":"flex","flex":{"direction":{"desktop":"column"},"gap":{"desktop":"10px"}}}}`), Children: []*core.Node{
		photo, bound("title", "core.heading", `{"tag":"h3"}`, "text", title), bound("summary", "core.text", `{"mode":"plaintext"}`, "text", summary), bound("detail", "core.button", `{"text":"详情","action":"internal","value":"/"}`, "value", link),
	}}
	return &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}, Root: []*core.Node{{ID: "list", Type: typ, Props: json.RawMessage(props), Children: []*core.Node{body}}}}
}

func TestCardTemplateLoop(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, typ, props string
		rows             []map[string]any
		needle           []string
	}{
		{"文章分页", "core.articleList", `{"collectionSource":"content:article","display":"paged","pageSize":1,"linkPrefix":"/blog"}`, []map[string]any{{"title": "标题甲", "excerpt": "摘要一", "slug": "a"}, {"title": "标题乙", "slug": "b", "featuredImage": "https://img.test/b.png"}}, []string{"摘要一", "data-sky-al-pager", "/blog/b", "https://img.test/b.png"}},
		{"文章轮播", "core.articleList", `{"collectionSource":"content:article","display":"carousel"}`, []map[string]any{{"title": "标题甲"}, {"title": "标题乙"}}, []string{"data-imgcarousel-track"}},
		{"静态文章", "core.articleList", `{"dataMode":"static","staticItems":[{"title":"标题甲"},{"title":"标题乙"}]}`, nil, nil},
		{"商品筛选", "core.productList", `{"collectionSource":"content:product","pageSize":2,"toolbar":"sort"}`, []map[string]any{{"id": "a", "name": "标题甲", "priceRange": "99", "url": "/a"}, {"id": "b", "name": "标题乙", "priceRange": "29", "url": "/b", "images": []string{"https://img.test/b.png"}}}, []string{"data-catalog-query", "data-catalog-pager", "data-card-node=\"title\"", "https://img.test/b.png", "99.00", "29.00", "/b"}},
		{"静态商品", "core.productList", `{"dataMode":"static","staticItems":[{"title":"标题甲","price":"19.5"},{"title":"标题乙","price":"10"}]}`, nil, []string{"19.50", "10.00"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &loopCollectionSource{items: tc.rows}
			doc := cardPage(tc.typ, tc.props)
			before, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			build := func() string {
				page, err := ParsePage(before)
				if err != nil {
					t.Fatal(err)
				}
				result, err := Compile(page, WithComponentSet(set), WithCollectionResolver(src))
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(result.CSS, ".sky-c-cover {\n  display: none !important") {
					t.Fatal("某项缺图不能隐藏所有图片")
				}
				return result.HTML
			}
			html := build()
			if html != build() {
				t.Fatal("相同文档重复编译不稳定")
			}
			if tc.rows != nil && src.calls != 2 || tc.rows == nil && src.calls != 0 {
				t.Fatalf("额外取数 %d", src.calls)
			}
			for _, needle := range append(tc.needle, "标题甲", "标题乙", "sky-c-title", "sky-c-card") {
				if !strings.Contains(html, needle) {
					t.Fatalf("缺少 %s，实际 %s", needle, html)
				}
			}
		})
	}
}

func TestCardTemplateSampleScope(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"core.productList", "core.articleList"} {
		doc := cardPage(typ, `{"dataMode":"static"}`)
		canvas, err := Compile(doc, WithComponentSet(set), WithCanvasSlotFrames())
		if err != nil {
			t.Fatal(err)
		}
		static, err := Compile(doc, WithComponentSet(set))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(canvas.HTML, `data-sky-loop-sample="1"`) || strings.Contains(static.HTML, "data-sky-loop-sample") || strings.Contains(static.HTML, "示例") {
			t.Fatal(canvas.HTML, static.HTML)
		}
		frozen, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := FreezeNodeBindings(frozen, &core.RenderContext{Content: stubPropResolver{"article.title": "页面标题", "product.name": "页面商品"}})
		if err != nil {
			t.Fatal(err)
		}
		saved, err := ParsePage(raw)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Root[0].Children[0].Children[1].Bindings["text"].Field == "" {
			t.Fatal("外层实体不应固化循环内绑定")
		}
	}
}

func TestCardTemplateCatalogScope(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	doc := cardPage("core.productList", `{"collectionSource":"content:product","pageSize":2,"quickView":true}`)
	doc.Root[0].Children[0].Children[1].Props = json.RawMessage(`{"tag":"h3","advanced":{"fontSize":{"desktop":"33px","mobile":"23.5px"}}}`)
	src := &loopCollectionSource{items: []map[string]any{
		{"id": "a", "name": "第一件", "url": "/a", "priceRange": "290.91", "comparePrice": "495.73"},
		{"id": "b", "name": "第二件", "url": "/b", "priceRange": "420.28", "images": []string{"https://img.test/item-b.png"}},
	}}
	result, err := Compile(doc, WithComponentSet(set), WithCollectionResolver(src), WithRenderAttachment(func(ctx *core.RenderContext) {
		commerceport.SetCommerce(ctx, commerceport.CommerceSettings{CatalogMode: true})
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"290.91", "495.73", "420.28"} {
		if strings.Contains(result.HTML, value) {
			t.Errorf("目录模式不应输出价格 %s", value)
		}
	}
	for _, value := range []string{"data-catalog-hide-prices", "第一件", "第二件", "https://img.test/item-b.png"} {
		if !strings.Contains(result.HTML, value) {
			t.Errorf("目录模式缺少 %s", value)
		}
	}
	if strings.Count(result.HTML, "sky-c-title") != 3 || strings.Count(result.HTML, "sky-c-cover") != 2 {
		t.Error("应渲染两份标题和一张有效封面，并各保留一份换页模板")
	}
	for _, value := range []string{"font-size: 33px", "font-size: 23.5px"} {
		if strings.Count(result.CSS, value) != 1 {
			t.Errorf("所有卡片应共用一条样式 %s，实际 %d", value, strings.Count(result.CSS, value))
		}
	}
}

func TestListSourceSwitch(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := ComponentSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		typ, source string
		row         map[string]any
	}{
		{"core.articleList", "content:article", map[string]any{"title": "后台条目", "slug": "post"}},
		{"core.productList", "content:product", map[string]any{"id": "p1", "name": "后台条目", "priceRange": "22", "url": "/p"}},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			meta, ok := core.PaletteOf(tc.typ)
			if !ok || meta.DefaultProps["dataMode"] != "collection" || meta.DefaultProps["collectionSource"] != tc.source {
				t.Fatalf("组件库应默认使用 %s", tc.source)
			}
			props := maps.Clone(meta.DefaultProps)
			props["staticItems"] = []map[string]any{{"title": "手动条目"}}
			src := &loopCollectionSource{items: []map[string]any{tc.row}}
			compile := func() (string, error) {
				t.Helper()
				raw, err := json.Marshal(props)
				if err != nil {
					t.Fatal(err)
				}
				page := cardPage(tc.typ, string(raw))
				page.Root[0].Children = nil
				out, err := Compile(page, WithComponentSet(set), WithCollectionResolver(src))
				if err != nil {
					return "", err
				}
				return out.HTML, nil
			}
			for _, step := range []struct {
				mode, source, want, absent string
				calls                      int
			}{
				{"collection", tc.source, "后台条目", "手动条目", 1},
				{"static", "", "手动条目", "后台条目", 1},
				{"collection", tc.source, "后台条目", "手动条目", 2},
			} {
				props["dataMode"], props["collectionSource"] = step.mode, step.source
				html, err := compile()
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(html, step.want) || strings.Contains(html, step.absent) || src.calls != step.calls {
					t.Fatalf("%s 取数异常，调用 %d 次，内容 %s", step.mode, src.calls, html)
				}
				raw, err := json.Marshal(props)
				if err != nil {
					t.Fatal(err)
				}
				sections, err := editor.BuildInspectorSections(t.Context(), editor.InspectorInput{
					Node: &editor.DocNode{ID: "list", Type: tc.typ, Props: raw}, Schemas: schemas,
				})
				if err != nil {
					t.Fatal(err)
				}
				fields := map[string]editor.InspectorField{}
				for _, sec := range sections {
					for _, field := range sec.Fields {
						fields[field.Key] = field
					}
				}
				if f := fields["dataMode"]; f.Value != step.mode || f.UI != "segment" {
					t.Fatalf("来源选择控件 %q %q", f.Value, f.UI)
				}
				if _, ok := fields["collectionSource"]; ok {
					t.Fatal("不应出现固定来源下拉框")
				}
				if (fields["__repeater"].Repeater != nil) != (step.mode == "static") {
					t.Fatal("手动条目面板与模式不一致")
				}
				if _, ok := fields["collectionLimit"]; ok != (step.mode == "collection") {
					t.Fatal("后台取数条件与模式不一致")
				}
				if step.mode == "static" {
					for key := range fields {
						if strings.HasPrefix(key, "filter") || strings.HasSuffix(key, "Field") || key == "pickedIds" {
							t.Errorf("手动模式出现后台字段 %q", key)
						}
					}
				}
			}
			delete(props, "collectionSource")
			if _, err := compile(); err == nil || !strings.Contains(err.Error(), "数据源绑定需要选择") {
				t.Fatalf("缺失集合源应报错，得到 %v", err)
			}
		})
	}
}
