package productcard

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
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

func TestProductCardConditionalControlsAndInspectorVisibility(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range controls {
		byKey[c.Key] = c
	}
	staticKeys := []string{
		"staticItem.title", "staticItem.image", "staticItem.imageAlt",
		"staticItem.price", "staticItem.comparePrice", "staticItem.tags", "staticItem.link",
	}
	for _, k := range staticKeys {
		ctl, ok := byKey[k]
		if !ok || ctl.Label == "" || core.ShowIfExpr(ctl.ShowIf) != "dataMode:static" {
			t.Fatalf("静态字段 %s 声明不符: %+v", k, ctl)
		}
	}
	collectionKeys := []string{
		"imageField", "imageAltField", "titleField",
		"priceField", "comparePriceField", "tagsField", "linkField",
	}
	for _, k := range collectionKeys {
		ctl, ok := byKey[k]
		if !ok || ctl.Label == "" || core.ShowIfExpr(ctl.ShowIf) != "dataMode:collection" {
			t.Fatalf("集合字段 %s 声明不符: %+v", k, ctl)
		}
	}

	schemaRaw, err := core.SchemaJSON(&Props{})
	if err != nil {
		t.Fatalf("SchemaJSON 失败: %v", err)
	}
	inspect := func(propsJSON string) map[string]editor.InspectorField {
		secs, berr := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
			Node:    &editor.DocNode{ID: "pc1", Type: Type, Props: json.RawMessage(propsJSON)},
			Schemas: map[string]json.RawMessage{Type: schemaRaw},
			Tab:     "content",
		})
		if berr != nil {
			t.Fatalf("BuildInspectorSections 失败: %v", berr)
		}
		out := map[string]editor.InspectorField{}
		for _, s := range secs {
			for _, f := range s.Fields {
				out[f.Key] = f
			}
		}
		return out
	}

	// 默认（dataMode=collection）：静态字段隐藏、绑定字段可见。
	defFields := inspect(`{}`)
	if !defFields["staticItem.title"].CondHidden || defFields["titleField"].CondHidden {
		t.Fatalf("默认集合模式下显隐错误: staticItem.title=%+v titleField=%+v", defFields["staticItem.title"], defFields["titleField"])
	}
	// 切到 static：静态字段可见、绑定字段隐藏。
	stFields := inspect(`{"dataMode":"static"}`)
	if stFields["staticItem.title"].CondHidden || !stFields["titleField"].CondHidden {
		t.Fatalf("静态模式下显隐错误: staticItem.title=%+v titleField=%+v", stFields["staticItem.title"], stFields["titleField"])
	}
}
