package globalref

import (
	"testing"

	json "go_wp/pkg/jsonx"

	_ "go_wp/pkg/builder/components/text"
	"go_wp/pkg/builder/core"
)

func TestBuildViewInjectsDefaultAndNamedSlotChildren(t *testing.T) {
	roots := []*core.Node{
		{ID: "box", Type: "core.container", Props: json.RawMessage(`{"tag":"div"}`), Children: []*core.Node{
			{ID: "default-slot", Type: "core.slot", Props: json.RawMessage(`{"name":"default"}`)},
			{ID: "title-slot", Type: "core.slot", Props: json.RawMessage(`{"name":"title"}`)},
		}},
	}
	pageChild := &core.Node{ID: "page-default", Type: "core.text", Name: "", Props: json.RawMessage(`{"text":"页面默认子节点"}`)}
	titleChild := &core.Node{ID: "page-title", Type: "core.text", Name: "title", Props: json.RawMessage(`{"text":"页面标题插槽"}`)}
	node := &core.Node{ID: "ref1", Type: Type, Props: json.RawMessage(`{"blockId":"blk-1"}`), Children: []*core.Node{pageChild, titleChild}}
	_, out, err := BuildView(node, stubBlock{roots: roots})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(out) != 1 || len(out[0].Children) != 2 {
		t.Fatalf("展开后应保留容器并替换两个插槽: %#v", out)
	}
	// 注入副本按引用节点 ID 换新 ID（防止与页面原节点在展开文档里重复）。
	if out[0].Children[0].ID != "ref1-s0-page-default" || out[0].Children[1].ID != "ref1-s1-page-title" {
		t.Fatalf("插槽子节点注入不符: %s, %s", out[0].Children[0].ID, out[0].Children[1].ID)
	}
}

func TestGlobalrefValidateAcceptsChildSlots(t *testing.T) {
	node := &core.Node{ID: "ref1", Type: Type, Props: json.RawMessage(`{"blockId":"blk-1"}`), Children: []*core.Node{
		{ID: "child1", Type: "core.text", Props: json.RawMessage(`{"text":"子节点"}`)},
	}}
	ids := map[string]bool{}
	if err := (&Component{}).Validate(node, ids); err != nil {
		t.Fatalf("带插槽子节点的 globalref 应通过校验: %v", err)
	}
}

func TestSlotComponentRendersPlaceholder(t *testing.T) {
	if err := core.ValidateNode(&core.Node{ID: "s1", Type: "core.slot", Props: json.RawMessage(`{"name":"title"}`)}, map[string]bool{}); err != nil {
		t.Fatalf("core.slot 应通过校验: %v", err)
	}
}
