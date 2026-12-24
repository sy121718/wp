package main

import (
	"fmt"
	"mime/multipart"
	"reflect"
	"strings"

	"go_wp/internal/tools/writecontracts"
	"go_wp/pkg/response"
)

func actionDeclarations() ([]byte, error) {
	return jsonDeclarations(wireHTTP, typeSource{typ: reflect.TypeFor[response.ActionResponse]()})
}

// 只生成静态类型，不创建 SDK、运行时路由目录或额外加载依赖。
func (d *declarations) endpoints(endpoints []writecontracts.BrowserEndpoint) (string, error) {
	if len(endpoints) == 0 {
		return "", nil
	}
	var out strings.Builder
	out.WriteString("\ndeclare global {\n    interface WPBrowserEndpoints {\n")
	seen := map[string]bool{}
	for _, ep := range endpoints {
		method, path, ok := strings.Cut(ep.Key, " ")
		if !ok || !strings.HasPrefix(path, "/") || seen[ep.Key] {
			return "", fmt.Errorf("端点重复或非法：%s", ep.Key)
		}
		seen[ep.Key] = true
		output, err := d.shape(ep.Output, "        ")
		if err != nil {
			return "", fmt.Errorf("%s 响应：%w", ep.Key, err)
		}
		in := "never"
		switch ep.Encoding {
		case "none":
		case "json":
			// 请求由 jsonx 解码。复用应用侧已有声明，不用 HTTP 输出的判空规则。
			if !tsIdentifier.MatchString(ep.Input.Name()) {
				return "", fmt.Errorf("%s JSON 输入无具名声明", ep.Key)
			}
			in = fmt.Sprintf("import('./application-json.generated.d.ts').%s", ep.Input.Name())
		case "query", "form", "multipart":
			in, err = inputFields(ep.Input, ep.Encoding)
			if err != nil {
				return "", fmt.Errorf("%s：%w", ep.Key, err)
			}
		default:
			return "", fmt.Errorf("%s 输入协议未登记", ep.Key)
		}
		fmt.Fprintf(&out, "        %q: { method: %q; path: %q; encoding: %q; input: %s; data: %s };\n", ep.Key, method, path, ep.Encoding, in, output.String())
	}
	out.WriteString("    }\n}\n")
	return out.String(), nil
}

// URLSearchParams 和 FormData 使用字符串表示普通值，文件只接受 File。
func inputFields(t reflect.Type, codec string) (string, error) {
	var out strings.Builder
	out.WriteString("{ ")
	seen := map[string]bool{}
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := f.Tag.Get("form")
		if codec == "query" && f.Tag.Get("query") != "" {
			name = f.Tag.Get("query")
		}
		name, _, _ = strings.Cut(name, ",")
		if name == "-" {
			continue
		}
		if !tsIdentifier.MatchString(name) || seen[name] {
			return "", fmt.Errorf("%s.%s 缺少有效且唯一的输入名 %q", t, f.Name, name)
		}
		seen[name] = true
		required := strings.Contains(","+f.Tag.Get("binding")+",", ",required,")
		typ := f.Type
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		value := "string"
		switch typ.Kind() {
		case reflect.String:
		case reflect.Slice:
			// 同名键逐项 append，不能把数组转换成一个逗号拼接的值。
			if typ.Elem().Kind() != reflect.String {
				return "", fmt.Errorf("%s.%s 不支持的输入类型 %s", t, f.Name, typ)
			}
			value = "string[]"
		case reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint32, reflect.Uint64:
			value = "`${bigint}`"
		case reflect.Bool:
			value = `"true" | "false"`
		default:
			if typ != reflect.TypeFor[multipart.FileHeader]() || codec != "multipart" {
				return "", fmt.Errorf("%s.%s 不支持的输入类型 %s", t, f.Name, typ)
			}
			value = "File"
			required = true
		}
		if !required {
			name += "?"
		}
		fmt.Fprintf(&out, "%s: %s; ", name, value)
	}
	return out.String() + "}", nil
}
