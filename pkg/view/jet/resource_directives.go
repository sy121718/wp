package jet

import (
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/view/engine"
)

const resourcePartial = "/admin/partials/resource.html"

var requestMethods = map[string]string{
	"href": "GET", "action": "GET", "hx-get": "GET", "hx-post": "POST", "hx-put": "PUT", "hx-patch": "PATCH", "hx-delete": "DELETE",
}

func validRequestMethod(s string) bool {
	switch s {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
		return true
	}
	return false
}

// 静态授权目标用于独立区块。自动模式只接受唯一、明确的请求地址。
// 动态地址绑定到 if 的局部变量，保证检查和实际输出使用同一个值。
func compileAccess(tag string, d engine.ElementAttribute, attrs []engine.ElementAttribute) (engine.ElementGuard, error) {
	var g engine.ElementGuard
	resource := d.Name == "x-resource"
	if d.HasValue {
		parts := strings.Fields(d.Value)
		if len(parts) == 1 {
			parts = []string{"GET", parts[0]}
		}
		if resource || len(parts) != 2 || !validRequestMethod(parts[0]) || !strings.HasPrefix(parts[1], "/") || strings.Contains(parts[1], "{{") {
			return g, fmt.Errorf("需要静态站内路径，可在前面指定 HTTP 方法")
		}
		g.Condition = fmt.Sprintf("canAccess(%q, %q)", parts[1], parts[0])
		return g, nil
	}
	var url, method, formMethod, key string
	for _, a := range attrs {
		name := strings.ToLower(strings.TrimPrefix(a.Name, ":"))
		if name == "method" {
			if strings.HasPrefix(a.Name, ":") || !a.HasValue {
				return g, fmt.Errorf("表单需要静态方法")
			}
			formMethod = strings.ToUpper(a.Value)
			if !validRequestMethod(formMethod) {
				return g, fmt.Errorf("无效的方法 %q", a.Value)
			}
		}
		if _, ok := requestMethods[name]; !ok {
			continue
		}
		if key != "" || !a.HasValue || strings.TrimSpace(a.Value) == "" || strings.Contains(a.Value, "{{") {
			return g, fmt.Errorf("需要唯一的请求地址，动态地址使用 :属性 绑定")
		}
		method = requestMethods[name]
		key = name
		if strings.HasPrefix(a.Name, ":") {
			url = "(" + a.Value + ")"
			g.BindAttr = a.Name
			g.BoundValue = "__requestURL"
		} else {
			url = strconv.Quote(a.Value)
		}
	}
	if key == "" {
		return g, fmt.Errorf("找不到请求地址")
	}
	if key == "action" && formMethod != "" {
		method = formMethod
	}
	if resource {
		if tag != "a" || key != "href" {
			return g, fmt.Errorf("仅用于带 href 的链接")
		}
		g.Import = resourcePartial
		g.BodyBlock = "resourceLabel"
		g.BodyArg = "item=__resource"
		g.Condition = "__resource := resource(" + url + ", \"GET\"); __resource"
		if g.BindAttr != "" {
			g.BoundValue = "__resource.URL"
		}
	} else if g.BindAttr != "" {
		g.Condition = fmt.Sprintf("__requestURL := %s; canAccess(__requestURL, %q)", url, method)
	} else {
		g.Condition = fmt.Sprintf("canAccess(%s, %q)", url, method)
	}
	return g, nil
}
