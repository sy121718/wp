package core

import (
	"fmt"
	"reflect"
	"strings"
)

type AlignedRepeaterSpec struct {
	Type     string          `json:"type"`
	AlignKey string          `json:"alignKey"`
	Field    string          `json:"field"`
	Noun     string          `json:"noun"`
	Label    string          `json:"label"`
	AddText  string          `json:"addText"`
	Extra    []RepeaterExtra `json:"extra,omitempty"`

	// Plain 表示条目只存在于 props 数组，没有对应的子节点面板（原子交互组件）。
	// 这类组件不接受子节点：增删条目只改数组，画布落点也不得判为「插入内部」。
	// 结构型组件（tabs / accordion 等）为 false —— 每个条目对应一个面板节点，
	// 数组与 children 必须同增同减。
	Plain bool `json:"plain,omitempty"`
}

// RepeaterExtra 是重复项行里除主文案之外的附加字段。
// Kind 决定检查器渲染哪种输入：
//   - 空 / bool：勾选框（字段必须是 bool）
//   - text：单行文本；url：链接；icon：图标名 + 图标库点选；media：媒体地址 + 媒体库
//     （这四种字段必须是 string）
type RepeaterExtra struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind,omitempty"`
}

type AlignedRepeaterProvider interface {
	AlignedRepeater() AlignedRepeaterSpec
}

func ValidateAlignedRepeater(props any, spec AlignedRepeaterSpec) error {
	t := reflect.TypeOf(props)
	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return fmt.Errorf("对齐面板必须提供结构体 PropsSpec")
	}
	if spec.Noun == "" || spec.Label == "" || spec.AddText == "" {
		return fmt.Errorf("对齐面板的条目名、字段名和添加文案不能为空")
	}
	array := repeaterJSONField(t, spec.AlignKey)
	if array == nil || array.Kind() != reflect.Slice || array.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("props.%s 必须是结构体数组", spec.AlignKey)
	}
	entry := array.Elem()
	field := repeaterJSONField(entry, spec.Field)
	if field == nil || field.Kind() != reflect.String {
		return fmt.Errorf("props.%s[].%s 必须是字符串字段", spec.AlignKey, spec.Field)
	}
	seen := map[string]bool{spec.Field: true}
	for _, extra := range spec.Extra {
		if seen[extra.Key] || extra.Label == "" {
			return fmt.Errorf("附加字段 %s 重复或缺少名称", extra.Key)
		}
		seen[extra.Key] = true
		field := repeaterJSONField(entry, extra.Key)
		switch extra.Kind {
		case "", "bool":
			if field == nil || field.Kind() != reflect.Bool {
				return fmt.Errorf("props.%s[].%s 必须是布尔字段", spec.AlignKey, extra.Key)
			}
		case "text", "url", "icon", "media":
			if field == nil || field.Kind() != reflect.String {
				return fmt.Errorf("props.%s[].%s 必须是字符串字段（%s 控件）", spec.AlignKey, extra.Key, extra.Kind)
			}
		default:
			return fmt.Errorf("附加字段 %s 的控件类型 %q 不支持（可选 bool/text/url/icon/media）", extra.Key, extra.Kind)
		}
	}
	return nil
}

func repeaterJSONField(t reflect.Type, key string) reflect.Type {
	if key == "" || key == "-" {
		return nil
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.IsExported() && strings.Split(f.Tag.Get("json"), ",")[0] == key {
			return f.Type
		}
	}
	return nil
}

func AlignedRepeaterFor(typeName string) *AlignedRepeaterSpec {
	entry, ok := registry[typeName]
	if !ok {
		return nil
	}
	p, ok := entry.component.(AlignedRepeaterProvider)
	if !ok {
		return nil
	}
	spec := p.AlignedRepeater()
	spec.Type = typeName
	return &spec
}
