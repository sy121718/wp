package core

import (
	"bytes"

	json "go_wp/pkg/jsonx"
)

func CloneNodes(nodes []*Node, idOf func(string) string) []*Node {
	ids := map[string]string{}
	changed := false
	var copyNode func(*Node) *Node
	copyNode = func(node *Node) *Node {
		if node == nil {
			return nil
		}
		copy := *node
		copy.ID = idOf(node.ID)
		ids[node.ID] = copy.ID
		changed = changed || node.ID != copy.ID
		copy.Props = append(json.RawMessage(nil), node.Props...)
		if node.Actions != nil {
			copy.Actions = make(map[string]ActionTarget, len(node.Actions))
			for key, target := range node.Actions {
				copy.Actions[key] = target
			}
		}
		if node.Bindings != nil {
			copy.Bindings = make(map[string]PropBinding, len(node.Bindings))
			for key, binding := range node.Bindings {
				copy.Bindings[key] = binding
			}
		}
		copy.Children = make([]*Node, len(node.Children))
		for i, child := range node.Children {
			copy.Children[i] = copyNode(child)
		}
		return &copy
	}
	out := make([]*Node, len(nodes))
	for i, node := range nodes {
		out[i] = copyNode(node)
	}
	var remap func([]*Node)
	remap = func(list []*Node) {
		for _, node := range list {
			if node == nil {
				continue
			}
			for key, target := range node.Actions {
				if id, exists := ids[target.NodeID]; target.Kind == ActionInstance && exists {
					target.NodeID = id
					node.Actions[key] = target
				}
			}
			if changed && bytes.Contains(node.Props, []byte(`"workflow"`)) {
				remapWorkflow(node, ids)
			}
			remap(node.Children)
		}
	}
	remap(out)
	return out
}

// 只改副本内部的节点引用，保留未启用的规则和组件其余原始属性。
// 非法草稿保持原样，由原校验入口定位错误。
func remapWorkflow(node *Node, ids map[string]string) {
	w, err := NodeWorkflow(node)
	if err != nil || w.IsEmpty() {
		return
	}
	changed := false
	remap := func(target *string) {
		if id, ok := ids[*target]; ok && *target != "" && id != *target {
			*target = id
			changed = true
		}
	}
	for i := range w.Rules {
		r := &w.Rules[i]
		remap(&r.Trigger.Target)
		for _, branch := range r.branches() {
			for j := range branch.actions {
				remap(&branch.actions[j].Target)
			}
		}
	}
	if !changed {
		return
	}
	var props, advanced map[string]json.RawMessage
	if json.Unmarshal(node.Props, &props) != nil || json.Unmarshal(props["advanced"], &advanced) != nil || advanced == nil {
		return
	}
	if advanced["workflow"], err = json.Marshal(w); err != nil {
		return
	}
	if props["advanced"], err = json.Marshal(advanced); err != nil {
		return
	}
	if raw, err := json.Marshal(props); err == nil {
		node.Props = raw
	}
}
