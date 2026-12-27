package editor_test

import (
	"context"
	"testing"

	"go_wp/pkg/builder/editor"
	json "go_wp/pkg/jsonx"
)

// 文章选择器（articlepicker）：值仍是普通字符串（逗号分隔文章 uuid，顺序即展示顺序），
// 服务端只给一个 slot 挂载点 —— 面板由浏览器侧的 controls/listpicker.ts 渲染。
const articlePickerSchema = `[
 {"key":"pickedIds","kind":"articlepicker","label":"指定文章","section":"content"}
]`

func TestArticlePickerFieldIsSlot(t *testing.T) {
	doc := &editor.DocNode{ID: "al1", Type: "core.articleList",
		Props: json.RawMessage(`{"pickedIds":"a1111111-1111-4111-8111-111111111111,b2222222-2222-4222-8222-222222222222"}`)}
	sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
		Node:    doc,
		Schemas: map[string]json.RawMessage{"core.articleList": json.RawMessage(articlePickerSchema)},
	})
	if err != nil {
		t.Fatalf("构建检查器失败: %v", err)
	}
	var got *editor.InspectorField
	for _, s := range sections {
		for i := range s.Fields {
			if s.Fields[i].Key == "pickedIds" {
				got = &s.Fields[i]
			}
		}
	}
	if got == nil {
		t.Fatalf("文章选择器字段未渲染: %+v", sections)
	}
	if got.UI != "articlepicker" {
		t.Errorf("UI = %q，期望 articlepicker", got.UI)
	}
	if got.Slot != "articlepicker" {
		t.Errorf("Slot = %q，期望 articlepicker（浏览器侧按 slot 填充面板）", got.Slot)
	}
	want := "a1111111-1111-4111-8111-111111111111,b2222222-2222-4222-8222-222222222222"
	if got.Value != want {
		t.Errorf("Value = %q，期望原样透传的选择值 %q", got.Value, want)
	}
}

// 还没选任何文章也要出现在面板里：空值不是「不渲染」的理由，
// 否则作者新建组件后根本找不到入口。
func TestArticlePickerFieldShownWhenEmpty(t *testing.T) {
	doc := &editor.DocNode{ID: "al2", Type: "core.articleList", Props: json.RawMessage(`{}`)}
	sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
		Node:    doc,
		Schemas: map[string]json.RawMessage{"core.articleList": json.RawMessage(articlePickerSchema)},
	})
	if err != nil {
		t.Fatalf("构建检查器失败: %v", err)
	}
	found := false
	for _, s := range sections {
		for _, f := range s.Fields {
			if f.Key == "pickedIds" {
				found = true
				if f.Slot != "articlepicker" {
					t.Errorf("Slot = %q，期望 articlepicker", f.Slot)
				}
				if f.Value != "" {
					t.Errorf("空值时 Value 应为空串，实际 %q", f.Value)
				}
			}
		}
	}
	if !found {
		t.Fatal("未选文章时字段仍必须渲染")
	}
}

func TestProductPickerFieldPreservesOrderAndEmptySelection(t *testing.T) {
	const schema = `[{"key":"pickedIds","kind":"productpicker","label":"指定商品","section":"collection"}]`
	for _, ids := range []string{"", "b2222222-2222-4222-8222-222222222222,a1111111-1111-4111-8111-111111111111"} {
		sections, err := editor.BuildInspectorSections(context.Background(), editor.InspectorInput{
			Node:    &editor.DocNode{ID: "products", Type: "core.productList", Props: json.RawMessage(`{"dataMode":"collection","collectionSource":"content:product","pickedIds":"` + ids + `"}`)},
			Schemas: map[string]json.RawMessage{"core.productList": json.RawMessage(schema)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(sections) != 1 || len(sections[0].Fields) != 1 {
			t.Fatalf("选择器字段缺失或重复：%+v", sections)
		}
		field := sections[0].Fields[0]
		if field.UI != "productpicker" || field.Slot != "productpicker" || field.Value != ids {
			t.Fatalf("选择器挂载点或回显值错误：%+v", field)
		}
	}
}
