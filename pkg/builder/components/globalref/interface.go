package globalref

import (
	"strings"

	"go_wp/pkg/builder/core"
)

// resolveInterfaceOverrides 把「接口默认值 → 变体预设 → 实例参数」三层叠加成
// 「暴露属性名 → 生效值」，并交回需要隐藏的块内原始节点 ID。
//
// 兼容旧文档：没有 ComponentInterface 时不产生任何覆盖，原有 Overrides 行为不变。
func resolveInterfaceOverrides(iface *core.ComponentInterface, variant string, params map[string]string) (map[string]string, []string) {
	values := map[string]string{}
	hidden := make([]string, 0)

	for _, def := range iface.Props {
		if strings.TrimSpace(def.Default) != "" {
			values[def.Name] = def.Default
		}
	}
	if variantKey := strings.TrimSpace(variant); variantKey != "" {
		if v, ok := iface.Variant(variantKey); ok {
			for name, value := range v.Params {
				if _, exists := iface.Prop(name); exists {
					values[name] = value
				}
			}
			hidden = append(hidden, v.Hidden...)
		}
	}
	// 实例参数优先级最高，但只接受接口已声明的属性名。
	for name, value := range params {
		name = strings.TrimSpace(name)
		if _, exists := iface.Prop(name); !exists {
			continue
		}
		values[name] = value
	}
	return values, hidden
}

// applyInterfaceParams 把解析后的参数写入克隆树并剔除隐藏节点，
// 返回剔除后的根与剔除节点总数（含子树），供调用方计入展开节点预算。
func applyInterfaceParams(roots []*core.Node, ids map[string]string, iface *core.ComponentInterface, variant string, params map[string]string) ([]*core.Node, int) {
	if iface.IsEmpty() {
		return roots, 0
	}
	values, hiddenRaw := resolveInterfaceOverrides(iface, variant, params)

	nodes := map[string]*core.Node{}
	collectCloneNodes(roots, nodes)
	hidden := map[string]bool{}
	for _, rawID := range hiddenRaw {
		if cloneID, ok := ids[strings.TrimSpace(rawID)]; ok {
			hidden[cloneID] = true
		}
	}

	for _, def := range iface.Props {
		value, set := values[def.Name]
		if !set {
			continue
		}
		// 按绑定名定位：块内所有 Node.Bindings[*].Field 命中该绑定名的节点，
		// 把参数写进它的绑定属性键（属性路径）。
		if binding := strings.TrimSpace(def.Binding); binding != "" {
			trimmed := strings.TrimSpace(value)
			if trimmed == "" {
				continue
			}
			if def.Type == core.InterfacePropURL && !core.IsSafeURL(trimmed) {
				continue
			}
			if def.Type == core.InterfacePropImage && !core.IsSafeMediaURL(trimmed) {
				continue
			}
			for _, node := range nodes {
				for propKey, b := range node.Bindings {
					if strings.TrimSpace(b.Field) == binding {
						core.ApplyInterfaceTarget(node, propKey, trimmed, def.Type)
					}
				}
			}
			continue
		}
		cloneID, ok := ids[strings.TrimSpace(def.NodeID)]
		if !ok {
			continue
		}
		if def.Type == core.InterfacePropVisibility {
			show, err := core.ParseInterfaceBool(value)
			if err != nil {
				continue
			}
			if show {
				delete(hidden, cloneID)
			} else {
				hidden[cloneID] = true
			}
			continue
		}
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		switch def.Type {
		case core.InterfacePropURL:
			if !core.IsSafeURL(trimmed) {
				continue
			}
		case core.InterfacePropImage:
			if !core.IsSafeMediaURL(trimmed) {
				continue
			}
		}
		node := nodes[cloneID]
		if node == nil {
			continue
		}
		core.ApplyInterfaceTarget(node, strings.TrimSpace(def.Field), trimmed, def.Type)
	}

	removed := 0
	var prune func([]*core.Node) []*core.Node
	prune = func(list []*core.Node) []*core.Node {
		out := make([]*core.Node, 0, len(list))
		for _, n := range list {
			if n == nil {
				continue
			}
			if hidden[n.ID] {
				removed += core.CountNodes([]*core.Node{n})
				continue
			}
			if len(n.Children) > 0 {
				n.Children = prune(n.Children)
			}
			out = append(out, n)
		}
		return out
	}
	return prune(roots), removed
}

func collectCloneNodes(nodes []*core.Node, out map[string]*core.Node) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		out[n.ID] = n
		collectCloneNodes(n.Children, out)
	}
}
