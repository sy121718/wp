package globalref

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"

	// blank import：让 heading 的 Translatable 元数据在测试进程完成注册 ——
	// applyOverrides 按注册表白名单裁决，单包测试不拉起全仓组件注册表。
	_ "go_wp/pkg/builder/components/heading"

	"go_wp/pkg/builder/core"
)

// 桩块解析器：固定返回一棵「卡片」树（heading 可覆盖 title/text）。
type stubBlock struct {
	roots []*core.Node
}

func (s stubBlock) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	return s.roots, nil
}

func blockFixture() []*core.Node {
	raw, _ := json.Marshal(map[string]any{"text": "主块标题", "subtitle": "主块副题"})
	return []*core.Node{{
		ID:       "hd1",
		Type:     "core.heading",
		Props:    raw,
		Children: []*core.Node{},
	}}
}

func refNode(blockID string, overrides map[string]map[string]string) *core.Node {
	var props map[string]any = map[string]any{"blockId": blockID}
	if overrides != nil {
		props["overrides"] = overrides
	}
	raw, _ := json.Marshal(props)
	return &core.Node{ID: "ref1", Type: Type, Props: raw}
}

func propOf(t *testing.T, node *core.Node, key string) string {
	t.Helper()
	var props map[string]any
	if err := json.Unmarshal(node.Props, &props); err != nil {
		t.Fatalf("props 反序列化失败: %v", err)
	}
	v, _ := props[key].(string)
	return v
}

func TestBuildViewAppliesOverrides(t *testing.T) {
	node := refNode("blk1", map[string]map[string]string{
		"hd1": {"text": "实例改写的标题"},
	})
	view, roots, err := BuildView(node, stubBlock{roots: blockFixture()})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if view.IsPlaceholder {
		t.Fatal("有效引用不应是占位")
	}
	if len(roots) != 1 {
		t.Fatalf("展开根数量 = %d", len(roots))
	}
	// 覆盖生效 + 未覆盖字段保持主块原文。
	if got := propOf(t, roots[0], "text"); got != "实例改写的标题" {
		t.Fatalf("白名单内覆盖应生效, got %q", got)
	}
	if got := propOf(t, roots[0], "subtitle"); got != "主块副题" {
		t.Fatalf("未覆盖字段应保持主块原文, got %q", got)
	}
	// 克隆 ID 带前缀、原始块树未被污染。
	if roots[0].ID != "ref1-b-hd1" {
		t.Fatalf("克隆 ID 应带引用前缀, got %q", roots[0].ID)
	}
}

func TestBuildViewDropsNonTranslatableOverride(t *testing.T) {
	// 白名单外字段（heading 的 idTag 不可翻译）与不存在节点静默丢弃。
	node := refNode("blk1", map[string]map[string]string{
		"hd1":   {"idTag": "h1", "text": "改"},
		"ghost": {"text": "幽灵节点"},
	})
	_, roots, err := BuildView(node, stubBlock{roots: blockFixture()})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if got := propOf(t, roots[0], "text"); got != "改" {
		t.Fatalf("白名单内覆盖应生效, got %q", got)
	}
	var props map[string]any
	_ = json.Unmarshal(roots[0].Props, &props)
	if _, exists := props["idTag"]; exists {
		t.Fatal("白名单外字段不应被注入")
	}
}

func TestBuildViewEmptyOverrideClearsField(t *testing.T) {
	// 空值 = 显式清除覆盖：删除字段，值语义由服务端默认值接住。
	node := refNode("blk1", map[string]map[string]string{
		"hd1": {"title": ""},
	})
	_, roots, err := BuildView(node, stubBlock{roots: blockFixture()})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	var props map[string]any
	_ = json.Unmarshal(roots[0].Props, &props)
	if _, exists := props["title"]; exists {
		t.Fatalf("空值覆盖应删除字段, got %v", props["title"])
	}
}

func TestBuildViewNoOverridesUnchanged(t *testing.T) {
	node := refNode("blk1", nil)
	_, roots, err := BuildView(node, stubBlock{roots: blockFixture()})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if got := propOf(t, roots[0], "text"); got != "主块标题" {
		t.Fatalf("无覆盖时应原样渲染主块, got %q", got)
	}
}

func TestValidateOverrideShape(t *testing.T) {
	c := &Component{}
	base := func(overrides map[string]map[string]string) *core.Node {
		return refNode("blk1", overrides)
	}

	if err := c.Validate(base(nil), map[string]bool{}); err != nil {
		t.Fatalf("无覆盖合法: %v", err)
	}
	if err := c.Validate(base(map[string]map[string]string{"hd1": {"text": "x"}}), map[string]bool{}); err != nil {
		t.Fatalf("正常覆盖合法: %v", err)
	}
	if err := c.Validate(base(map[string]map[string]string{}), map[string]bool{}); err != nil {
		t.Fatalf("空覆盖表合法: %v", err)
	}

	// 超量覆盖点、空目标、空字段名、超长值。
	big := map[string]map[string]string{}
	for i := 0; i < 21; i++ {
		big["n"+string(rune('a'+i%26))] = map[string]string{"title": "x"}
	}
	if err := c.Validate(base(big), map[string]bool{}); err == nil {
		t.Fatal("覆盖点超上限应拒绝")
	}
	if err := c.Validate(base(map[string]map[string]string{"": {"title": "x"}}), map[string]bool{}); err == nil {
		t.Fatal("空目标应拒绝")
	}
	if err := c.Validate(base(map[string]map[string]string{"hd1": {"": "x"}}), map[string]bool{}); err == nil {
		t.Fatal("空字段名应拒绝")
	}
	if err := c.Validate(base(map[string]map[string]string{"hd1": {"text": strings.Repeat("字", 2001)}}), map[string]bool{}); err == nil {
		t.Fatal("超长覆盖值应拒绝")
	}
}
