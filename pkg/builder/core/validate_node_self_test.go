package core

import (
	"errors"
	"testing"
)

// selfTestLeaf 是叶子测试组件：自身拒绝子节点，并记录被校验的节点 ID。
type selfTestLeaf struct {
	calls map[string]int
}

func (f *selfTestLeaf) Type() string { return "test.self_leaf" }

func (f *selfTestLeaf) Validate(node *Node, ids map[string]bool) error {
	f.calls[node.ID]++
	if len(node.Children) > 0 {
		return errors.New("叶子组件不允许子节点")
	}
	ids[node.ID] = true
	return nil
}

// selfTestCompound 是复合测试组件：ValidateSelf 返回未完成，Validate 不应被调用。
type selfTestCompound struct {
	selfCalls  int
	wholeCalls int
}

func (f *selfTestCompound) Type() string { return "test.self_compound" }

func (f *selfTestCompound) ValidateSelf(node *Node, ids map[string]bool) error {
	f.selfCalls++
	ids[node.ID] = true
	return ErrIncompleteNode
}

func (f *selfTestCompound) Validate(node *Node, ids map[string]bool) error {
	f.wholeCalls++
	return ValidateChildren(node, ids)
}

// selfTestActions 声明一个必需动作，用于验证动作非法配置优先于未完成。
type selfTestActions struct{}

func (selfTestActions) Type() string                          { return "test.self_actions" }
func (selfTestActions) Validate(*Node, map[string]bool) error { return nil }
func (selfTestActions) Actions() []ActionSpec {
	return []ActionSpec{{Key: "open", AllowedKinds: []ActionKind{ActionLocal}}}
}
func (selfTestActions) RequiredActions() []string { return []string{"open"} }

func registerSelfTest(t *testing.T, comps ...Component) {
	t.Helper()
	for _, comp := range comps {
		Register(comp, fakeNodeView)
		t.Cleanup(func() { delete(registry, comp.Type()) })
	}
}

func TestValidateNodeSelf(t *testing.T) {
	t.Run("不递归children", func(t *testing.T) {
		leaf := &selfTestLeaf{calls: map[string]int{}}
		registerSelfTest(t, leaf)
		root := &Node{ID: "root", Type: leaf.Type(), Children: []*Node{
			{ID: "child", Type: leaf.Type()},
		}}
		err := ValidateNodeSelf(root, map[string]bool{})
		if err == nil {
			t.Fatal("叶子组件带子节点应拒绝")
		}
		if leaf.calls["root"] != 1 || leaf.calls["child"] != 0 {
			t.Fatalf("只应校验当前节点一次，实际调用 %v", leaf.calls)
		}
	})

	t.Run("叶子拒绝children", func(t *testing.T) {
		leaf := &selfTestLeaf{calls: map[string]int{}}
		registerSelfTest(t, leaf)
		node := &Node{ID: "leaf", Type: leaf.Type(), Children: []*Node{{ID: "child", Type: leaf.Type()}}}
		if err := ValidateNodeSelf(node, map[string]bool{}); err == nil {
			t.Fatal("叶子组件必须拒绝子节点")
		}
		if leaf.calls["child"] != 0 {
			t.Fatal("被拒绝的子节点不应被访问")
		}
	})

	t.Run("非法action在incomplete后仍报invalid", func(t *testing.T) {
		registerSelfTest(t, selfTestActions{})
		node := &Node{
			ID:      "actions",
			Type:    "test.self_actions",
			Actions: map[string]ActionTarget{"open": {Kind: ActionExternal, URL: "https://example.test"}},
		}
		err := ValidateNodeSelf(node, map[string]bool{})
		if err == nil || errors.Is(err, ErrIncompleteNode) {
			t.Fatalf("未完成不能吞掉非法动作目标: %v", err)
		}
	})

	t.Run("未知类型", func(t *testing.T) {
		err := ValidateNodeSelf(&Node{ID: "x", Type: "core.not_exist"}, map[string]bool{})
		if err == nil {
			t.Fatal("未知类型必须报错")
		}
	})

	t.Run("nil节点", func(t *testing.T) {
		if err := ValidateNodeSelf(nil, map[string]bool{}); err == nil {
			t.Fatal("nil 节点必须报错")
		}
	})

	t.Run("复合组件调用ValidateSelf且不递归", func(t *testing.T) {
		compound := &selfTestCompound{}
		registerSelfTest(t, compound)
		root := &Node{ID: "compound", Type: compound.Type(), Children: []*Node{{ID: "child", Type: compound.Type()}}}
		ids := map[string]bool{}
		err := ValidateNodeSelf(root, ids)
		if !errors.Is(err, ErrIncompleteNode) {
			t.Fatalf("复合组件应返回未完成: %v", err)
		}
		if compound.selfCalls != 1 || compound.wholeCalls != 0 {
			t.Fatalf("应只调用 ValidateSelf 一次，实际 self=%d whole=%d", compound.selfCalls, compound.wholeCalls)
		}
		if ids["child"] {
			t.Fatal("仅当前节点入口不得遍历子节点")
		}
	})
}
