package builder

import (
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// collectionLoopType 与 pkg/builder/components/collectionloop 的 Type 同名。
// 这里用字面量而不是 import 组件包：组件包经 ComponentSet 注入，builder 反向 import 会成环。
const collectionLoopType = "core.collectionLoop"

// FreezeNodeBindings 把文档里的节点级动态绑定一次性固化进 props，并剥掉 bindings。
//
// 用在「跟随云模板 → 独立文档」的固化：固化后的文档打开画布即是固化当时的真实内容，
// 作者可以就地改写而不影响其它实体。取值与渲染共用 applyNodeBindings，
// 所以固化结果与发布产物同源，不存在「画布一套、线上另一套」。
//
// 两类绑定刻意保留：
//   - 集合循环与列表卡片子树：集合是关联内容，固化会把它变成一次性快照；
//   - 解析不出值的绑定（如循环体内的 item.*，需要循环上下文才有值）。
//
// 固化是尽力行为：解析失败的节点原样保留绑定，只有文档本身无法解析或重新编码时才报错。
func FreezeNodeBindings(doc []byte, ctx *core.RenderContext) ([]byte, error) {
	page, err := ParsePage(doc)
	if err != nil {
		return nil, err
	}
	if page == nil {
		return doc, nil
	}
	page.Root = freezeNodes(page.Root, ctx)
	return json.Marshal(page)
}

// remainingBindings 只保留没被固化进 props 的绑定；全部固化时返回 nil。
func remainingBindings(bindings map[string]core.PropBinding, frozen []string) map[string]core.PropBinding {
	if len(bindings) == 0 {
		return nil
	}
	left := make(map[string]core.PropBinding, len(bindings)-len(frozen))
	for key, binding := range bindings {
		left[key] = binding
	}
	for _, key := range frozen {
		delete(left, key)
	}
	if len(left) == 0 {
		return nil
	}
	return left
}

func freezeNodes(nodes []*core.Node, ctx *core.RenderContext) []*core.Node {
	if len(nodes) == 0 {
		return nodes
	}
	out := make([]*core.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		comp, _ := core.Lookup(node.Type)
		_, card := comp.(core.CardSource)
		if node.Type == collectionLoopType || card {
			out = append(out, node)
			continue
		}
		// 固化时引用当前的可视化块，不能用保留的旧富文本覆盖它。
		ref, err := descriptionReference(node, ctx)
		if err != nil {
			out = append(out, node)
			continue
		}
		node = ref
		children := freezeNodes(node.Children, ctx)
		frozen, _, frozenKeys, err := applyNodeBindingsWithFrozen(node, ctx)
		if err != nil {
			clone := *node
			clone.Children = children
			out = append(out, &clone)
			continue
		}
		clone := *frozen
		clone.Children = children
		clone.Bindings = remainingBindings(node.Bindings, frozenKeys)
		out = append(out, &clone)
	}
	return out
}
