package entityextraslot

import (
	"strings"
	"testing"

	_ "go_wp/pkg/builder/components/heading"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

type stubBlocks map[string][]*core.Node

func (b stubBlocks) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	return b[blockID], nil
}

type stubUsage struct {
	blocks []string
}

func (u *stubUsage) UseMenu(string)       {}
func (u *stubUsage) UseNavigation(string) {}
func (u *stubUsage) UseBlock(blockID string) {
	u.blocks = append(u.blocks, blockID)
}

func TestValidateAcceptsEmptyPropsAndRejectsChildren(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "es1", Type: Type, Props: json.RawMessage(`{}`)}, map[string]bool{}); err != nil {
		t.Fatalf("空 props 应当合法: %v", err)
	}
	if err := c.Validate(&core.Node{
		ID:       "es2",
		Type:     Type,
		Children: []*core.Node{{ID: "c1", Type: "core.heading"}},
	}, map[string]bool{}); err == nil {
		t.Fatal("带子节点时应拒绝")
	}
}

func TestNodeViewOfBranches(t *testing.T) {
	node := &core.Node{ID: "es1", Type: Type, Props: json.RawMessage(`{}`)}

	// 1. 发布态无挂载区块：不显示占位
	pubCtx := &core.RenderContext{Content: stubContent{}}
	frame, err := nodeViewOf(node, true, pubCtx)
	if err != nil {
		t.Fatalf("nodeViewOf(pub empty): %v", err)
	}
	v := frame.V.(View)
	if v.HasBlock || v.ShowPlaceholder {
		t.Fatalf("发布态未绑定区块不应渲染占位: %+v", v)
	}

	// 2. 编辑态无挂载区块：显示占位
	editCtx := &core.RenderContext{Content: stubContent{}, AllowIncomplete: true}
	frame, err = nodeViewOf(node, true, editCtx)
	if err != nil {
		t.Fatalf("nodeViewOf(edit empty): %v", err)
	}
	v = frame.V.(View)
	if v.HasBlock || !v.ShowPlaceholder {
		t.Fatalf("编辑态未绑定区块应显示占位: %+v", v)
	}

	// 3. 实体挂载 extraBlockId：展开全局块并登记 block 依赖
	usage := &stubUsage{}
	blkCtx := &core.RenderContext{
		Content: stubContent{"product.extraBlockId": "blk-extra"},
		Block: stubBlocks{
			"blk-extra": {{ID: "hd1", Type: "core.heading", Props: json.RawMessage(`{"text":"附加标题"}`)}},
		},
	}
	blkCtx.SetChildViewBuilder(func(n *core.Node, top bool, c *core.RenderContext) (*core.NodeView, error) {
		return &core.NodeView{NodeID: n.ID, Type: n.Type}, nil
	})
	blkCtx.SetUsageRecorder(usage)
	frame, err = nodeViewOf(node, true, blkCtx)
	if err != nil {
		t.Fatalf("nodeViewOf(expanded): %v", err)
	}
	v = frame.V.(View)
	if !v.HasBlock || v.IsPlaceholder || len(frame.Children) != 1 {
		t.Fatalf("应展开附加区块子节点: view=%+v children=%d", v, len(frame.Children))
	}
	if len(usage.blocks) == 0 || usage.blocks[0] != "blk-extra" {
		t.Fatalf("应记录区块依赖: %v", usage.blocks)
	}

	// 4. 循环引用检测
	cycCtx := &core.RenderContext{
		Content:    stubContent{"article.extraBlockId": "blk-loop"},
		Block:      stubBlocks{"blk-loop": {{ID: "hd1", Type: "core.heading"}}},
		BlockStack: []string{"blk-loop"},
	}
	_, err = nodeViewOf(node, true, cycCtx)
	if err == nil || !strings.Contains(err.Error(), "循环引用") {
		t.Fatalf("应拦截循环引用, got: %v", err)
	}
}
