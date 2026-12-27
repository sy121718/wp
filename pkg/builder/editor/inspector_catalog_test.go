package editor_test

import (
	"context"
	"strings"
	"testing"

	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

func TestInspectorCatalogChoices(t *testing.T) {
	node := &editor.DocNode{ID: "list", Type: "core.productList", Props: json.RawMessage(`{"dataMode":"collection","filterOptions":"color:red","toolbar":"search","filters":"off"}`)}
	schema := json.RawMessage(`[
		{"key":"filters","kind":"text","section":"collection"},
		{"key":"toolbar","kind":"text","section":"collection"},
		{"key":"priceBounds","kind":"text","section":"collection"},
		{"key":"priceSlider","kind":"select","section":"collection"},
		{"key":"ratingOptions","kind":"text","section":"collection"},
		{"key":"filterOptions","kind":"multientityref","section":"collection","options":[{"value":"attribute"}]}
	]`)
	calls := 0
	sections, err := editor.BuildInspectorSections(t.Context(), editor.InspectorInput{
		Node: node, ProjectID: "project",
		Schemas: map[string]json.RawMessage{node.Type: schema},
		Ports: editor.Ports{EntityRefOptions: func(_ context.Context, project, kind, _ string) []editor.InspectorOption {
			calls++
			if project != "project" || kind != "attribute" {
				t.Fatalf("属性上下文错误 %s/%s", project, kind)
			}
			return []editor.InspectorOption{{Group: "颜色", Label: "红色", Value: "color:red"}, {Group: "颜色", Label: "蓝色", Value: "color:blue"}}
		}},
	})
	if err != nil || calls != 1 {
		t.Fatalf("检查器错误 %v，查询次数 %d", err, calls)
	}
	html := renderInspectorFragment(t, node.ID, sections)
	for _, want := range []string{`data-wb-ref="color:red" checked`, `data-wb-ref="color:blue">`, `颜色 · 红色`, `value="categories"`, `value="brands"`, `value="tags"`, `value="attributes"`, `value="search"`, `value="onSale"`, `data-catalog-bound="max"`, `data-catalog-key="ratingOptions"`, `data-wb-path="filters" data-wb-kind="text" value="off"`} {
		if !strings.Contains(html, want) {
			t.Errorf("筛选栏缺少 %q", want)
		}
	}
	if strings.Contains(html, `type="text"`) || strings.Count(html, "价格滑块") != 1 {
		t.Fatalf("不应有手写选项或重复标签 %s", html)
	}
}
