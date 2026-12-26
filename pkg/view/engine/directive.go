package engine

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// ElementAttribute 保留属性是否带值，便于区分布尔指令和空表达式。
type ElementAttribute struct {
	Name, Value string
	HasValue    bool
}

// ElementDirective 在编译时生成局部作用域。条件为 Jet 的 if 子句，正文仍由模板提供。
type ElementDirective struct {
	Name    string
	Compile func(tag string, directive ElementAttribute, attrs []ElementAttribute) (ElementGuard, error)
}
type ElementGuard struct {
	Condition string
	// GuardedAttr 表示本守卫已核验的原生属性，供组件设置默认值。
	GuardedAttr string
	// BindAttr 指向需要复用的动态属性，BoundValue 是条件内声明的局部变量。
	BindAttr, BoundValue string
	// 非空时，元素只能为空，内容由指定模板块渲染。
	Import, BodyBlock, BodyArg string
}

var elementLoop = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(?:\s*,\s*([A-Za-z_][A-Za-z0-9_]*))?\s+in\s+(.+)$`)

type elementScope struct {
	loop  string
	guard ElementGuard
}

func (s elementScope) wrap(src, condition string) string {
	if s.guard.Condition != "" {
		src = "{{if " + s.guard.Condition + "}}" + src + "{{end}}"
	}
	if condition != "" {
		src = "{{if (" + condition + ")}}" + src + "{{end}}"
	}
	if s.loop != "" {
		src = "{{range " + s.loop + "}}" + src + "{{end}}"
	}
	return src
}

// 统一顺序为逐行绑定、局部条件、扩展守卫、正文。被跳过的分支不执行插槽和子组件。
func (p *sugarParser) elementScope(tag string, attrs []parsedAttr) (elementScope, []parsedAttr, error) {
	var sc elementScope
	keep := attrs[:0]
	original := attrs
	for _, a := range attrs {
		if a.rawName == "x-for" || (p.reg != nil && p.reg.directives[a.rawName].Compile != nil) {
			keep = make([]parsedAttr, 0, len(attrs))
			break
		}
	}
	for _, a := range attrs {
		if a.rawName == "x-for" {
			m := elementLoop.FindStringSubmatch(strings.TrimSpace(a.rawValue))
			if sc.loop != "" || m == nil {
				return sc, nil, p.lineErr(a.line, "<%s> x-for 应为 item in items 或 index, item in items，且只能声明一次", tag)
			}
			if m[2] == "" {
				m[2] = m[1]
				m[1] = "_"
			}
			sc.loop = m[1] + ", " + m[2] + " := " + m[3]
			continue
		}
		if p.reg != nil {
			if d, ok := p.reg.directives[a.rawName]; ok {
				if sc.guard.Condition != "" {
					return sc, nil, p.lineErr(a.line, "<%s> 重复声明守卫 %s", tag, a.rawName)
				}
				args := make([]ElementAttribute, len(attrs))
				for i, v := range original {
					args[i] = ElementAttribute{v.rawName, v.rawValue, v.hasValue}
				}
				g, err := d.Compile(tag, ElementAttribute{a.rawName, a.rawValue, a.hasValue}, args)
				if err != nil {
					return sc, nil, p.lineErr(a.line, "<%s> %s: %v", tag, a.rawName, err)
				}
				if g.Condition == "" || (g.BodyBlock != "" && strings.HasPrefix(tag, "x-")) {
					return sc, nil, p.lineErr(a.line, "<%s> 不支持 %s", tag, a.rawName)
				}
				sc.guard = g
				if g.Import != "" {
					p.requireImport(g.Import)
				}
				continue
			}
		}
		keep = append(keep, a)
	}
	if sc.guard.BindAttr != "" {
		for i, a := range keep {
			if a.rawName == sc.guard.BindAttr {
				keep[i].rawValue = sc.guard.BoundValue
			}
		}
	}
	return sc, keep, nil
}

func builtInDirective(name string) bool {
	switch name {
	case "x-if", "x-for", "x-slot", "x-switch", "x-case", "x-default":
		return true
	}
	return false
}

func compileDirectives(ds []ElementDirective) (map[string]ElementDirective, error) {
	out := make(map[string]ElementDirective, len(ds))
	for _, d := range ds {
		if !strings.HasPrefix(d.Name, "x-") || builtInDirective(d.Name) || d.Compile == nil || out[d.Name].Compile != nil {
			return nil, fmt.Errorf("无效或重复的模板指令 %q", d.Name)
		}
		out[d.Name] = d
	}
	return out, nil
}

// 透传限定为模板作者声明的非执行属性。值仍由 Jet 正常转义，禁止拼接任意属性串。
var forwardedName = regexp.MustCompile(`^(?:(?:aria|data)-[a-z0-9][a-z0-9_.-]*|role|tabindex|title|autocomplete|autofocus|inputmode|pattern|readonly|min|max|step|minlength|maxlength|accept|multiple|rows|cols|form|for)$`)

func canForwardAttribute(tag, name string) bool {
	if tag == "input" {
		switch name {
		case "id", "name", "value", "checked", "disabled", "required", "hidden":
			return true
		}
	}
	if tag == "button" {
		switch name {
		case "id", "name", "value", "disabled", "formaction", "formenctype", "formmethod", "formnovalidate", "formtarget", "hidden":
			return true
		}
	}
	if tag == "form" {
		switch name {
		case "inert", "novalidate", "name", "enctype", "accept-charset":
			return true
		}
	}
	return forwardedName.MatchString(name)
}

func (p *sugarParser) forwardAttrs(attrs []parsedAttr, cc *compiledSugarComponent, bindings *[]string) ([]parsedAttr, string, error) {
	if !cc.spec.ForwardAttrs {
		return attrs, "", nil
	}
	keep := attrs[:0]
	seen := map[string]bool{}
	var out strings.Builder
	for _, a := range attrs {
		name := strings.TrimPrefix(strings.TrimPrefix(a.rawName, ":"), "t:")
		if _, declared := cc.allowed[kebabToCamel(name)]; declared || cc.aliasMap[kebabToCamel(name)] != "" || !canForwardAttribute(cc.spec.Element, name) {
			keep = append(keep, a)
			continue
		}
		if msg, forbidden := cc.spec.Forbidden[name]; forbidden {
			return nil, "", p.lineErr(a.line, "%s 属性 %s 已禁用：%s", cc.spec.Tag, name, msg)
		}
		if strings.HasPrefix(name, "data-hx-") || strings.HasPrefix(name, "data-on:") {
			return nil, "", p.lineErr(a.line, "不允许透传 %s", name)
		}
		if !a.hasValue && name != a.rawName {
			return nil, "", p.lineErr(a.line, "属性 %s 缺少值", name)
		}
		if seen[name] {
			return nil, "", p.lineErr(a.line, "重复透传属性 %s", name)
		}
		seen[name] = true
		if strings.Contains(a.rawValue, "{{") {
			return nil, "", p.lineErr(a.line, "透传属性 %s 的动态值应使用 : 绑定", name)
		}
		// yield content 可以读取块参数，先绑定调用处的值，防止同名参数遮蔽。
		if strings.HasPrefix(a.rawName, ":") {
			if strings.TrimSpace(a.rawValue) == "" {
				return nil, "", p.lineErr(a.line, "透传属性 %s 缺少表达式", name)
			}
			local := fmt.Sprintf("__attr%d", len(*bindings))
			*bindings = append(*bindings, "{{if "+local+" := ("+a.rawValue+"); true}}")
			a.rawValue = local
		}
		if name == "inert" || name == "novalidate" || name == "formnovalidate" || htmlBoolAttrs[name] {
			if strings.HasPrefix(a.rawName, ":") && strings.TrimSpace(a.rawValue) != "" {
				fmt.Fprintf(&out, "{{if (%s)}} %s{{end}}", a.rawValue, name)
			} else if name == a.rawName && (!a.hasValue || a.rawValue == "true" || a.rawValue == name || a.rawValue == "") {
				out.WriteString(" " + name)
			} else if name != a.rawName || a.rawValue != "false" {
				return nil, "", p.lineErr(a.line, "%s 需要布尔值", name)
			}
			continue
		}
		out.WriteString(" " + name)
		if !a.hasValue {
			continue
		}
		switch {
		case htmlSafeURLAttrs[name]:
			if strings.HasPrefix(a.rawName, "t:") {
				return nil, "", p.lineErr(a.line, "URL 属性 %s 不支持取词", name)
			}
			expr := a.rawValue
			if name == a.rawName {
				expr = fmt.Sprintf("%q", html.UnescapeString(expr))
			}
			fmt.Fprintf(&out, `="{{ safeURL((%s)) }}"`, expr)
		case strings.HasPrefix(a.rawName, ":"):
			fmt.Fprintf(&out, `="{{ (%s) }}"`, a.rawValue)
		case strings.HasPrefix(a.rawName, "t:"):
			k, f, err := splitTranslationSpec(a.rawValue)
			if err != nil {
				return nil, "", p.lineErr(a.line, "%v", err)
			}
			fmt.Fprintf(&out, `="{{ t(%q,%q) }}"`, k, f)
		default:
			fmt.Fprintf(&out, `="{{ %q }}"`, html.UnescapeString(a.rawValue))
		}
	}
	return keep, out.String(), nil
}
