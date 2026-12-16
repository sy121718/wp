package core

import (
	"reflect"
	"testing"
)

func TestResolvePathValueNestedAndSlice(t *testing.T) {
	root := map[string]any{
		"product": map[string]any{"title": "嵌套标题"},
		"images": []any{
			map[string]any{"url": "u0"},
			map[string]any{"url": "u1"},
		},
		"tags": []string{"a", "b"},
	}
	cases := []struct {
		path string
		want string
	}{
		{"product.title", "嵌套标题"},
		{"images.0.url", "u0"},
		{"images[1].url", "u1"},
		{"tags.1", "b"},
		{"images.*.url", "u0"},
	}
	for _, tc := range cases {
		if got := ItemFieldText(root, tc.path); got != tc.want {
			t.Errorf("ItemFieldText(%q) = %q，期望 %q", tc.path, got, tc.want)
		}
	}
	if _, ok := ResolvePathValue(root, "missing.path"); ok {
		t.Error("不存在的路径应返回 false")
	}
	if got := FieldValueText([]any{}); got != "" {
		t.Errorf("空切片应输出空串，实际 %q", got)
	}
}

func TestItemFieldTextKeepsTopLevelBehavior(t *testing.T) {
	item := map[string]any{"title": "t", "price": float64(12.5), "flag": true, "list": []any{"first", "second"}}
	cases := map[string]string{
		"title": "t",
		"price": "12.5",
		"flag":  "是",
		"list":  "first",
	}
	for field, want := range cases {
		if got := ItemFieldText(item, field); got != want {
			t.Errorf("ItemFieldText(%q) = %q，期望 %q", field, got, want)
		}
	}
}

type bindingNestedItem struct {
	Title string
}

type bindingNestedProps struct {
	Items []bindingNestedItem
	Meta  map[string]string
}

func TestFieldByPathSplitsNestedAndSliceSegments(t *testing.T) {
	props := bindingNestedProps{
		Items: []bindingNestedItem{{Title: "首项"}, {Title: "次项"}},
		Meta:  map[string]string{"title": "映射标题"},
	}
	for _, tc := range []struct {
		path string
		want string
	}{
		{"Items.0.Title", "首项"},
		{"Items[1].Title", "次项"},
		{"Meta.title", "映射标题"},
	} {
		v, ok := fieldByPath(reflect.ValueOf(props), tc.path)
		if !ok || v.String() != tc.want {
			t.Errorf("fieldByPath(%q) = (%v,%v)，期望 %q", tc.path, v, ok, tc.want)
		}
	}
	if _, ok := fieldByPath(reflect.ValueOf(props), "Items.9.Title"); ok {
		t.Error("越界下标应返回 false")
	}
}

func TestSplitBindingPath(t *testing.T) {
	got := SplitBindingPath("item.images[0].url")
	want := []string{"item", "images", "0", "url"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitBindingPath = %v，期望 %v", got, want)
	}
}
