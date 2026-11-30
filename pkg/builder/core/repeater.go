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
//   - select：下拉选择（字段必须是 string，Options 提供取值）
//   - color / richtext / datetime / number：颜色 / 富文本 / 时间 / 数字行内控件
//     （text/url/icon/media/select/color/richtext/datetime 的字段都必须是 string；
//     number 字段必须是数值类型）
type RepeaterExtra struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind,omitempty"`

	// Options 是 select 的取值列表；其它 kind 不允许携带。
	Options []RepeaterOption `json:"options,omitempty"`

	// ShowWhen 让本字段只在同行的 select 取到指定值时显示（如「打开链接」才显示链接输入）。
	ShowWhen *RepeaterShowWhen `json:"showWhen,omitempty"`
}

// RepeaterOption 是重复项行内下拉的一个选项。
type RepeaterOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// RepeaterShowWhen 指向同行另一个 select 附加字段，取值命中 Values 时本字段可见。
type RepeaterShowWhen struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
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
	kinds := map[string]string{}
	for _, extra := range spec.Extra {
		if seen[extra.Key] || extra.Label == "" {
			return fmt.Errorf("附加字段 %s 重复或缺少名称", extra.Key)
		}
		seen[extra.Key] = true
		kinds[extra.Key] = extra.Kind
		field := repeaterJSONField(entry, extra.Key)
		switch extra.Kind {
		case "", "bool":
			if field == nil || field.Kind() != reflect.Bool {
				return fmt.Errorf("props.%s[].%s 必须是布尔字段", spec.AlignKey, extra.Key)
			}
		case "text", "url", "icon", "media", "color", "richtext", "datetime":
			if field == nil || field.Kind() != reflect.String {
				return fmt.Errorf("props.%s[].%s 必须是字符串字段（%s 控件）", spec.AlignKey, extra.Key, extra.Kind)
			}
		case "number":
			if field == nil || !isRepeaterNumber(field.Kind()) {
				return fmt.Errorf("props.%s[].%s 必须是数值字段（number 控件）", spec.AlignKey, extra.Key)
			}
		case "select":
			if field == nil || field.Kind() != reflect.String {
				return fmt.Errorf("props.%s[].%s 必须是字符串字段（select 控件）", spec.AlignKey, extra.Key)
			}
			if len(extra.Options) == 0 {
				return fmt.Errorf("附加字段 %s 是下拉选择，但没有任何选项", extra.Key)
			}
			opts := map[string]bool{}
			for _, opt := range extra.Options {
				if opt.Value == "" {
					return fmt.Errorf("附加字段 %s 的选项值不能为空", extra.Key)
				}
				if opts[opt.Value] {
					return fmt.Errorf("附加字段 %s 的选项值 %q 重复", extra.Key, opt.Value)
				}
				opts[opt.Value] = true
			}
		default:
			return fmt.Errorf("附加字段 %s 的控件类型 %q 不支持（可选 bool/text/url/icon/media/select/color/number/richtext/datetime）", extra.Key, extra.Kind)
		}
		if extra.Kind != "select" && len(extra.Options) > 0 {
			return fmt.Errorf("附加字段 %s 只有 select 控件可以声明选项", extra.Key)
		}
	}
	// 条件显示只能指向同行一个真实存在的 select 字段。
	for _, extra := range spec.Extra {
		if extra.ShowWhen == nil {
			continue
		}
		if extra.ShowWhen.Key == extra.Key || extra.ShowWhen.Key == spec.Field {
			return fmt.Errorf("附加字段 %s 的条件显示不能引用自身或主文案", extra.Key)
		}
		if kinds[extra.ShowWhen.Key] != "select" {
			return fmt.Errorf("附加字段 %s 的条件显示必须引用同行一个 select 字段", extra.Key)
		}
		if len(extra.ShowWhen.Values) == 0 {
			return fmt.Errorf("附加字段 %s 的条件显示缺少取值", extra.Key)
		}
	}
	return nil
}

func isRepeaterNumber(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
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
