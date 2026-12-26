package engine

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

// expandSwitch 将同一表达式的字符串分支编译为带局部变量的 Jet 条件，未选分支不求值。
// 每段控制标签的换行放进动作内部，既保留源码行号，也不向行内文案注入额外空白。
func (p *sugarParser) expandSwitch(start, openEnd, limit int, selector parsedAttr, selfClosing bool, optCtx *parentOptionCtx) (string, int, error) {
	if selfClosing || strings.TrimSpace(selector.rawValue) == "" || strings.Contains(selector.rawValue, "{{") {
		return "", 0, p.lineErr(selector.line, "x-switch 需要非空表达式和闭合的 template")
	}
	local := "__jetSwitch" + strconv.Itoa(start)
	for strings.Contains(p.src, local) {
		local += "_"
	}
	seen := make(map[string]int)
	hasDefault := false
	var out strings.Builder
	for prev, i := start, openEnd; i < limit; {
		if isHTMLSpace(p.src[i]) {
			i++
			continue
		}
		// 分支之间仅允许空白与注释。
		if strings.HasPrefix(p.src[i:], "{*") || strings.HasPrefix(p.src[i:], "<!--") {
			left, right := "{*", "*}"
			if p.src[i] == '<' {
				left, right = "<!--", "-->"
			}
			i += len(left)
			n := strings.Index(p.src[i:limit], right)
			if n < 0 {
				return "", 0, p.syntaxErr(i-len(left), "x-switch 内注释未闭合")
			}
			i += n + len(right)
			continue
		}
		if tag, end, ok := scanCloseTag(p.src, i, limit); ok && strings.EqualFold(tag, "template") {
			if len(seen) == 0 {
				return "", 0, p.lineErr(selector.line, "x-switch 至少需要一个 x-case")
			}
			out.WriteString(alignJetActionNewlines("{{end}}", strings.Count(p.src[prev:end], "\n")))
			return out.String(), end, nil
		}
		tag, attrs, self, bodyStart, ok, err := p.scanOpenTag(i, limit)
		if err != nil {
			return "", 0, err
		}
		lower := strings.ToLower(tag)
		if !ok || lower == "script" || lower == "style" || strings.HasPrefix(lower, "x-") || (self && lower == "template") {
			return "", 0, p.syntaxErr(i, "x-switch 只允许带 x-case 或 x-default 的原生元素或完整 template")
		}
		branch := -1
		var translation *parsedAttr
		for k, attr := range attrs {
			if attr.rawName == "x-case" || attr.rawName == "x-default" {
				if branch != -1 {
					return "", 0, p.lineErr(attr.line, "x-switch 分支只能声明一个 x-case 或 x-default")
				}
				branch = k
			} else if lower == "template" {
				if attr.rawName != "t" || translation != nil || strings.TrimSpace(attr.rawValue) == "" {
					return "", 0, p.lineErr(attr.line, "x-switch 的 template 分支只允许额外声明一个非空 t 属性")
				}
				translation = &attrs[k]
			}
		}
		if branch == -1 {
			return "", 0, p.syntaxErr(i, "x-switch 分支需要 x-case 或 x-default")
		}
		a := attrs[branch]
		if hasDefault {
			return "", 0, p.lineErr(a.line, "x-default 必须唯一并位于最后，不能再声明 %s", a.rawName)
		}
		var action string
		switch a.rawName {
		case "x-case":
			value := html.UnescapeString(a.rawValue)
			if a.quote == 0 || strings.TrimSpace(value) == "" || strings.Contains(value, "{{") {
				return "", 0, p.lineErr(a.line, "x-case 需要带引号的非空静态字符串")
			}
			if line, dup := seen[value]; dup {
				return "", 0, p.lineErr(a.line, "重复 x-case %q，首次在第 %d 行", value, line)
			}
			if len(seen) == 0 {
				action = fmt.Sprintf("{{if %s := (%s); %s == %q}}", local, selector.rawValue, local, value)
			} else {
				action = fmt.Sprintf("{{else if %s == %q}}", local, value)
			}
			seen[value] = a.line
		case "x-default":
			if a.hasValue || len(seen) == 0 {
				return "", 0, p.lineErr(a.line, "x-default 是不带值的指令，必须放在 x-case 之后")
			}
			hasDefault = true
			action = "{{else}}"
		}
		bodyEnd, end := bodyStart, bodyStart
		if !self && !htmlVoidElements[lower] {
			var found bool
			bodyEnd, end, found = p.findMatchingElementEnd(bodyStart, limit, lower)
			if !found {
				return "", 0, p.lineErr(a.line, "%s 缺少 </%s>", a.rawName, tag)
			}
		}
		var body string
		switch {
		case lower != "template":
			bodyStart, bodyEnd = i, end
			body, err = p.transformElements(i, end, "", optCtx, branch)
		case translation != nil:
			raw := p.src[bodyStart:bodyEnd]
			expr, e := bodyTranslation(strings.TrimSpace(translation.rawValue), raw)
			if e != nil {
				return "", 0, p.lineErr(translation.line, "x-switch 分支取词 %v", e)
			}
			body = alignJetActionNewlines("{{ "+expr+" }}", strings.Count(raw, "\n"))
		default:
			body, err = p.transformRange(bodyStart, bodyEnd, tag, optCtx)
		}
		if err != nil {
			return "", 0, err
		}
		out.WriteString(alignJetActionNewlines(action, strings.Count(p.src[prev:bodyStart], "\n")))
		out.WriteString(body)
		prev, i = bodyEnd, end
	}
	return "", 0, p.lineErr(selector.line, "x-switch 缺少 </template>")
}
