package core

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"regexp"
	"strings"
	"unicode/utf8"
)

// 组件接口（ComponentInterface）把全局块升级为可参数化的组件：
//   - Props：把块内任意节点的字段暴露为类型化对外参数（文本 / 富文本 / 媒体 / 链接 / 显隐）；
//   - Variants：命名预设参数集，实例引用处可选一个变体并叠加局部参数；
//   - Slots：块内 core.slot 占位对外提供的具名插槽。
//
// 接口定义随块文档持久化，块服务保存时把它编码成 root 内的元数据节点
// （core.slot + interface 属性），因此所有只拿 ResolveBlockRoot 的解析器
// 都能在编译期读到同一份定义，无需改动既有 BlockResolver 契约。
const (
	InterfacePropText       = "text"
	InterfacePropHTML       = "html"
	InterfacePropImage      = "image"
	InterfacePropURL        = "url"
	InterfacePropVisibility = "visibility"

	// InterfaceSlotName 是块文档中承载 ComponentInterface 的保留插槽节点名称。
	InterfaceSlotName = "__component-interface"

	// InterfacePropKey 是承载节点的 props 键。
	InterfacePropKey = "interface"
)

const (
	maxInterfaceProps    = 48
	maxInterfaceVariants = 24
	maxInterfaceSlots    = 24
	maxInterfaceDefault  = 4000
)

// ComponentPropDef 是一条类型化暴露属性。
type ComponentPropDef struct {
	Name   string `json:"name"`
	Label  string `json:"label,omitempty"`
	Type   string `json:"type"`
	NodeID string `json:"nodeId,omitempty"`
	Field  string `json:"field,omitempty"`
	// Binding 是可选目标解析方式：按块内节点的动态绑定字段名（Node.Bindings[*].Field）
	// 定位所有匹配节点，并把值写入对应的绑定属性键。
	Binding string `json:"binding,omitempty"`
	Default string `json:"default,omitempty"`
}

// ComponentVariant 是一组预设参数覆盖。
type ComponentVariant struct {
	Key    string            `json:"key"`
	Label  string            `json:"label,omitempty"`
	Params map[string]string `json:"params,omitempty"`
	// Hidden 是变体额外隐藏的块内节点 ID（显隐也可通过 visibility 属性参数表达）。
	Hidden []string `json:"hidden,omitempty"`
}

// ComponentSlotDef 是块对外声明的具名插槽。
type ComponentSlotDef struct {
	Name     string `json:"name"`
	Label    string `json:"label,omitempty"`
	Multiple bool   `json:"multiple,omitempty"`
}

type ComponentInterface struct {
	Props    []ComponentPropDef `json:"props,omitempty"`
	Variants []ComponentVariant `json:"variants,omitempty"`
	Slots    []ComponentSlotDef `json:"slots,omitempty"`
}

var (
	interfaceNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,47}$`)
	interfacePathRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_]+)*$`)
	interfaceNodeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

func (i *ComponentInterface) IsEmpty() bool {
	return i == nil || (len(i.Props) == 0 && len(i.Variants) == 0 && len(i.Slots) == 0)
}

func (i *ComponentInterface) Prop(name string) (ComponentPropDef, bool) {
	if i == nil {
		return ComponentPropDef{}, false
	}
	for _, p := range i.Props {
		if p.Name == name {
			return p, true
		}
	}
	return ComponentPropDef{}, false
}

func (i *ComponentInterface) Variant(key string) (ComponentVariant, bool) {
	if i == nil {
		return ComponentVariant{}, false
	}
	for _, v := range i.Variants {
		if v.Key == key {
			return v, true
		}
	}
	return ComponentVariant{}, false
}

// ValidateComponentInterface 校验接口定义的形状与上限。
// 节点引用是否存在由块服务在完整文档上另行核对（core 不认识块文档）。
func ValidateComponentInterface(iface *ComponentInterface) error {
	if iface == nil {
		return nil
	}
	if len(iface.Props) > maxInterfaceProps {
		return fmt.Errorf("组件接口属性数超过上限 %d", maxInterfaceProps)
	}
	if len(iface.Variants) > maxInterfaceVariants {
		return fmt.Errorf("组件接口变体数超过上限 %d", maxInterfaceVariants)
	}
	if len(iface.Slots) > maxInterfaceSlots {
		return fmt.Errorf("组件接口插槽数超过上限 %d", maxInterfaceSlots)
	}
	propNames := map[string]bool{}
	for _, p := range iface.Props {
		name := strings.TrimSpace(p.Name)
		if !interfaceNameRe.MatchString(name) {
			return fmt.Errorf("暴露属性名 %q 非法（字母开头，仅含字母数字下划线连字符，最长 48）", p.Name)
		}
		if propNames[name] {
			return fmt.Errorf("暴露属性 %q 重复", name)
		}
		propNames[name] = true
		switch p.Type {
		case InterfacePropText, InterfacePropHTML, InterfacePropImage, InterfacePropURL, InterfacePropVisibility:
		default:
			return fmt.Errorf("暴露属性 %q 的类型 %q 不支持（可选 text/html/image/url/visibility）", name, p.Type)
		}
		if utf8.RuneCountInString(p.Default) > maxInterfaceDefault {
			return fmt.Errorf("暴露属性 %q 默认值超长（上限 %d 字符）", name, maxInterfaceDefault)
		}
		if p.Type == InterfacePropVisibility {
			if strings.TrimSpace(p.Default) != "" {
				if _, err := parseInterfaceBool(p.Default); err != nil {
					return fmt.Errorf("暴露属性 %q 的默认值无法识别为布尔显隐: %w", name, err)
				}
			}
			if strings.TrimSpace(p.Field) != "" && !interfacePathRe.MatchString(strings.TrimSpace(p.Field)) {
				return fmt.Errorf("暴露属性 %q 的字段路径 %q 非法", name, p.Field)
			}
			continue
		}
		binding := strings.TrimSpace(p.Binding)
		if binding != "" && !interfacePathRe.MatchString(binding) {
			return fmt.Errorf("暴露属性 %q 的绑定名 %q 非法", name, p.Binding)
		}
		nodeID := strings.TrimSpace(p.NodeID)
		field := strings.TrimSpace(p.Field)
		if binding == "" {
			if !interfaceNodeRe.MatchString(nodeID) {
				return fmt.Errorf("暴露属性 %q 缺少合法的目标节点 ID", name)
			}
			if !interfacePathRe.MatchString(field) {
				return fmt.Errorf("暴露属性 %q 的字段路径 %q 非法", name, p.Field)
			}
		}
		switch p.Type {
		case InterfacePropURL:
			if def := strings.TrimSpace(p.Default); def != "" && !IsSafeURL(def) {
				return fmt.Errorf("暴露属性 %q 的链接默认值 %q 不安全", name, p.Default)
			}
		case InterfacePropImage:
			if def := strings.TrimSpace(p.Default); def != "" && !IsSafeMediaURL(def) {
				return fmt.Errorf("暴露属性 %q 的图片默认值 %q 不安全", name, p.Default)
			}
		}
	}
	variantKeys := map[string]bool{}
	for _, v := range iface.Variants {
		key := strings.TrimSpace(v.Key)
		if !interfaceNameRe.MatchString(key) {
			return fmt.Errorf("变体 key %q 非法", v.Key)
		}
		if variantKeys[key] {
			return fmt.Errorf("变体 %q 重复", key)
		}
		variantKeys[key] = true
		for name := range v.Params {
			if !propNames[strings.TrimSpace(name)] {
				return fmt.Errorf("变体 %q 引用了未暴露的属性 %q", key, name)
			}
		}
		for _, id := range v.Hidden {
			if !interfaceNodeRe.MatchString(strings.TrimSpace(id)) {
				return fmt.Errorf("变体 %q 的隐藏节点 ID %q 非法", key, id)
			}
		}
	}
	slotNames := map[string]bool{}
	for _, s := range iface.Slots {
		name := strings.TrimSpace(s.Name)
		if name == "" || utf8.RuneCountInString(name) > 64 {
			return fmt.Errorf("插槽名称 %q 非法（1–64 字符）", s.Name)
		}
		if slotNames[name] {
			return fmt.Errorf("插槽 %q 重复", name)
		}
		slotNames[name] = true
	}
	return nil
}

func parseInterfaceBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on", "show", "visible":
		return true, nil
	case "0", "false", "no", "off", "hide", "hidden", "":
		return false, nil
	default:
		return false, fmt.Errorf("无法识别的布尔值 %q", raw)
	}
}

// ParseInterfaceBool 供 globalref 在渲染期判断显隐参数。
func ParseInterfaceBool(raw string) (bool, error) { return parseInterfaceBool(raw) }

type interfaceCarrierProps struct {
	Interface json.RawMessage `json:"interface"`
}

// ExtractComponentInterface 从节点树中取出并移除 ComponentInterface 承载节点
// （core.slot 且 props.interface 非空）。调用方必须传入自己拥有的副本树，
// 函数会就地改写 Children。
func ExtractComponentInterface(nodes []*Node) (*ComponentInterface, []*Node, error) {
	var found *ComponentInterface
	var walk func([]*Node) ([]*Node, error)
	walk = func(list []*Node) ([]*Node, error) {
		out := make([]*Node, 0, len(list))
		for _, n := range list {
			if n == nil {
				continue
			}
			if n.Type == "core.slot" && len(n.Props) > 0 {
				var carrier interfaceCarrierProps
				if err := json.Unmarshal(n.Props, &carrier); err == nil && len(carrier.Interface) > 0 && string(carrier.Interface) != "null" {
					var iface ComponentInterface
					if err := json.Unmarshal(carrier.Interface, &iface); err != nil {
						return nil, fmt.Errorf("节点 %s: 组件接口定义解析失败: %w", n.ID, err)
					}
					if err := ValidateComponentInterface(&iface); err != nil {
						return nil, fmt.Errorf("节点 %s: %w", n.ID, err)
					}
					if found != nil {
						return nil, fmt.Errorf("块文档存在多个组件接口定义节点")
					}
					found = &iface
					continue
				}
			}
			if len(n.Children) > 0 {
				kids, err := walk(n.Children)
				if err != nil {
					return nil, err
				}
				n.Children = kids
			}
			out = append(out, n)
		}
		return out, nil
	}
	cleaned, err := walk(nodes)
	if err != nil {
		return nil, nodes, err
	}
	return found, cleaned, nil
}

// ApplyInterfaceTarget 把一条类型化参数值写进目标节点 props 的嵌套字段路径。
// 返回是否发生写入；字段路径按 '.' 逐段创建对象。
func ApplyInterfaceTarget(node *Node, field, value, propType string) bool {
	if node == nil || strings.TrimSpace(field) == "" {
		return false
	}
	props := map[string]any{}
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &props); err != nil {
			return false
		}
	}
	parts := strings.Split(strings.TrimSpace(field), ".")
	cur := props
	for i := 0; i < len(parts)-1; i++ {
		next, ok := cur[parts[i]].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[parts[i]] = next
		}
		cur = next
	}
	leaf := parts[len(parts)-1]
	// core.image.src 使用 {desktop,tablet,mobile} 响应式对象；写入 desktop 让三端继承。
	if existing, ok := cur[leaf].(map[string]any); ok {
		if _, hasDesktop := existing["desktop"]; hasDesktop || (node.Type == "core.image" && field == "src") {
			existing["desktop"] = value
			raw, err := json.Marshal(props)
			if err != nil {
				return false
			}
			node.Props = raw
			return true
		}
	}
	if node.Type == "core.image" && field == "src" {
		cur[leaf] = map[string]any{"desktop": value}
	} else {
		cur[leaf] = value
	}
	raw, err := json.Marshal(props)
	if err != nil {
		return false
	}
	node.Props = raw
	return true
}

// BlockComponentInterfaceResolver 是 BlockResolver 的可选扩展：解析器直接提供接口定义时，
// 优先于块文档里的承载节点。
type BlockComponentInterfaceResolver interface {
	ResolveComponentInterface(blockID string) (*ComponentInterface, error)
}
