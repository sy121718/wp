package blockservice

import (
	"fmt"
	"reflect"
	"strings"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// documentInterfaceField 是块文档里 ComponentInterface 的顶层字段名。
const documentInterfaceField = "componentInterface"

// parseDocumentComponentInterface 读取块文档顶层的 ComponentInterface（可选）。
func parseDocumentComponentInterface(raw []byte) (*core.ComponentInterface, error) {
	var envelope struct {
		Interface json.RawMessage `json:"componentInterface"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Interface) == 0 || string(envelope.Interface) == "null" {
		return nil, nil
	}
	var iface core.ComponentInterface
	if err := json.Unmarshal(envelope.Interface, &iface); err != nil {
		return nil, fmt.Errorf("componentInterface 解析失败: %w", err)
	}
	return &iface, nil
}

// normalizeBlockComponentInterface 统一块文档里的接口定义（顶层字段与 root 内的承载节点），
// 校验后把承载节点写回 root 头部，保证所有只消费 ResolveBlockRoot 的解析器都能读到。
func normalizeBlockComponentInterface(page *builder.Page, raw []byte) (*core.ComponentInterface, error) {
	if page == nil {
		return nil, nil
	}
	fromDoc, err := parseDocumentComponentInterface(raw)
	if err != nil {
		return nil, err
	}
	fromNodes, cleaned, err := core.ExtractComponentInterface(page.Root)
	if err != nil {
		return nil, err
	}
	page.Root = cleaned
	if fromDoc != nil && fromNodes != nil && !reflect.DeepEqual(*fromDoc, *fromNodes) {
		return nil, fmt.Errorf("块文档顶层 componentInterface 与 root 内承载节点定义不一致")
	}
	iface := fromDoc
	if iface == nil {
		iface = fromNodes
	}
	if iface == nil {
		return nil, nil
	}
	if err := core.ValidateComponentInterface(iface); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	collectBlockNodeIDs(page.Root, ids)
	bindings := map[string]bool{}
	collectBlockBindingFields(page.Root, bindings)
	for _, def := range iface.Props {
		if binding := strings.TrimSpace(def.Binding); binding != "" {
			if !bindings[binding] {
				return nil, fmt.Errorf("暴露属性 %q 的绑定名 %q 在块内没有匹配节点", def.Name, binding)
			}
			continue
		}
		target := strings.TrimSpace(def.NodeID)
		if target == "" {
			return nil, fmt.Errorf("暴露属性 %q 缺少目标节点 ID", def.Name)
		}
		if !ids[target] {
			return nil, fmt.Errorf("暴露属性 %q 指向不存在的节点 %q", def.Name, target)
		}
	}
	for _, v := range iface.Variants {
		for _, id := range v.Hidden {
			if !ids[strings.TrimSpace(id)] {
				return nil, fmt.Errorf("变体 %q 隐藏了不存在的节点 %q", v.Key, id)
			}
		}
	}
	carrier, err := buildInterfaceCarrierNode(page.Root, iface)
	if err != nil {
		return nil, err
	}
	page.Root = append([]*core.Node{carrier}, page.Root...)
	return iface, nil
}

// buildInterfaceCarrierNode 生成承载节点：core.slot + 保留名称 + interface 属性。
func buildInterfaceCarrierNode(roots []*core.Node, iface *core.ComponentInterface) (*core.Node, error) {
	used := map[string]bool{}
	collectBlockNodeIDs(roots, used)
	id := "component-interface"
	for i := 1; used[id]; i++ {
		id = fmt.Sprintf("component-interface-%d", i)
	}
	raw, err := json.Marshal(map[string]any{
		"name":      core.InterfaceSlotName,
		"interface": iface,
	})
	if err != nil {
		return nil, err
	}
	return &core.Node{ID: id, Type: "core.slot", Props: raw, Locked: true}, nil
}

func collectBlockNodeIDs(nodes []*core.Node, out map[string]bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if id := strings.TrimSpace(n.ID); id != "" {
			out[id] = true
		}
		collectBlockNodeIDs(n.Children, out)
	}
}

// attachDocumentInterface 把接口定义镜像写回保存后的顶层文档字段，
// 让块文档 schema 在存储层可直接读取（顶层字段与承载节点内容一致）。
func attachDocumentInterface(out json.RawMessage, iface *core.ComponentInterface) (json.RawMessage, error) {
	if iface == nil {
		return out, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(out, &doc); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(iface)
	if err != nil {
		return nil, err
	}
	doc[documentInterfaceField] = raw
	return json.Marshal(doc)
}

// remapClonedInterface 在块文档克隆换新节点 ID 后，把接口定义里的节点引用
// 按同样的遍历顺序映射到副本 ID（ClonePageWithNewIDs 用随机 UUID 换 ID）。
func remapClonedInterface(oldPage, newPage *builder.Page) {
	if oldPage == nil || newPage == nil {
		return
	}
	oldIDs := collectNodeIDsInOrder(oldPage.Root)
	newIDs := collectNodeIDsInOrder(newPage.Root)
	if len(oldIDs) != len(newIDs) {
		return
	}
	mapping := make(map[string]string, len(oldIDs))
	for i := range oldIDs {
		mapping[oldIDs[i]] = newIDs[i]
	}
	found, cleaned, err := core.ExtractComponentInterface(newPage.Root)
	if err != nil || found == nil {
		return
	}
	newPage.Root = cleaned
	for i := range found.Props {
		if mapped, ok := mapping[found.Props[i].NodeID]; ok {
			found.Props[i].NodeID = mapped
		}
	}
	for vi := range found.Variants {
		for hi, id := range found.Variants[vi].Hidden {
			if mapped, ok := mapping[id]; ok {
				found.Variants[vi].Hidden[hi] = mapped
			}
		}
	}
	carrier, err := buildInterfaceCarrierNode(newPage.Root, found)
	if err != nil {
		return
	}
	newPage.Root = append([]*core.Node{carrier}, newPage.Root...)
}

func collectNodeIDsInOrder(nodes []*core.Node) []string {
	out := make([]string, 0)
	var walk func([]*core.Node)
	walk = func(list []*core.Node) {
		for _, n := range list {
			if n == nil {
				continue
			}
			out = append(out, n.ID)
			walk(n.Children)
		}
	}
	walk(nodes)
	return out
}

func collectBlockBindingFields(nodes []*core.Node, out map[string]bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		for _, b := range n.Bindings {
			if field := strings.TrimSpace(b.Field); field != "" {
				out[field] = true
			}
		}
		collectBlockBindingFields(n.Children, out)
	}
}
