package core

import (
	"bytes"
	"fmt"
	json "go_wp/pkg/jsonx"
)

// MergePropsDefaults 把组件注册的默认 props 合并进原始 props，只补缺失键。
//
// 语义：
//   - 顶层缺键才补；两边都是 JSON 对象时才递归；
//   - 显式 null、空字符串、0、false 与已有数组全部保留；
//   - 数组缺失时整体使用默认数组，不按下标合并；
//   - 非法 JSON 与非对象载荷不替换成默认值，直接报错，留给调用方按原事实处理。
//
// 没有新增键时返回原始载荷，避免无谓改写空白与字段顺序。
func MergePropsDefaults(raw json.RawMessage, defaults map[string]any) (json.RawMessage, error) {
	if len(defaults) == 0 {
		return raw, nil
	}
	defRaw, err := json.Marshal(defaults)
	if err != nil {
		return nil, fmt.Errorf("默认 props 序列化失败: %w", err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return defRaw, nil
	}
	var current any
	if err = json.Unmarshal(raw, &current); err != nil {
		return nil, fmt.Errorf("props 不是合法 JSON: %w", err)
	}
	currentObj, ok := current.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("props 不是 JSON 对象")
	}
	var defaultObj map[string]any
	if err = json.Unmarshal(defRaw, &defaultObj); err != nil {
		return nil, fmt.Errorf("默认 props 反序列化失败: %w", err)
	}
	merged, changed := mergeMissingKeys(currentObj, defaultObj)
	if !changed {
		return raw, nil
	}
	out, err := json.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("补齐默认 props 后序列化失败: %w", err)
	}
	return out, nil
}

func mergeMissingKeys(current, defaults map[string]any) (map[string]any, bool) {
	changed := false
	for key, defVal := range defaults {
		curVal, exists := current[key]
		if !exists {
			current[key] = defVal
			changed = true
			continue
		}
		curObj, curOK := curVal.(map[string]any)
		defObj, defOK := defVal.(map[string]any)
		if !curOK || !defOK {
			continue
		}
		if isDeviceMap(curObj) {
			// 三端值（{desktop,tablet,mobile}）只补「已经写出来的那一端」的内部缺键，
			// 绝不回填缺失端：缺失端表示「继承上一档」，回填默认值会让清空永远
			// 回不到继承值（清空平板后仍渲染组件默认的平板值）。
			for d, curSub := range curObj {
				sub, ok := curSub.(map[string]any)
				if !ok {
					continue
				}
				defSub, ok := defObj[d].(map[string]any)
				if !ok {
					continue
				}
				if merged, nested := mergeMissingKeys(sub, defSub); nested {
					curObj[d] = merged
					changed = true
				}
			}
			continue
		}
		merged, nestedChanged := mergeMissingKeys(curObj, defObj)
		if nestedChanged {
			current[key] = merged
			changed = true
		}
	}
	return current, changed
}

// isDeviceMap 判断一个对象是不是三端值：键只出现 desktop / tablet / mobile。
// 三端对象的缺失端有独立语义（继承上一档），不能被默认值回填。
func isDeviceMap(obj map[string]any) bool {
	if len(obj) == 0 {
		return false
	}
	for k := range obj {
		switch k {
		case BreakpointDesktop, BreakpointTablet, BreakpointMobile:
		default:
			return false
		}
	}
	return true
}

// LegacyKeyProvider 暴露组件持有的旧字段名映射。
//
// 默认值只能在旧字段归一之后补：否则默认值会先占住目标键，让旧文档的
// 显式值被 silently 忽略。
type LegacyKeyProvider interface {
	LegacyKeys() []LegacyKey
}

func normalizeRawLegacy(typeName string, raw json.RawMessage) (json.RawMessage, error) {
	comp, err := Lookup(typeName)
	if err != nil {
		return raw, nil
	}
	sp, ok := comp.(SpecProvider)
	if !ok {
		return raw, nil
	}
	// 画布与编译共用同一套旧形态转换，避免编辑器看不到构建时才补出的值。
	spec := sp.PropsSpec()
	if d, ok := spec.(LegacyPreDecoder); ok {
		raw, err = d.PreDecodeLegacy(raw)
		if err != nil {
			return raw, err
		}
	}
	lp, ok := spec.(LegacyKeyProvider)
	if !ok {
		return raw, nil
	}
	return ApplyLegacyKeys(raw, lp.LegacyKeys())
}

// ApplyNodeDefaults 在调用方持有的工作副本节点上补齐默认 props。
//
// 它不复制节点；传入的节点必须已经是工作副本。未知组件不在这里报错，
// 由校验入口按真实错误处理。
func ApplyNodeDefaults(node *Node) error {
	if node == nil {
		return nil
	}
	meta, ok := PaletteOf(node.Type)
	if !ok {
		return nil
	}
	defaults := serverDefaultProps(meta)
	if len(defaults) == 0 {
		return nil
	}
	normalized, err := normalizeRawLegacy(node.Type, node.Props)
	if err != nil {
		return fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	merged, err := MergePropsDefaults(normalized, defaults)
	if err != nil {
		return fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	node.Props = merged
	return nil
}

// serverDefaultProps 返回服务端可补的默认值：内容字段只留给编辑器插入，
// 不能在校验/编译/发布时替用户编内容，否则 incomplete 会被静默绕过。
func serverDefaultProps(meta PaletteMeta) map[string]any {
	if len(meta.ContentKeys) == 0 {
		return meta.DefaultProps
	}
	content := make(map[string]bool, len(meta.ContentKeys))
	for _, key := range meta.ContentKeys {
		content[key] = true
	}
	out := make(map[string]any, len(meta.DefaultProps))
	for key, value := range meta.DefaultProps {
		if !content[key] {
			out[key] = value
		}
	}
	return out
}

// NodeWithDefaults 返回补齐默认 props 的节点视图。
//
// 已齐全时不复制，直接返回原节点；需要补键时返回浅拷贝，不修改调用方节点，
// 以保证渲染入口不会把默认值写回原始文档。
func NodeWithDefaults(node *Node) (*Node, error) {
	if node == nil {
		return nil, nil
	}
	meta, ok := PaletteOf(node.Type)
	if !ok {
		return node, nil
	}
	defaults := serverDefaultProps(meta)
	if len(defaults) == 0 {
		return node, nil
	}
	normalized, err := normalizeRawLegacy(node.Type, node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	merged, err := MergePropsDefaults(normalized, defaults)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	if bytes.Equal(merged, node.Props) {
		return node, nil
	}
	copied := *node
	copied.Props = merged
	return &copied, nil
}

// ApplyNodeDefaultsDeep 在工作副本节点树上补齐默认 props。
func ApplyNodeDefaultsDeep(nodes []*Node) error {
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if err := ApplyNodeDefaults(node); err != nil {
			return err
		}
		if err := ApplyNodeDefaultsDeep(node.Children); err != nil {
			return err
		}
	}
	return nil
}

// CloneNodesWithDefaults 复制节点树并补齐默认 props，原树不被修改。
func CloneNodesWithDefaults(nodes []*Node) ([]*Node, error) {
	out := CloneNodes(nodes, func(id string) string { return id })
	if err := ApplyNodeDefaultsDeep(out); err != nil {
		return nil, err
	}
	return out, nil
}
