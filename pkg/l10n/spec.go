package l10n

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// FieldKind 与 sys_localization.field_kind 的取值一一对应。
type FieldKind string

const (
	KindPlain FieldKind = "plain"
	KindText  FieldKind = "text"
	KindHTML  FieldKind = "html"
	KindMedia FieldKind = "media"
	KindURL   FieldKind = "url"
	KindSlug  FieldKind = "slug"
)

// Valid 判断 kind 是否属于 DDL 允许的集合。
func (k FieldKind) Valid() bool {
	switch k {
	case KindPlain, KindText, KindHTML, KindMedia, KindURL, KindSlug:
		return true
	}
	return false
}

// FieldSpec 是单个字段的本地化声明，唯一来源是 l10n Struct Tag。
type FieldSpec struct {
	Kind     FieldKind
	MaxBytes int
	MaxRunes int
	Skip     bool
}

// Declared 表示该字段参与本地化（非跳过）。
func (s FieldSpec) Declared() bool { return !s.Skip }

// TagName 是唯一元数据来源的 Struct Tag 名。
const TagName = "l10n"

// ParseTag 解析 l10n 标签值：
//
//	"-"                         跳过，不参与本地化
//
// 名为 ID 的 string 字段始终视为稳定标识：不参与本地化，也不要求标签。
//
//	"plain"                     纯文本
//	"text,maxBytes=800,maxRunes=400"
//	"html" / "media" / "url" / "slug"
func ParseTag(raw string) (FieldSpec, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return FieldSpec{}, errors.New("l10n tag 为空")
	}
	if raw == "-" {
		return FieldSpec{Skip: true}, nil
	}
	parts := strings.Split(raw, ",")
	kind := FieldKind(strings.TrimSpace(parts[0]))
	if !kind.Valid() {
		return FieldSpec{}, fmt.Errorf("未知的 l10n kind: %q", parts[0])
	}
	spec := FieldSpec{Kind: kind}
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, value, ok := strings.Cut(part, "=")
		if !ok {
			return FieldSpec{}, fmt.Errorf("l10n 选项缺少取值: %q", part)
		}
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n <= 0 {
			return FieldSpec{}, fmt.Errorf("l10n 选项 %s 必须为正整数: %q", name, value)
		}
		switch strings.TrimSpace(name) {
		case "maxBytes":
			spec.MaxBytes = n
		case "maxRunes":
			spec.MaxRunes = n
		default:
			return FieldSpec{}, fmt.Errorf("未知的 l10n 选项: %q", name)
		}
	}
	return spec, nil
}

// Field 是扫描结果的一项：Name 为 Go 字段路径（切片用 A.B 表示元素字段）。
type Field struct {
	Name string
	Spec FieldSpec
}

// Option 控制扫描严格度。
type Option struct {
	// RequireTag 为真时，struct 里的 string 字段必须有 l10n 标签（"..." 或 "-"）。
	RequireTag bool
	// RequireSliceID 为真时，含 l10n 字段的 slice 元素必须声明 ID string。
	RequireSliceID bool
}

// RequireTagOption 是门禁使用的严格模式。
var RequireTagOption = Option{RequireTag: true, RequireSliceID: true}

// ScanType 反射扫描结构体的本地化字段声明，返回按字段名排序的列表。
// 传入非 struct（或指针指向 struct）时报错。
func ScanType(t reflect.Type, opt Option) ([]Field, error) {
	if t == nil {
		return nil, errors.New("l10n 扫描目标为 nil 类型")
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("l10n 扫描只接受结构体，实际 %s", t)
	}
	var fields []Field
	var errs []error
	scanStruct(t, "", opt, map[reflect.Type]bool{}, &fields, &errs)
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
	return fields, nil
}

func scanStruct(t reflect.Type, prefix string, opt Option, stack map[reflect.Type]bool, out *[]Field, errs *[]error) {
	// 自引用结构（如 container 的嵌套子容器）会让递归无界，按调用栈防环。
	if stack[t] {
		return
	}
	stack[t] = true
	defer delete(stack, t)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := prefix + f.Name
		switch f.Type.Kind() {
		case reflect.String:
			// ID 是稳定槽位标识，不参与翻译，也不要求 l10n 标签。
			if f.Name == "ID" {
				continue
			}
			raw, has := f.Tag.Lookup(TagName)
			if !has {
				if opt.RequireTag {
					*errs = append(*errs, fmt.Errorf("%s.%s 缺少 l10n 标签（需要声明类型或 \"-\"）", t.Name(), name))
				}
				continue
			}
			spec, err := ParseTag(raw)
			if err != nil {
				*errs = append(*errs, fmt.Errorf("%s.%s: %w", t.Name(), name, err))
				continue
			}
			if spec.Skip {
				continue
			}
			*out = append(*out, Field{Name: name, Spec: spec})
		case reflect.Slice:
			elem := f.Type.Elem()
			for elem.Kind() == reflect.Pointer {
				elem = elem.Elem()
			}
			if elem.Kind() != reflect.Struct {
				continue
			}
			inner := prefix + f.Name + "."
			before := len(*out)
			scanStruct(elem, inner, opt, stack, out, errs)
			if opt.RequireSliceID && len(*out) > before && !hasStringField(elem, "ID") {
				*errs = append(*errs, fmt.Errorf("%s.%s 的元素含本地化字段，必须声明稳定的 ID string", t.Name(), f.Name))
			}
		}
	}
}

func hasStringField(t reflect.Type, name string) bool {
	f, ok := t.FieldByName(name)
	return ok && f.Type.Kind() == reflect.String
}
