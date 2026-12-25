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

// 自定义正文在调用方作用域执行，守卫包住整个组件，拒绝时也不执行正文。
// 资源包含经过权限检查的完整 URL，开块与简写都复用同一份查询结果。
func bindResourceControl(def *engine.SugarComponent, attr, method string, leafOnly ...string) {
	def.DualMode = true
	def.OpenBlock, def.CloseBlock = def.Block+"Open", def.Block+"Close"
	def.LeafOnlyProps = leafOnly
	def.BindProps = []string{attr}
	def.Forbidden = map[string]string{"t:" + attr: "请求地址不能取词"}
	def.InScope = func(_ string, props map[string]string) (string, error) {
		url := props[attr]
		if url == "" || isInvalidResourceAttr(url) {
			return "", fmt.Errorf("%s 需要请求地址，动态表达式请用 :%s", attr, attr)
		}
		if attr == "action" {
			if err := validateResourceAction(props); err != nil {
				return "", err
			}
		}
		props[attr] = "__resource"
		return fmt.Sprintf("__resource := resource(%s, %q); __resource", url, method), nil
	}
}

func isInvalidResourceAttr(expr string) bool {
	expr = strings.TrimSpace(expr)
	if literal, err := strconv.Unquote(expr); err == nil {
		return strings.TrimSpace(literal) == "" || strings.Contains(literal, "{{")
	}
	return expr == "true"
}

// 普通结果区应保留给下次提交。替换或移除节点时必须显式指定目标。
// 含行标识的 :id、:target 由 Jet 逐行求值，浏览器按实际表单和目标绑定。
func validateResourceAction(props map[string]string) error {
	swap := "innerHTML"
	if raw, ok := props["swap"]; ok {
		swap, _ = strconv.Unquote(strings.TrimSpace(raw))
		switch swap {
		case "innerHTML", "outerHTML", "delete", "morph":
		default:
			return fmt.Errorf("swap 仅支持静态 innerHTML、outerHTML、delete 或 morph")
		}
	}
	for _, key := range []string{"id", "target"} {
		raw, ok := props[key]
		if !ok {
			if key == "target" && swap != "innerHTML" {
				return fmt.Errorf("swap=%s 必须指定 target 为 this 或 #id", swap)
			}
			continue
		}
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "(") {
			continue
		}
		value, err := strconv.Unquote(raw)
		if err != nil || value == "" || strings.Contains(value, "{{") || strings.ContainsAny(value, " \t\r\n\f") {
			return fmt.Errorf("%s 需要非空标识，动态表达式请用 :%s", key, key)
		}
		if key == "target" && value != "this" && !(value == "result" && swap == "innerHTML") &&
			!(strings.HasPrefix(value, "#") && len(value) > 1 && !strings.Contains(value[1:], "#")) {
			return fmt.Errorf("target 仅支持 this、#id 或配合 innerHTML 的 result")
		}
	}
	// hidden 与 host-status 控制闭合块是否输出内部状态区，必须是静态布尔值。
	isHidden := false
	for _, key := range []string{"hidden", "hostStatus"} {
		if raw, ok := props[key]; ok {
			trimmed := strings.TrimSpace(raw)
			if trimmed != "true" && trimmed != "false" {
				return fmt.Errorf("%s 仅支持静态布尔值，不支持动态表达式", key)
			}
			if key == "hidden" && trimmed == "true" {
				isHidden = true
			}
		}
	}
	feedback := ""
	if raw, ok := props["feedback"]; ok {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "(") {
			return fmt.Errorf("feedback 仅支持静态 toast、inline 或 silent")
		}
		val, err := strconv.Unquote(trimmed)
		if err != nil || (val != "toast" && val != "inline" && val != "silent") {
			return fmt.Errorf("feedback 仅支持静态 toast、inline 或 silent")
		}
		feedback = val
	}
	if isHidden {
		if _, hasID := props["id"]; !hasID {
			return fmt.Errorf("hidden 表单必须指定 id 或 :id，供外部 button[form] 关联")
		}
		if feedback == "inline" {
			return fmt.Errorf("hidden 表单不能使用 feedback=\"inline\"")
		}
		for _, leafProp := range []string{"label", "iconName", "params", "className"} {
			if _, ok := props[leafProp]; ok {
				return fmt.Errorf("hidden 表单需使用外部提交按钮，不能同时声明 %s", leafProp)
			}
		}
	}
	if raw, ok := props["danger"]; ok {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "false" {
			confirmRaw, hasConfirm := props["confirm"]
			if !hasConfirm {
				return fmt.Errorf("danger 标记必须配合 confirm 或 t:confirm 使用")
			}
			if lit, err := strconv.Unquote(strings.TrimSpace(confirmRaw)); err == nil && strings.TrimSpace(lit) == "" {
				return fmt.Errorf("danger 标记的 confirm 文案不能为空")
			}
		}
	}
	return nil
}
