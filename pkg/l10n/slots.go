package l10n

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"
)

// EntityRef 指向一个可本地化实体：页面、区块、商品、文章、导航等。
type EntityRef struct {
	Type string
	ID   string
}

// Empty 判断实体引用是否可用。
func (e EntityRef) Empty() bool {
	return strings.TrimSpace(e.Type) == "" || strings.TrimSpace(e.ID) == ""
}

// SourceSlot 是实体当前源语言的一个可译槽位。
type SourceSlot struct {
	Path string
	Text string
	Kind FieldKind

	// Spec 是该字段的完整声明（长度上限等），供 AI 上下文与输出校验复用。
	Spec FieldSpec
}

// PathSeparator 是槽位路径的分隔符；路径段只允许字母数字、下划线与短横线。
const PathSeparator = "/"

// JoinPath 拼接槽位路径，忽略空段。
func JoinPath(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), PathSeparator)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, PathSeparator)
}

// SlotsOf 按组件 Props 类型与实例 JSON 生成槽位清单。
// 只有显式声明 l10n 标签的字符串字段参与；Repeater 元素用稳定 ID 作为路径段。
func SlotsOf(typeName, prefix string, t reflect.Type, raw []byte) ([]SourceSlot, error) {
	if t == nil {
		return nil, errors.New("槽位扫描缺少 Props 类型")
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var value any
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return nil, fmt.Errorf("槽位扫描解析 %s 失败: %w", typeName, err)
	}
	var out []SourceSlot
	if err := walkSlots(derefPtr(t), value, strings.Trim(prefix, PathSeparator), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func walkSlots(t reflect.Type, value any, path string, out *[]SourceSlot) error {
	t = derefPtr(t)
	if t == nil || value == nil {
		return nil
	}
	switch t.Kind() {
	case reflect.Struct:
		obj, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			name := jsonNameOf(field)
			if name == "" || name == "-" {
				continue
			}
			raw := obj[name]
			if raw == nil {
				continue
			}
			if err := walkSlotField(field, jsonNameOf(field), raw, JoinPath(path, name), out); err != nil {
				return err
			}
		}
	}
	return nil
}

func walkSlotField(field reflect.StructField, name string, value any, path string, out *[]SourceSlot) error {
	ft := derefPtr(field.Type)
	if ft == nil {
		return nil
	}
	spec := FieldSpec{}
	if raw, has := field.Tag.Lookup(TagName); has {
		parsed, err := ParseTag(raw)
		if err != nil {
			return fmt.Errorf("字段 %s 的 l10n 标签无效: %w", field.Name, err)
		}
		spec = parsed
	}
	if ft.Kind() == reflect.String {
		if spec.Skip || spec.Kind == "" {
			return nil
		}
		text, ok := value.(string)
		if !ok {
			return nil
		}
		*out = append(*out, SourceSlot{Path: path, Text: text, Kind: spec.Kind, Spec: spec})
		return nil
	}
	switch ft.Kind() {
	case reflect.Slice, reflect.Array:
		items, ok := value.([]any)
		if !ok {
			return nil
		}
		elem := derefPtr(ft.Elem())
		if elem == nil {
			return nil
		}
		if elem.Kind() == reflect.String {
			// 纯文本列表：整列可译时按序号寻址。
			if spec.Skip || spec.Kind == "" {
				return nil
			}
			for i, item := range items {
				text, ok := item.(string)
				if !ok {
					continue
				}
				*out = append(*out, SourceSlot{
					Path: JoinPath(path, strconv.Itoa(i)),
					Text: text,
					Kind: spec.Kind,
					Spec: spec,
				})
			}
			return nil
		}
		if elem.Kind() != reflect.Struct {
			return nil
		}
		stable := hasStringID(elem)
		for i, item := range items {
			seg := strconv.Itoa(i)
			if stable {
				if obj, ok := item.(map[string]any); ok {
					if id, ok := obj["id"].(string); ok && strings.TrimSpace(id) != "" {
						seg = id
					}
				}
			}
			if err := walkSlots(elem, item, JoinPath(path, seg), out); err != nil {
				return err
			}
		}
		return nil
	case reflect.Struct:
		return walkSlots(ft, value, path, out)
	}
	return nil
}

func derefPtr(t reflect.Type) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func hasStringID(t reflect.Type) bool {
	t = derefPtr(t)
	if t == nil || t.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Name == "ID" {
			ft := derefPtr(f.Type)
			return ft != nil && ft.Kind() == reflect.String
		}
	}
	return false
}

func jsonNameOf(field reflect.StructField) string {
	tag := field.Tag.Get("json")
	if tag == "" {
		return field.Name
	}
	name := strings.Split(tag, ",")[0]
	if name == "" {
		return field.Name
	}
	return name
}

// SetSlotValue 按槽位路径把值写回组件 Props，返回新的 JSON 与是否发生变化。
// 路径段依次对应对象字段、数组序号或 Repeater 元素 ID。
func SetSlotValue(raw []byte, path, value string) ([]byte, bool, error) {
	return SetSlots(raw, map[string]string{path: value})
}

// SetSlots 一次解码、批量写入多个槽位，语义与 SetSlotValue 相同。
// 只解码一次避免每个槽位重复 Marshal，保证大批量译文的渲染成本可控。
func SetSlots(raw []byte, values map[string]string) ([]byte, bool, error) {
	if len(values) == 0 {
		return raw, false, nil
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return raw, false, fmt.Errorf("槽位写入解析失败: %w", err)
	}
	paths := make([]string, 0, len(values))
	for path := range values {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	changed := false
	for _, path := range paths {
		segments := strings.Split(strings.Trim(path, PathSeparator), PathSeparator)
		if len(segments) == 0 || segments[0] == "" {
			return raw, false, ErrInvalidKey
		}
		wrote, err := setPathValue(root, segments, values[path])
		if err != nil {
			return raw, false, err
		}
		changed = changed || wrote
	}
	if !changed {
		return raw, false, nil
	}
	out, err := json.Marshal(root)
	if err != nil {
		return raw, false, err
	}
	return out, true, nil
}

func setPathValue(node any, segments []string, value string) (bool, error) {
	if len(segments) == 0 {
		return false, ErrInvalidKey
	}
	head := segments[0]
	switch cur := node.(type) {
	case map[string]any:
		child, ok := cur[head]
		if !ok {
			return false, fmt.Errorf("%w: %s", ErrUnknownSlot, head)
		}
		if len(segments) == 1 {
			if old, ok := child.(string); ok && old == value {
				return false, nil
			}
			cur[head] = value
			return true, nil
		}
		return setPathValue(child, segments[1:], value)
	case []any:
		idx, err := arrayIndex(cur, head)
		if err != nil {
			return false, err
		}
		if len(segments) == 1 {
			if old, ok := cur[idx].(string); ok && old == value {
				return false, nil
			}
			cur[idx] = value
			return true, nil
		}
		return setPathValue(cur[idx], segments[1:], value)
	default:
		return false, fmt.Errorf("%w: %s", ErrUnknownSlot, head)
	}
}

func arrayIndex(items []any, seg string) (int, error) {
	if n, err := strconv.Atoi(seg); err == nil {
		if n < 0 || n >= len(items) {
			return 0, fmt.Errorf("%w: 下标 %s 越界", ErrUnknownSlot, seg)
		}
		return n, nil
	}
	for i, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if id, ok := obj["id"].(string); ok && id == seg {
			return i, nil
		}
	}
	return 0, fmt.Errorf("%w: 元素 %s", ErrUnknownSlot, seg)
}
