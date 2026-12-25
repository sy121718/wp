package openapi

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// schemaBuilder 把 Go 类型转成 OpenAPI schema，并把命名结构体登记到 components.schemas。
type schemaBuilder struct {
	spec *Spec
}

// envelope 生成仓库真实的响应信封：{code, message, data}。
//
// 字段名与 pkg/response.Response 的 json tag 一致；data 为可选的业务载荷。
func (b *schemaBuilder) envelope(data any) map[string]any {
	properties := map[string]any{
		"code":    map[string]any{"type": "integer", "description": "业务状态码（与 HTTP 状态对齐）"},
		"message": map[string]any{"type": "string", "description": "对外文案"},
	}
	if data != nil {
		properties["data"] = b.schemaForValue(data)
	} else {
		properties["data"] = map[string]any{"description": "业务载荷（错误时可能缺省）"}
	}
	return map[string]any{
		"type":       "object",
		"required":   []string{"code", "message"},
		"properties": properties,
	}
}

// parameters 把结构体字段展开成 OpenAPI 参数（in: path/query）。
func (b *schemaBuilder) parameters(source any, in string) ([]map[string]any, error) {
	t := reflect.TypeOf(source)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("openapi: %s 参数必须是结构体", in)
	}

	required := in == "path"
	out := make([]map[string]any, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.PkgPath != "" {
			continue
		}
		name := paramName(field)
		if name == "" || name == "-" {
			continue
		}
		fieldSchema := b.schemaOf(field.Type)
		if in == "query" {
			applyValidation(fieldSchema, field, fieldSchema["type"])
		}
		param := map[string]any{
			"name":     name,
			"in":       in,
			"required": required || hasValidation(field, "required"),
			"schema":   fieldSchema,
		}
		if desc := strings.TrimSpace(field.Tag.Get("doc")); desc != "" {
			param["description"] = desc
		}
		out = append(out, param)
	}
	return out, nil
}

func (b *schemaBuilder) schemaForValue(v any) map[string]any {
	if v == nil {
		return map[string]any{}
	}
	return b.schemaOf(reflect.TypeOf(v))
}

func (b *schemaBuilder) schemaOf(t reflect.Type) map[string]any {
	if t == nil {
		return map[string]any{}
	}

	switch t.Kind() {
	case reflect.Pointer:
		inner := b.schemaOf(t.Elem())
		// OpenAPI 3.1 已用 type 数组表达可空，这里用 anyOf 保持语义清晰。
		return map[string]any{"anyOf": []any{inner, map[string]any{"type": "null"}}}
	case reflect.Interface:
		return map[string]any{}
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer", "minimum": 0}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return map[string]any{"type": "string", "format": "byte"}
		}
		return map[string]any{"type": "array", "items": b.schemaOf(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": b.schemaOf(t.Elem())}
	case reflect.Struct:
		if t == reflect.TypeOf(time.Time{}) {
			return map[string]any{"type": "string", "format": "date-time"}
		}
		if t.Name() == "" {
			return b.buildStructSchema(t)
		}
		return b.ref(t)
	default:
		return map[string]any{}
	}
}

// ref 把命名结构体登记到 components.schemas，遇到自身递归时返回 $ref 占位。
func (b *schemaBuilder) ref(t reflect.Type) map[string]any {
	name := schemaName(t)
	b.spec.mu.Lock()
	_, exists := b.spec.schemas[name]
	if !exists {
		// 先占位，打断自引用类型的无限递归。
		b.spec.schemas[name] = map[string]any{}
	}
	b.spec.mu.Unlock()

	if !exists {
		built := b.buildStructSchema(t)
		b.spec.mu.Lock()
		b.spec.schemas[name] = built
		b.spec.mu.Unlock()
	}
	return map[string]any{"$ref": "#/components/schemas/" + name}
}

func (b *schemaBuilder) buildStructSchema(t reflect.Type) map[string]any {
	properties := map[string]any{}
	required := make([]string, 0, t.NumField())

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.PkgPath != "" {
			continue
		}
		name, omitEmpty := jsonName(field)
		if name == "-" {
			continue
		}

		// 匿名字段（内嵌）：展开其属性，避免把组合类型当成嵌套对象。
		if field.Anonymous && name == "" {
			if field.Type.Kind() == reflect.Struct {
				merged := b.buildStructSchema(field.Type)
				if props, ok := merged["properties"].(map[string]any); ok {
					for key, value := range props {
						properties[key] = value
					}
				}
				if req, ok := merged["required"].([]string); ok {
					required = append(required, req...)
				}
			}
			continue
		}
		if name == "" {
			name = strings.ToLower(field.Name[:1]) + field.Name[1:]
		}

		fieldSchema := b.schemaOf(field.Type)
		applyValidation(fieldSchema, field, fieldSchema["type"])
		if desc := strings.TrimSpace(field.Tag.Get("doc")); desc != "" {
			fieldSchema["description"] = desc
		}
		if omitEmpty {
			// omitempty 只影响「是否总是出现」，不影响必填判定。
		}
		properties[name] = fieldSchema
		if hasValidation(field, "required") {
			required = append(required, name)
		}
	}

	schema := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// jsonName 取 json tag 名；返回空串表示未声明（由调用方回退到字段名）。
func jsonName(field reflect.StructField) (string, bool) {
	raw := field.Tag.Get("json")
	if raw == "" {
		return "", false
	}
	parts := strings.Split(raw, ",")
	name := parts[0]
	omitEmpty := false
	for _, opt := range parts[1:] {
		if opt == "omitempty" {
			omitEmpty = true
		}
	}
	return name, omitEmpty
}

// paramName 取查询/表单参数名：query > form > json > 字段名。
func paramName(field reflect.StructField) string {
	for _, tag := range []string{"query", "form", "json"} {
		if raw := field.Tag.Get(tag); raw != "" {
			return strings.Split(raw, ",")[0]
		}
	}
	if field.Name == "" {
		return ""
	}
	return strings.ToLower(field.Name[:1]) + field.Name[1:]
}

func hasValidation(field reflect.StructField, rule string) bool {
	for _, tag := range []string{"validate", "binding"} {
		for _, part := range strings.Split(field.Tag.Get(tag), ",") {
			if strings.TrimSpace(part) == rule {
				return true
			}
		}
	}
	return false
}

// applyValidation 把 validate/binding 规则翻译成 JSON Schema 关键字。
//
// kind 是该字段的基础类型（string/integer/...），min/max 的语义随类型切换。
func applyValidation(schema map[string]any, field reflect.StructField, kind any) {
	for _, tag := range []string{"validate", "binding"} {
		raw := field.Tag.Get(tag)
		if raw == "" {
			continue
		}
		for _, rule := range strings.Split(raw, ",") {
			rule = strings.TrimSpace(rule)
			switch {
			case rule == "email":
				schema["format"] = "email"
			case strings.HasPrefix(rule, "oneof="):
				values := strings.Fields(strings.TrimPrefix(rule, "oneof="))
				if len(values) > 0 {
					schema["enum"] = values
				}
			case strings.HasPrefix(rule, "min="):
				if n, err := strconv.Atoi(strings.TrimPrefix(rule, "min=")); err == nil {
					switch kindName(kind) {
					case "string":
						schema["minLength"] = n
					case "array":
						schema["minItems"] = n
					default:
						schema["minimum"] = n
					}
				}
			case strings.HasPrefix(rule, "max="):
				if n, err := strconv.Atoi(strings.TrimPrefix(rule, "max=")); err == nil {
					switch kindName(kind) {
					case "string":
						schema["maxLength"] = n
					case "array":
						schema["maxItems"] = n
					default:
						schema["maximum"] = n
					}
				}
			}
		}
	}
}

func kindName(kind any) string {
	v, _ := kind.(string)
	return v
}

func schemaName(t reflect.Type) string {
	name := t.Name()
	if pkg := t.PkgPath(); pkg != "" {
		short := pkg[strings.LastIndex(pkg, "/")+1:]
		if short != "" {
			return short + "." + name
		}
	}
	return name
}
