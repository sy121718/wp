package main

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"go_wp/internal/tools/writecontracts"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

// 同一 Go 字段在 HTTP 响应与 jsonx 数据岛中可能有不同的缺省规则。
type wireCodec uint8

const (
	wireJSONX wireCodec = iota
	wireHTTP
)

var tsIdentifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

type typeSource struct {
	typ  reflect.Type
	name string
}

type declarations struct {
	codec wireCodec
	names map[reflect.Type]string
	queue []reflect.Type
	used  map[string]reflect.Type
}

// jsonDeclarations 只遍历显式登记的契约及其字段，不扫描 Go 包或猜测自定义编码。
func jsonDeclarations(codec wireCodec, roots ...typeSource) ([]byte, error) {
	return generateDeclarations(codec, nil, roots...)
}

func generateDeclarations(codec wireCodec, endpoints []writecontracts.BrowserEndpoint, roots ...typeSource) ([]byte, error) {
	d := declarations{codec: codec, names: map[reflect.Type]string{}, used: map[string]reflect.Type{}}
	for _, root := range roots {
		if root.name != "" {
			if prev := d.names[root.typ]; prev != "" && prev != root.name {
				return nil, fmt.Errorf("%s 的 TS 名称冲突：%s 和 %s", root.typ, prev, root.name)
			}
			d.names[root.typ] = root.name
		}
	}
	for _, root := range roots {
		if root.typ.Kind() != reflect.Struct || hasCustomJSON(root.typ) {
			return nil, fmt.Errorf("不支持生成 %s 的声明", root.typ)
		}
		if _, err := d.reference(root.typ); err != nil {
			return nil, err
		}
	}
	ep, err := d.endpoints(endpoints)
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	out.WriteString("// 由 go run ./cmd/workbench-contracts 生成；请修改实际 Go JSON 契约。\n")
	for i := 0; i < len(d.queue); i++ {
		typ := d.queue[i]
		body, err := d.fields(typ, "    ")
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "\nexport interface %s %s\n", d.names[typ], body)
	}
	out.WriteString(ep)
	return []byte(out.String()), nil
}

func (d *declarations) reference(typ reflect.Type) (string, error) {
	name := d.names[typ]
	if name == "" {
		name = typ.Name()
	}
	if !tsIdentifier.MatchString(name) {
		return "", fmt.Errorf("%s 的 TS 名称 %q 无效", typ, name)
	}
	if prior, ok := d.used[name]; !ok {
		d.names[typ], d.used[name] = name, typ
		d.queue = append(d.queue, typ)
	} else if prior != typ {
		return "", fmt.Errorf("%s 与 %s 的 TS 名称 %q 重复", prior, typ, name)
	}
	return name, nil
}

func (d *declarations) fields(typ reflect.Type, indent string) (string, error) {
	var out strings.Builder
	out.WriteString("{\n")
	keys := map[string]bool{}
	var flatten func(reflect.Type, bool) error
	visiting := map[reflect.Type]bool{}
	flatten = func(typ reflect.Type, optional bool) error {
		if visiting[typ] {
			return fmt.Errorf("递归嵌入 %s", typ)
		}
		visiting[typ] = true
		defer delete(visiting, typ)
		for i := range typ.NumField() {
			field := typ.Field(i)
			tag := field.Tag.Get("json")
			if tag == "-" {
				continue
			}
			if field.Anonymous && tag == "" {
				base := field.Type
				if base.Kind() == reflect.Pointer {
					base = base.Elem()
				}
				if base.Kind() == reflect.Struct {
					if hasCustomJSON(base) {
						return fmt.Errorf("%s.%s 嵌入字段自定义编码", typ, field.Name)
					}
					if err := flatten(base, optional || field.Type.Kind() == reflect.Pointer); err != nil {
						return fmt.Errorf("%s.%s：%w", typ, field.Name, err)
					}
					continue
				}
			}
			if !field.IsExported() {
				continue
			}
			if field.Anonymous && strings.HasPrefix(tag, ",") {
				return fmt.Errorf("%s.%s 嵌入字段的标签缺少名称", typ, field.Name)
			}
			key, opts, err := jsonTag(field)
			if err != nil || keys[key] {
				return fmt.Errorf("%s.%s：不支持或重复的 JSON 标签 %q", typ, field.Name, tag)
			}
			keys[key] = true
			shape, err := d.fieldShape(field.Type, indent+"    ", opts)
			if err != nil {
				return fmt.Errorf("%s.%s：%w", typ, field.Name, err)
			}
			if optional || opts.omitZero || (opts.omitEmpty && d.canEncodeEmpty(field.Type)) {
				key += "?"
			}
			fmt.Fprintf(&out, "%s%s: %s;\n", indent, key, shape.String())
		}
		return nil
	}
	if err := flatten(typ, false); err != nil {
		return "", err
	}
	out.WriteString(indent[:len(indent)-4] + "}")
	return out.String(), nil
}

type fieldOptions struct{ omitEmpty, omitZero, quoted bool }

func jsonTag(field reflect.StructField) (string, fieldOptions, error) {
	parts := strings.Split(field.Tag.Get("json"), ",")
	name := parts[0]
	if name == "" {
		name = field.Name
	}
	var opts fieldOptions
	for _, part := range parts[1:] {
		var flag *bool
		switch part {
		case "omitempty":
			flag = &opts.omitEmpty
		case "omitzero":
			flag = &opts.omitZero
		case "string":
			flag = &opts.quoted
		}
		if flag == nil || *flag {
			return "", opts, fmt.Errorf("不支持或重复的标签选项 %q", part)
		}
		*flag = true
	}
	if !tsIdentifier.MatchString(name) {
		return "", opts, fmt.Errorf("不支持的字段名 %q", name)
	}
	return name, opts, nil
}

type tsShape struct {
	text     string
	nullable bool
}

func (s tsShape) String() string {
	if s.nullable && s.text != "unknown" {
		return s.text + " | null"
	}
	return s.text
}

func (d *declarations) fieldShape(typ reflect.Type, indent string, opts fieldOptions) (tsShape, error) {
	if opts.quoted {
		base := typ
		if base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		// 只支持明确的整数标识符，不把 ,string 当成任意类型的转换器。
		if base.Kind() < reflect.Int || base.Kind() > reflect.Uint64 || hasCustomJSON(base) {
			return tsShape{}, fmt.Errorf("%s 不支持整数的 string 标签", typ)
		}
		return tsShape{text: "string", nullable: typ != base && !opts.omitEmpty && !opts.omitZero}, nil
	}
	shape, err := d.shape(typ, indent)
	if err != nil || (!opts.omitEmpty && !opts.omitZero) {
		return shape, err
	}
	if opts.omitEmpty && d.codec == wireJSONX {
		shape.nullable = false // 编码成 null 会被 jsonx 的 omitempty 省略。
	} else if typ.Kind() == reflect.Pointer {
		// HTTP omitempty 和 omitzero 只省略 nil 指针，非 nil 指针可能编码成 null。
		inner, err := d.shape(typ.Elem(), indent)
		return tsShape{text: shape.text, nullable: inner.nullable}, err
	} else if opts.omitZero || d.canEncodeEmpty(typ) {
		shape.nullable = false
	}
	return shape, nil
}

func (d *declarations) shape(typ reflect.Type, indent string) (tsShape, error) {
	switch typ {
	case reflect.TypeFor[json.RawMessage](), reflect.TypeFor[any]():
		return tsShape{text: "unknown"}, nil
	case reflect.TypeFor[utils.JSONTime]():
		// utils.JSONTime.MarshalJSON 用毫秒，零时刻是 null。
		return tsShape{text: "number", nullable: true}, nil
	case reflect.TypeFor[time.Time]():
		return tsShape{text: "string"}, nil
	}
	if typ.Kind() == reflect.Pointer {
		shape, err := d.shape(typ.Elem(), indent)
		shape.nullable = true
		return shape, err
	}
	if hasCustomJSON(typ) {
		return tsShape{}, fmt.Errorf("%s 使用自定义 JSON 编码", typ)
	}
	switch typ.Kind() {
	case reflect.String:
		return tsShape{text: "string"}, nil
	case reflect.Bool:
		return tsShape{text: "boolean"}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		// number 只描述既有 JSON 的类型，不保证 64 位整数在 JS 中精确；需要原样传递的 ID 应编码成字符串。
		return tsShape{text: "number"}, nil
	case reflect.Slice, reflect.Array:
		if typ.Kind() == reflect.Slice && typ.Elem().Kind() == reflect.Uint8 {
			break // 普通 []byte 并非 JSON 数组。
		}
		elem, err := d.shape(typ.Elem(), indent)
		return tsShape{text: "Array<" + elem.String() + ">", nullable: typ.Kind() == reflect.Slice}, err
	case reflect.Map:
		if typ.Key().Kind() == reflect.String && !hasCustomJSON(typ.Key()) {
			elem, err := d.shape(typ.Elem(), indent)
			return tsShape{text: "Record<string, " + elem.String() + ">", nullable: true}, err
		}
	case reflect.Struct:
		if typ.Name() == "" {
			body, err := d.fields(typ, indent)
			return tsShape{text: body}, err
		}
		name, err := d.reference(typ)
		return tsShape{text: name}, err
	}
	return tsShape{}, fmt.Errorf("不支持 JSON 类型 %s", typ)
}

func (d *declarations) canEncodeEmpty(typ reflect.Type) bool {
	if d.codec == wireHTTP {
		// HTTP 编码器按 Go 值判空；非 nil 指针、struct 本身不会被省略。
		switch typ.Kind() {
		case reflect.Array:
			return typ.Len() == 0
		case reflect.Struct:
			return false
		default:
			return true
		}
	}
	// jsonx 按编码结果判空，数字、布尔值及其字符串编码都不会被省略。
	switch typ.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return false
	case reflect.Array:
		return typ.Len() == 0
	case reflect.Struct:
		if typ == reflect.TypeFor[time.Time]() {
			return false
		}
		if typ == reflect.TypeFor[utils.JSONTime]() {
			return true
		}
		for i := range typ.NumField() {
			f := typ.Field(i)
			if !f.IsExported() || f.Tag.Get("json") == "-" {
				continue
			}
			_, opts, _ := jsonTag(f)
			if !opts.omitZero && (!opts.omitEmpty || !d.canEncodeEmpty(f.Type)) {
				return false
			}
		}
	}
	return true
}

func hasCustomJSON(typ reflect.Type) bool {
	// 指针的方法集也包含值方法；只读自定义解码不影响出站形状。
	ptr := reflect.PointerTo(typ)
	for _, method := range []string{"MarshalJSON", "MarshalJSONTo", "MarshalText", "AppendText"} {
		if _, ok := ptr.MethodByName(method); ok {
			return true
		}
	}
	return false
}
