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

// cascadeEmit 记录一条已产出规则的作用域与位置，供提前合并的安全判断使用。
// scopes 为空表示该规则不含节点作用域（全局规则）。
type cascadeEmit struct {
	pos    int
	scopes map[string]struct{}
}

// mergeScopeSiblings 合并「只差节点作用域」的同族规则。
//
// 同族规则通常被别的节点的子选择器隔开（n1 根、n1 子、n2 根、n2 子…），
// 逐条相邻匹配只能吃掉一半，PERF-016 因此长期报「残留可合并组」。
// 这里把后出现的同族规则并进首次出现的那条；提前合并只有在一种情况下会改变
// 层叠结果：被跨过的那段里存在「可能命中同一元素」的规则——即与它共享节点作用域
// 的规则，或一条作用域未知的全局规则。命中同一元素且属性、特异度都相同才谈得上
// 先后之争，而这两项判不准，因此一律不合并（宁可少合并，也不改动已发布页面）。
func mergeScopeSiblings(rules []string) []string {
	if len(rules) < 2 {
		return rules
	}
	type group struct {
		outPos int
		sel    []string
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
		scopes := selectorScopes(p.sel)
		g, seen := groups[key]
		if seen && g.outPos < len(out) && mergeSafe(emitted, g.outPos, scopes) {
			g.sel = append(g.sel, strings.TrimSpace(p.sel))
			continue
		}

		pos := len(out)
		out = append(out, raw)
		// 组只建一次：组里已经收进来的选择器绝不能因为后来的候选被挡掉而消失，
		// 否则那些节点会整条丢掉这次声明。
		if !seen {
			groups[key] = &group{outPos: pos, sel: []string{strings.TrimSpace(p.sel)}}
			order = append(order, key)
		}
		emitted = append(emitted, cascadeEmit{pos: pos, scopes: scopes})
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

// mergeSafe 判断把候选规则提前并进 outPos 处的组是否不改变层叠。
func mergeSafe(emitted []cascadeEmit, outPos int, scopes map[string]struct{}) bool {
	for _, e := range emitted {
		if e.pos <= outPos {
			continue
		}
		// 无作用域规则（@global）不共享节点作用域，不再阻断作用域规则合并；
		// 它们仍在原位置输出，仅允许同族作用域规则绕过其位置合并到首次出现处。
		if len(e.scopes) == 0 {
			continue
		}
		if scopesOverlap(e.scopes, scopes) {
			return false
		}
	}
	return true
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

// scopesOverlap 判断两条规则是否可能命中同一个元素：共享同一节点作用域。
// 节点作用域类唯一，不同节点永远命中不同元素。
func scopesOverlap(a, b map[string]struct{}) bool {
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
