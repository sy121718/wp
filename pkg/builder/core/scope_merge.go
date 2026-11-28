package core

import "strings"

const nodeScopeClass = ".sky-c-"

const wrappedRuleOpen = " {\n  "

const wrappedRuleClose = "\n}"

type ruleParts struct {
	head string
	sel  string
	body string
	tail string
}

func normalizeNodeScope(sel string) string {
	if !strings.Contains(sel, nodeScopeClass) {
		return sel
	}
	var sb strings.Builder
	rest := sel
	for {
		i := strings.Index(rest, nodeScopeClass)
		if i < 0 {
			sb.WriteString(rest)
			return sb.String()
		}
		sb.WriteString(rest[:i])
		sb.WriteString(nodeScopeClass + "#")
		rest = rest[i+len(nodeScopeClass):]
		for len(rest) > 0 && isCSSIdentByte(rest[0]) {
			rest = rest[1:]
		}
	}
}

func isCSSIdentByte(b byte) bool {
	return b == '-' || b == '_' ||
		(b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func splitRule(rule string) (sel, body string, ok bool) {
	if !strings.HasSuffix(rule, "}") {
		return "", "", false
	}
	i := strings.Index(rule, " {\n")
	if i <= 0 {
		return "", "", false
	}
	return rule[:i], rule[i+len(" {\n") : len(rule)-1], true
}

func splitRuleParts(raw string) (ruleParts, bool) {
	if strings.HasPrefix(raw, "@media ") || strings.HasPrefix(raw, "@container ") {
		i := strings.Index(raw, wrappedRuleOpen)
		if i <= 0 || !strings.HasSuffix(raw, wrappedRuleClose) {
			return ruleParts{}, false
		}
		inner := raw[i+len(wrappedRuleOpen) : len(raw)-len(wrappedRuleClose)]
		sel, body, ok := splitRule(inner)
		if !ok {
			return ruleParts{}, false
		}
		return ruleParts{head: raw[:i], sel: sel, body: body, tail: wrappedRuleClose}, true
	}

	if strings.HasPrefix(raw, "@") {
		return ruleParts{}, false
	}
	sel, body, ok := splitRule(raw)
	if !ok {
		return ruleParts{}, false
	}
	return ruleParts{sel: sel, body: body}, true
}

// spec 是选择器的特异度（a=id, b=类/属性/伪类, c=元素/伪元素）。
type spec struct{ a, b, c int }

// cascadeEmit 记录一条已产出规则的层叠事实，供提前合并的安全判断使用。
type cascadeEmit struct {
	pos    int
	scopes map[string]struct{}
	sel    string
	spec   spec
	props  map[string]struct{}
}

// mergeScopeSiblings 合并「只差节点作用域」的同族规则。
//
// 同族规则通常被别的节点的子选择器隔开（n1 根、n1 子、n2 根、n2 子…），
// 逐条相邻匹配只能吃掉一半，PERF-016 因此长期报「残留可合并组」。
// 这里把后出现的同族规则并进首次出现的那条；提前合并只有在一种情况下会改变
// 层叠结果：被跨过的那段里存在「特异度相同且声明属性有交集」的规则。
// 特异度不同时两条规则的胜负与先后无关，属性不相交时又互不覆盖，因此该判据
// 就是提前合并的安全边界（宁可少合并，也不改动已发布页面的层叠）。
func mergeScopeSiblings(rules []string) []string {
	if len(rules) < 2 {
		return rules
	}
	type group struct {
		outPos int
		sel    []string
		spec   spec
		props  map[string]struct{}
	}
	groups := map[string]*group{}
	var order []string
	var emitted []cascadeEmit

	out := make([]string, 0, len(rules))
	for _, raw := range rules {
		p, ok := splitRuleParts(raw)
		if !ok || strings.Contains(p.sel, "\n") {
			out = append(out, raw)
			continue
		}
		norm := normalizeNodeScope(p.sel)
		key := p.head + "\x00" + norm + "\x00" + p.body + "\x00" + p.tail
		if g, seen := groups[key]; seen && g.outPos < len(out) {
			hoistedSpec := selectorSpec(p.sel)
			hoistedProps := selectorProps(p.body)
			safe := true
			hoistedScopes := selectorScopes(p.sel)
			for _, e := range emitted {
				if e.pos <= g.outPos || !scopesOverlap(e.scopes, hoistedScopes) {
					continue
				}
				if e.spec != hoistedSpec || !propsIntersect(e.props, hoistedProps) {
					continue
				}
				safe = false
				break
			}
			if safe {
				g.sel = append(g.sel, strings.TrimSpace(p.sel))
				emitted = append(emitted, cascadeEmit{pos: g.outPos, scopes: hoistedScopes, sel: p.sel, spec: hoistedSpec, props: hoistedProps})
				continue
			}
		}

		pos := len(out)
		out = append(out, raw)
		sp := selectorSpec(p.sel)
		props := selectorProps(p.body)
		groups[key] = &group{outPos: pos, sel: []string{strings.TrimSpace(p.sel)}, spec: sp, props: props}
		order = append(order, key)
		emitted = append(emitted, cascadeEmit{pos: pos, scopes: selectorScopes(p.sel), sel: p.sel, spec: sp, props: props})
	}

	for _, key := range order {
		g := groups[key]
		if len(g.sel) < 2 {
			continue
		}
		p, ok := splitRuleParts(out[g.outPos])
		if !ok {
			continue
		}
		merged := strings.Join(g.sel, ", ") + " {\n" + p.body + "}"
		if p.head != "" {
			merged = p.head + wrappedRuleOpen + merged + p.tail
		}
		out[g.outPos] = merged
	}
	return out
}

// selectorScopes 取出选择器中的节点作用域集合；空集表示全局规则。
func selectorScopes(sel string) map[string]struct{} {
	names := nodeScopes(sel)
	if len(names) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(names))
	for _, n := range names {
		out[n] = struct{}{}
	}
	return out
}

// scopesOverlap 判断两条规则是否可能命中同一个元素：共享同一节点作用域，
// 或其中一条是全局规则（不含节点作用域）。不同节点的作用域命中不同元素。
func scopesOverlap(a, b map[string]struct{}) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	for k := range a {
		if _, ok := b[k]; ok {
			return true
		}
	}
	return false
}

// selectorSpec 估算选择器特异度。伪元素按类计入 b（保守：宁可判成同特异度）。
func selectorSpec(sel string) spec {
	var s spec
	for i := 0; i < len(sel); i++ {
		switch sel[i] {
		case '#':
			s.a++
			i = skipIdent(sel, i+1) - 1
		case '.', '[', ':':
			s.b++
			i = skipSelectorToken(sel, i+1) - 1
		case '*', ' ', '>', '+', '~', ',':
		default:
			if isCSSIdentByte(sel[i]) {
				s.c++
				i = skipIdent(sel, i) - 1
			}
		}
	}
	return s
}

func skipIdent(s string, i int) int {
	for i < len(s) && isCSSIdentByte(s[i]) {
		i++
	}
	return i
}

func skipSelectorToken(s string, i int) int {
	if i <= len(s) && i > 0 && s[i-1] == ':' && i < len(s) && s[i] == ':' {
		i++
	}
	if i < len(s) && s[i] == '[' {
		for i < len(s) && s[i] != ']' {
			i++
		}
		return i + 1
	}
	end := skipIdent(s, i)
	if end < len(s) && s[end] == '(' {
		depth := 0
		for end < len(s) {
			if s[end] == '(' {
				depth++
			} else if s[end] == ')' {
				depth--
				if depth == 0 {
					return end + 1
				}
			}
			end++
		}
	}
	return end
}

// selectorProps 取出声明块里的属性名集合。
func selectorProps(body string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, decl := range strings.Split(body, ";") {
		i := strings.IndexByte(decl, ':')
		if i <= 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(decl[:i]))
		if name == "" || strings.ContainsAny(name, "{}") {
			continue
		}
		out[name] = struct{}{}
	}
	return out
}

func propsIntersect(a, b map[string]struct{}) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	for k := range a {
		if _, ok := b[k]; ok {
			return true
		}
	}
	return false
}

// nodeScopes 取出选择器里所有 .sky-c-<id> 作用域类。
func nodeScopes(sel string) []string {
	var out []string
	rest := sel
	for {
		i := strings.Index(rest, nodeScopeClass)
		if i < 0 {
			return out
		}
		rest = rest[i+len(nodeScopeClass):]
		end := 0
		for end < len(rest) && isCSSIdentByte(rest[end]) {
			end++
		}
		if end == 0 {
			continue
		}
		out = append(out, nodeScopeClass+rest[:end])
		rest = rest[end:]
	}
}
