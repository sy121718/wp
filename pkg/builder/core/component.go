package core

import (
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"sort"
)

// PropBinding 描述节点属性上的统一动态字段绑定（自由输入 ↔ 动态实体字段）。
type PropBinding struct {
	Field         string `json:"field"`
	EntityType    string `json:"entityType,omitempty"`
	EntityID      string `json:"entityId,omitempty"`
	Before        string `json:"before,omitempty"`
	After         string `json:"after,omitempty"`
	Fallback      string `json:"fallback,omitempty"`
	HideWhenEmpty bool   `json:"hideWhenEmpty,omitzero"`
}

type Node struct {
	ID       string                  `json:"id"`
	Type     string                  `json:"type"`
	Props    json.RawMessage         `json:"props"`
	Children []*Node                 `json:"children"`
	Actions  map[string]ActionTarget `json:"actions,omitempty"`
	Bindings map[string]PropBinding  `json:"bindings,omitempty"`

	Name string `json:"name,omitempty"`

	Hidden bool `json:"hidden,omitempty"`

	Locked bool `json:"locked,omitempty"`
}

const SectionClass = "sky-section"

const SROnlyClass = "sky-sr-only"

type Component interface {
	Type() string

	Validate(node *Node, ids map[string]bool) error
}

type componentRegistration struct {
	motionParts MotionParts
	component   Component
	buildView   NodeViewFunc
}

var registry = map[string]componentRegistration{}

// Register 在装载期一次登记组件契约和它的视图构建函数。
func Register(c Component, buildView NodeViewFunc, parts ...MotionParts) {
	if c == nil {
		panic("core.Register: 组件为 nil")
	}
	typeName := c.Type()
	if typeName == "" || buildView == nil {
		panic(fmt.Sprintf("core.Register: 组件 %q 的类型与视图构建函数均不能为空", typeName))
	}
	if _, ok := registry[typeName]; ok {
		panic(fmt.Sprintf("core.Register: 组件类型 %q 重复登记", typeName))
	}
	if rp, ok := c.(AlignedRepeaterProvider); ok {
		var props any
		if sp, ok := c.(SpecProvider); ok {
			props = sp.PropsSpec()
		}
		if err := ValidateAlignedRepeater(props, rp.AlignedRepeater()); err != nil {
			panic(fmt.Sprintf("组件 %s 对齐面板契约非法: %v", c.Type(), err))
		}
	}
	if pp, ok := c.(PaletteProvider); ok {
		var spec any
		if sp, ok := c.(SpecProvider); ok {
			spec = sp.PropsSpec()
		}
		meta := pp.Palette()

		if meta.DisplayName != "" || meta.Category != "" {
			if err := ValidatePaletteMeta(c.Type(), spec, meta); err != nil {
				panic(fmt.Sprintf("组件 %s 组件库元数据非法: %v", c.Type(), err))
			}
		}
	}
	if sp, ok := c.(SpecProvider); ok {
		if err := ValidateTranslatable(sp.PropsSpec(), ComponentTranslatable(c)); err != nil {
			panic(fmt.Sprintf("组件 %s 可翻译字段白名单非法: %v", c.Type(), err))
		}
	}
	registry[typeName] = componentRegistration{component: c, buildView: buildView, motionParts: registerMotionParts(typeName, parts)}

	resetTranslatableFields(typeName)
	resetFieldMetaByType(typeName)
}

func Lookup(typeName string) (c Component, err error) {
	entry, ok := registry[typeName]
	if !ok {
		return nil, fmt.Errorf("不支持的组件类型: %s", typeName)
	}
	return entry.component, nil
}

// LookupViewBuilder 返回与组件契约一同登记的视图构建函数。
func LookupViewBuilder(typeName string) (NodeViewFunc, bool) {
	entry, ok := registry[typeName]
	return entry.buildView, ok
}

func Types() (types []string) {
	types = make([]string, 0, len(registry))
	for name := range registry {
		types = append(types, name)
	}
	sort.Strings(types)
	return types
}

var ErrIncompleteNode = errors.New("节点配置不完整")

type selfValidator interface {
	ValidateSelf(node *Node, ids map[string]bool) error
}

// isCompound 判断组件是否自带子节点遍历语义。
//
// 复合组件实现 ValidateSelf，真正的递归校验由 core 的统一入口负责；
// 叶子组件没有该接口，其 Validate 只校验当前节点。
func isCompound(comp Component) bool {
	_, ok := comp.(selfValidator)
	return ok
}

// ValidateNodeSelf 只校验当前节点本身：组件查找、局部配置与动作声明，不递归 children。
//
// 复合组件调用其 ValidateSelf，叶子组件调用既有 Validate。普通非法配置优先于
// incomplete 返回；同一节点只返回首个错误。
func ValidateNodeSelf(node *Node, ids map[string]bool) error {
	_, err := validateNodeLocal(node, ids)
	return err
}

// validateNodeLocal 返回组件实例与该节点的首错，供递归与仅当前节点两个入口复用。
//
// 局部配置错误若不是 incomplete 立即返回；incomplete 先挂起，若动作声明存在普通
// 非法配置则仍以普通错误返回，保证非法配置不被“未完成”吞掉。
func validateNodeLocal(node *Node, ids map[string]bool) (Component, error) {
	if node == nil {
		return nil, fmt.Errorf("节点为空")
	}
	comp, err := Lookup(node.Type)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	var localErr error
	if isCompound(comp) {
		localErr = comp.(selfValidator).ValidateSelf(node, ids)
	} else {
		localErr = comp.Validate(node, ids)
	}
	if localErr != nil && errors.Is(localErr, ErrIncompleteNode) && len(node.Bindings) > 0 {
		if patched, ok := cloneNodeWithBindingPlaceholders(node); ok {
			retryIDs := make(map[string]bool, len(ids))
			for k, v := range ids {
				if k != node.ID {
					retryIDs[k] = v
				}
			}
			var retryErr error
			if isCompound(comp) {
				retryErr = comp.(selfValidator).ValidateSelf(patched, retryIDs)
			} else {
				retryErr = comp.Validate(patched, retryIDs)
			}
			if retryErr == nil {
				ids[node.ID] = true
			}
			localErr = retryErr
		}
	}
	if localErr != nil && !errors.Is(localErr, ErrIncompleteNode) {
		return comp, localErr
	}
	if err := validateMotionTargets(node); err != nil {
		return comp, err
	}
	actionErr := ValidateNodeActions(node, comp)
	if actionErr != nil && !errors.Is(actionErr, ErrIncompleteNode) {
		return comp, actionErr
	}
	if localErr != nil {
		return comp, localErr
	}
	return comp, actionErr
}

func ValidateNode(node *Node, ids map[string]bool) error {
	return validateNode(node, ids, nil)
}

func ValidateNodeTolerant(node *Node, ids map[string]bool, incomplete map[string]bool) error {
	return validateNode(node, ids, incomplete)
}

func validateNode(node *Node, ids map[string]bool, incomplete map[string]bool) error {
	comp, err := validateNodeLocal(node, ids)
	if err != nil {
		if incomplete == nil || !errors.Is(err, ErrIncompleteNode) {
			return err
		}
		incomplete[node.ID] = true
	}
	if comp != nil && isCompound(comp) {
		return validateChildren(node, ids, incomplete)
	}
	return nil
}

func ValidateChildren(node *Node, ids map[string]bool) error {
	return validateChildren(node, ids, nil)
}

func validateChildren(node *Node, ids map[string]bool, incomplete map[string]bool) error {
	for i, child := range node.Children {
		if err := validateNode(child, ids, incomplete); err != nil {
			return fmt.Errorf("节点 %s 子节点 %d: %w", node.ID, i, err)
		}
	}
	return nil
}

type SpecProvider interface {
	PropsSpec() any
}

func cloneNodeWithBindingPlaceholders(node *Node) (*Node, bool) {
	if node == nil || len(node.Bindings) == 0 {
		return nil, false
	}
	propsMap := map[string]any{}
	if len(node.Props) > 0 {
		if err := json.Unmarshal(node.Props, &propsMap); err != nil {
			return nil, false
		}
	}
	applied := false
	for path, b := range node.Bindings {
		if b.Field == "" {
			continue
		}
		ph := "placeholder"
		if existing, exists := propsMap[path]; exists {
			if m, ok := existing.(map[string]any); ok {
				if _, hasDesktop := m["desktop"]; hasDesktop || (node.Type == "core.image" && path == "src") {
					m["desktop"] = "https://placeholder.invalid/img.jpg"
					applied = true
					continue
				}
			}
		}
		if node.Type == "core.image" && path == "src" {
			propsMap["src"] = map[string]any{"desktop": "https://placeholder.invalid/img.jpg"}
			applied = true
			continue
		}
		if path == "value" || path == "buttonLink" || path == "link" || path == "url" ||
			path == "imageSrc" || path == "mediaImage" || path == "sceneImage" || path == "avatar" {
			ph = "https://placeholder.invalid/item"
		}
		propsMap[path] = ph
		applied = true
	}
	if !applied {
		return nil, false
	}
	raw, err := json.Marshal(propsMap)
	if err != nil {
		return nil, false
	}
	copied := *node
	copied.Props = raw
	return &copied, true
}
