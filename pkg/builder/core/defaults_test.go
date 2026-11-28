package core

import (
	"testing"

	json "go_wp/pkg/jsonx"
)

type defaultsFakeComponent struct{}

type defaultsFakeProps struct {
	Text   string         `json:"text"`
	Tag    string         `json:"tag"`
	List   []any          `json:"list"`
	Nested map[string]any `json:"nested"`
}

func (defaultsFakeComponent) Type() string { return "core.test_defaults" }

func (defaultsFakeComponent) PropsSpec() any { return &defaultsFakeProps{} }

func (defaultsFakeComponent) Validate(_ *Node, _ map[string]bool) error { return nil }

func (defaultsFakeComponent) Palette() PaletteMeta {
	return PaletteMeta{
		Type:        "core.test_defaults",
		DisplayName: "默认值测试",
		Category:    PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text": "默认标题",
			"tag":  "h2",
			"list": []any{map[string]any{"label": "默认项"}},
			"nested": map[string]any{
				"engine": "flex",
				"gap":    "16px",
			},
		},
	}
}

func TestMergeDefaults(t *testing.T) {
	defaults := map[string]any{
		"text":   "默认标题",
		"count":  float64(3),
		"flag":   false,
		"list":   []any{"默认项"},
		"nested": map[string]any{"engine": "flex", "gap": "16px", "inner": map[string]any{"x": "y"}},
	}

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "空载荷整体补默认", raw: ``, want: `{"count":3,"flag":false,"list":["默认项"],"nested":{"engine":"flex","gap":"16px","inner":{"x":"y"}},"text":"默认标题"}`},
		{name: "缺键才补", raw: `{"text":"自定义"}`, want: `{"count":3,"flag":false,"list":["默认项"],"nested":{"engine":"flex","gap":"16px","inner":{"x":"y"}},"text":"自定义"}`},
		{name: "显式空字符串保留", raw: `{"text":""}`, want: `{"count":3,"flag":false,"list":["默认项"],"nested":{"engine":"flex","gap":"16px","inner":{"x":"y"}},"text":""}`},
		{name: "显式 null 保留", raw: `{"text":null}`, want: `{"count":3,"flag":false,"list":["默认项"],"nested":{"engine":"flex","gap":"16px","inner":{"x":"y"}},"text":null}`},
		{name: "显式零值保留", raw: `{"count":0,"flag":true}`, want: `{"count":0,"flag":true,"list":["默认项"],"nested":{"engine":"flex","gap":"16px","inner":{"x":"y"}},"text":"默认标题"}`},
		{name: "已有数组整体保留", raw: `{"list":[]}`, want: `{"count":3,"flag":false,"list":[],"nested":{"engine":"flex","gap":"16px","inner":{"x":"y"}},"text":"默认标题"}`},
		{name: "嵌套对象递归补缺", raw: `{"nested":{"gap":"24px"}}`, want: `{"count":3,"flag":false,"list":["默认项"],"nested":{"engine":"flex","gap":"24px","inner":{"x":"y"}},"text":"默认标题"}`},
		{name: "嵌套显式空值保留", raw: `{"nested":{"engine":null}}`, want: `{"count":3,"flag":false,"list":["默认项"],"nested":{"engine":null,"gap":"16px","inner":{"x":"y"}},"text":"默认标题"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MergePropsDefaults(json.RawMessage(tc.raw), defaults)
			if err != nil {
				t.Fatalf("MergePropsDefaults: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("合并结果 = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestMergeDefaultsKeepsDeviceGapsOpen(t *testing.T) {
	// 三端值的缺失端表示「继承上一档」：默认值只补作者已经写出来的那一端内部，
	// 绝不把缺失端填成组件默认值，否则「清空平板」永远回不到桌面的值。
	defaults := map[string]any{
		"advanced": map[string]any{
			"height": map[string]any{"desktop": "120px", "tablet": "90px", "mobile": "64px"},
			"padding": map[string]any{
				"desktop": map[string]any{"top": "32px", "right": "32px", "bottom": "32px", "left": "32px"},
			},
		},
	}

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "整块缺失才补三端默认", raw: `{}`, want: `{"advanced":{"height":{"desktop":"120px","mobile":"64px","tablet":"90px"},"padding":{"desktop":{"bottom":"32px","left":"32px","right":"32px","top":"32px"}}}}`},
		{name: "只写桌面端不回填窄端", raw: `{"advanced":{"height":{"desktop":"140px"}}}`, want: `{"advanced":{"height":{"desktop":"140px"},"padding":{"desktop":{"bottom":"32px","left":"32px","right":"32px","top":"32px"}}}}`},
		{name: "已写端内部仍补缺角", raw: `{"advanced":{"height":{"desktop":"140px"},"padding":{"desktop":{"top":"8px"}}}}`, want: `{"advanced":{"height":{"desktop":"140px"},"padding":{"desktop":{"bottom":"32px","left":"32px","right":"32px","top":"8px"}}}}`},
		{name: "显式空串同样视为已写端", raw: `{"advanced":{"height":{"desktop":"140px","tablet":""}}}`, want: `{"advanced":{"height":{"desktop":"140px","tablet":""},"padding":{"desktop":{"bottom":"32px","left":"32px","right":"32px","top":"32px"}}}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MergePropsDefaults(json.RawMessage(tc.raw), defaults)
			if err != nil {
				t.Fatalf("MergePropsDefaults: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("合并结果 = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestMergeDefaultsRejectsIllegalPayload(t *testing.T) {
	defaults := map[string]any{"text": "默认"}
	for _, raw := range []string{`not-json`, `[]`, `"str"`, `5`, `null`} {
		if _, err := MergePropsDefaults(json.RawMessage(raw), defaults); err == nil {
			t.Fatalf("非法载荷 %s 不得被默认值掩盖", raw)
		}
	}
}

func TestNodeDefaults(t *testing.T) {
	Register(defaultsFakeComponent{}, fakeNodeView)
	defer delete(registry, "core.test_defaults")

	node := &Node{ID: "n1", Type: "core.test_defaults", Props: json.RawMessage(`{"text":"自定义"}`)}
	before := string(node.Props)
	copied, err := NodeWithDefaults(node)
	if err != nil {
		t.Fatalf("NodeWithDefaults: %v", err)
	}
	if string(node.Props) != before {
		t.Fatalf("NodeWithDefaults 修改了原节点: %s", node.Props)
	}
	var got map[string]any
	if err = json.Unmarshal(copied.Props, &got); err != nil {
		t.Fatalf("解析副本失败: %v", err)
	}
	if got["text"] != "自定义" || got["tag"] != "h2" {
		t.Fatalf("副本字段不符合缺键补齐语义: %v", got)
	}
	if copyAgain, _ := NodeWithDefaults(copied); copyAgain != copied {
		t.Fatal("已补齐的节点不应再复制")
	}

	unknown := &Node{ID: "n2", Type: "core.test_unknown", Props: json.RawMessage(`{}`)}
	if gotNode, err := NodeWithDefaults(unknown); err != nil || gotNode != unknown {
		t.Fatalf("未知组件应原样返回、留给校验报错: %v", err)
	}
}

func TestNodeDefaultsRejectsNonObject(t *testing.T) {
	Register(defaultsFakeComponent{}, fakeNodeView)
	defer delete(registry, "core.test_defaults")

	node := &Node{ID: "n1", Type: "core.test_defaults", Props: json.RawMessage(`[]`)}
	if _, err := NodeWithDefaults(node); err == nil {
		t.Fatal("非对象 props 不得被默认值替换后通过")
	}
	if _, err := NodeWithDefaults(&Node{ID: "n2", Type: "core.test_defaults", Props: json.RawMessage(`null`)}); err == nil {
		t.Fatal("null props 不得被默认值替换后通过")
	}
}
