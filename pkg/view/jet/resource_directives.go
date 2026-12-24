package jet

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"go_wp/pkg/view/engine"
)

const resourcePartial = "/admin/partials/resource.html"

var requestMethods = map[string]string{
	"href": "GET", "action": "GET", "formaction": "POST", "data-drawer-src": "GET", "data-read-src": "GET",
	"hx-post": "POST", "hx-put": "PUT", "hx-patch": "PATCH", "hx-delete": "DELETE",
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
	for _, a := range attrs {
		name := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(a.Name, "t:"), ":"))
		_, request := requestMethods[name]
		if a.Name == "" || (strings.HasPrefix(a.Name, "t:") && (request || name == "method" || name == "formmethod" || name == "type")) {
			return g, fmt.Errorf("守卫不允许动态拼接请求属性")
		}
		if d.HasValue && request {
			return g, fmt.Errorf("已有请求地址，请使用无值的 x-can")
		}
	}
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
	var submit, postOverride bool
	for _, a := range attrs {
		name := strings.ToLower(strings.TrimPrefix(a.Name, ":"))
		if name == "type" {
			submit = !strings.HasPrefix(a.Name, ":") && strings.EqualFold(a.Value, "submit")
		}
		if name == "formmethod" {
			postOverride = !strings.HasPrefix(a.Name, ":") && strings.EqualFold(a.Value, "post")
		}
		if name == "method" {
			if strings.HasPrefix(a.Name, ":") || !a.HasValue {
				return g, fmt.Errorf("表单需要静态方法")
			}
			formMethod = strings.ToUpper(a.Value)
			if formMethod != "GET" && formMethod != "POST" {
				return g, fmt.Errorf("无效的方法 %q", a.Value)
			}
		}
		if strings.HasPrefix(name, "data-hx-") {
			return g, fmt.Errorf("自动权限判断不支持 data-hx- 属性")
		}
		nextMethod, ok := requestMethods[name]
		if !ok {
			continue
		}
		if key != "" || !a.HasValue || strings.TrimSpace(a.Value) == "" || strings.Contains(a.Value, "{{") {
			return g, fmt.Errorf("需要唯一的请求地址，动态地址使用 :属性 绑定")
		}
		method = nextMethod
		key = name
		if strings.HasPrefix(a.Name, ":") {
			url = "(" + a.Value + ")"
			g.BindAttr = a.Name
			g.BoundValue = "__requestURL"
		} else {
			url = strconv.Quote(html.UnescapeString(a.Value))
		}
	}
	if key == "" {
		return g, fmt.Errorf("找不到请求地址")
	}

	if key == "action" && tag != "form" {
		return g, fmt.Errorf("action 仅可用于 form")
	}
	g.GuardedAttr = key
	if key == "action" && formMethod != "" {
		method = formMethod
	}
	// 编译单个元素时看不到宿主表单，不能猜测继承的请求方法。
	if key == "formaction" && ((tag != "button" && tag != "input") || !submit || !postOverride || formMethod != "") {
		return g, fmt.Errorf("自动判断 formaction 权限需要 type=submit 和 formmethod=post")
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
