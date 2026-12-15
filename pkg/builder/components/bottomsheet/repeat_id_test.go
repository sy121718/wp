package bottomsheet

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

func TestRepeatedCopySuffixesModalID(t *testing.T) {
	newCtx := func() *core.RenderContext {
		ctx := &core.RenderContext{}
		ctx.SetChildViewBuilder(func(n *core.Node, top bool, c *core.RenderContext) (*core.NodeView, error) {
			return &core.NodeView{NodeID: n.ID}, nil
		})
		return ctx
	}
	node := &core.Node{ID: "bs-1", Type: Type, Props: json.RawMessage(`{"modalId":"sheet","title":"标题"}`)}
	view, err := nodeViewOf(node, false, newCtx())
	if err != nil {
		t.Fatal(err)
	}
	if got := view.V.(View).ModalID; got != "sheet" {
		t.Fatalf("主副本 ModalID 应保持原值，实际 %q", got)
	}
	copyCtx := newCtx().RepeatedCopy(&core.Node{ID: "row", Children: []*core.Node{{ID: "bs-1"}}}, 1)
	copiedView, err := nodeViewOf(node, false, &copyCtx)
	if err != nil {
		t.Fatal(err)
	}
	got := copiedView.V.(View).ModalID
	if got == "sheet" || !strings.Contains(got, ".row.1") {
		t.Fatalf("非主副本 ModalID 必须拼 DOMID 防撞，实际 %q", got)
	}
}
