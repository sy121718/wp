package productcard

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestProductCardStaticModeNoContentResolver(t *testing.T) {
	raw := json.RawMessage(`{"dataMode":"static","staticItem":{"title":"手工商品","image":"/img/p.jpg","price":"9.90","tags":"新品","link":"/p/1"},"currency":"¥"}`)
	var p Props
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildView(&p, nil, nil); err == nil {
		t.Fatal("集合模式仍应要求内容解析器")
	}
	v := buildStaticView(&p, nil)
	if v.Title != "手工商品" || v.Price != "¥9.90" || len(v.Tags) != 1 || v.Href != "/p/1" {
		t.Fatalf("静态商品卡映射不符: %+v", v)
	}
	node := &core.Node{ID: "pc1", Type: Type, Props: raw}
	nv, err := nodeViewOf(node, true, &core.RenderContext{Context: context.Background(), CSS: core.NewCSSBuckets()})
	if err != nil || nv == nil {
		t.Fatalf("静态模式不该依赖内容解析器: %v", err)
	}
	if src, ok := core.OwnedTemplate("product_card"); !ok || src == "" {
		t.Fatal("product_card 模板未注册")
	}
}

func TestProductCardStaticModeNoFieldBindings(t *testing.T) {
	node := &core.Node{ID: "pc1", Type: Type, Props: []byte(`{"dataMode":"static","staticItem":{"title":"A"}}`)}
	refs, err := (&Component{}).FieldBindings(node)
	if err != nil || len(refs) != 0 {
		t.Fatalf("静态模式不应自报字段绑定，实际 %v / %v", refs, err)
	}
}
