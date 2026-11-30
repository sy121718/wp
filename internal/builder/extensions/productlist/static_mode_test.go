package productlist

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// 静态录入是普通页面的默认模式：不声明字段绑定，不查集合解析器，也不触发 422。
func TestStaticModeDefaultNoFieldBindings(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"titleField":"item.name","priceField":"item.priceRange","staticItems":[{"title":"A"}]}`)}
	refs, err := c.FieldBindings(node)
	if err != nil || len(refs) != 0 {
		t.Fatalf("静态模式不应自报字段绑定，实际 %v / %v", refs, err)
	}
	bound := &core.Node{ID: "n2", Type: Type, Props: []byte(`{"dataMode":"collection","titleField":"item.name"}`)}
	refs, err = c.FieldBindings(bound)
	if err != nil || len(refs) != 1 || refs[0].Field != "name" {
		t.Fatalf("数据源模式应保留字段绑定，实际 %v / %v", refs, err)
	}
}

func TestStaticModeBuildViewNineItems(t *testing.T) {
	items := make([]map[string]any, 0, 8)
	for i := 0; i < 8; i++ {
		items = append(items, map[string]any{
			"title": "静态商品", "image": "/img/" + string(rune('a'+i)) + ".jpg",
			"price": "9.90", "tags": "新品,热卖", "link": "/p/" + string(rune('a'+i)),
		})
	}
	raw, err := json.Marshal(map[string]any{"staticItems": items, "titleField": "item.name"})
	if err != nil {
		t.Fatal(err)
	}
	var p Props
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	// 无内容解析器、无集合解析器：静态模式必须照样渲染。
	view, err := BuildView(&core.Node{ID: "n1", Type: Type, Props: raw}, &p, &core.RenderContext{})
	if err != nil {
		t.Fatalf("静态模式不该依赖解析器: %v", err)
	}
	if len(view.Cards) != 8 || view.Empty || view.DataURL != "" {
		t.Fatalf("应渲染 8 条静态卡片且不读远端，实得 %+v", view)
	}
	html := renderProductList(t, view)
	// 模板自身带一份空卡模板，计数时排除它，只看真实渲染结果。
	_, results, _ := strings.Cut(html, `<div data-catalog-results>`)
	if got := strings.Count(results, `<li class="sky-product-list-item"`); got != 8 {
		t.Fatalf("模板应输出 8 张卡，实际 %d:\n%s", got, results)
	}
	if strings.Contains(html, `data-site-read=`) || strings.Contains(html, `data-site-view="catalog"`) {
		t.Fatalf("静态模式不该输出动态取数属性:\n%s", html)
	}
}

func TestStaticModePaginationFromProps(t *testing.T) {
	items := make([]map[string]any, 0, 5)
	for i := 0; i < 5; i++ {
		items = append(items, map[string]any{"title": "商品"})
	}
	raw, err := json.Marshal(map[string]any{"staticItems": items, "page": 2, "pageSize": 2})
	if err != nil {
		t.Fatal(err)
	}
	var p Props
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	view, err := BuildView(&core.Node{ID: "n1", Type: Type, Props: raw}, &p, &core.RenderContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Cards) != 2 || view.TotalItems != 5 || view.TotalPages != 3 || !view.HasPrev || !view.HasNext {
		t.Fatalf("静态分页应按 props 切页：%+v", view)
	}
	html := renderProductList(t, view)
	if !strings.Contains(html, `?page=1`) || !strings.Contains(html, `?page=3`) {
		t.Fatalf("静态页码链接缺失：%s", html)
	}
}

func TestStaticItemsLimitAndLayoutValidation(t *testing.T) {
	items := make([]map[string]any, 0, MaxStaticItems+1)
	for i := 0; i <= MaxStaticItems; i++ {
		items = append(items, map[string]any{"title": "商品"})
	}
	bad := decodePropsOf(t, map[string]any{"staticItems": items})
	if err := validateExtra(&bad, "n1"); err == nil || !strings.Contains(err.Error(), "静态录入商品最多") {
		t.Fatalf("超出静态上限应报错，实际 %v", err)
	}
	for _, layout := range []string{LayoutGrid, LayoutList, LayoutPagedGrid, LayoutCarousel} {
		good := decodePropsOf(t, map[string]any{"layout": layout, "titleField": "item.name"})
		if err := validateExtra(&good, "n1"); err != nil {
			t.Fatalf("布局 %s 应合法: %v", layout, err)
		}
	}
	for _, columns := range []string{"2", "3", "4", "5", "6"} {
		if got := effectiveColumns(&Props{Columns: columns}); got != columns {
			t.Errorf("列数 %s 应生效，实得 %s", columns, got)
		}
	}
}

func TestStaticRepeaterContract(t *testing.T) {
	spec := (&Component{}).AlignedRepeater()
	if spec.AlignKey != "staticItems" || spec.Field != "title" || !spec.Plain {
		t.Fatalf("静态条目面板契约不符: %+v", spec)
	}
	if err := core.ValidateAlignedRepeater(&Props{}, spec); err != nil {
		t.Fatalf("静态条目 DTO 字段类型不合法: %v", err)
	}
}
