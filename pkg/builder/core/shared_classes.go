package core

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
)

// 共享类（PERF-016）：同族规则的选择器列表会随实例数线性增长，
// 换成「内容寻址的共享类」后选择器文本变成常量，节点根上多挂一个类。
//
// 只折叠「已经合并好的选择器列表」：这些成员本来就共用同一份声明、同一个位置，
// 把列表换成单个共享类不改变任何一条声明的先后与特异性（都是一个类）。
// 多作用域选择器（嵌套组件）、单个选择器、at-rule 外壳一律跳过。
//
// 折叠键必须带「成员集合」：同一份声明在不同断点下覆盖的成员可能不同
// （基础规则覆盖 4 个节点、手机断点只覆盖其中 2 个）。若只按 后缀+声明 折叠，
// 窄断点那 2 个节点会把类共享给另外 2 个节点，让它们在窄端命中本不该命中的声明。

type styleRuleSpan struct {
	selStart int
	selEnd   int
	body     string
}

// ShareScopeRuleLists 折叠同族规则列表，并把共享类补进对应节点的 class 属性。
// 返回新的 CSS、新的 HTML，以及 节点 id → 共享类 的映射（供调用方断言/测试）。
func ShareScopeRuleLists(css, html string) (string, string, map[string][]string) {
	spans := scanStyleRuleSpans(css)
	if len(spans) == 0 {
		return css, html, nil
	}
	// 共享类挂在节点根上，选择器里的作用域就退化成「任意后代」。同一后缀若出现在
	// 祖先与后代两个节点上，两者的规则会互相命中对方子树，折叠又会打乱它们原本
	// 由文档顺序决定的先后，级联结果就变了。因此同后缀的节点必须互不为祖先。
	parents, ok := nodeParents(html)
	if !ok {
		return css, html, nil
	}
	suffixIDs := map[string][]string{}
	for _, sp := range spans {
		sel := strings.TrimSpace(css[sp.selStart:sp.selEnd])
		suffix, ids, foldedOK := singleScopeSuffix(splitSelectorTopLevel(sel))
		if !foldedOK {
			continue
		}
		suffixIDs[suffix] = appendUnique(suffixIDs[suffix], ids...)
	}
	antichain := map[string]bool{}
	for suffix, ids := range suffixIDs {
		// 选择器只命中节点根自身（后缀为空、子代或复合/伪类）时，类挂到根上不会
		// 命中别人的子树；只有「后代」后缀才会顺着祖先链漏进嵌套节点。
		antichain[suffix] = !descendantSuffix(suffix) || isAntichain(parents, ids)
	}

	// 同一节点组完全共用的同一条规则（后缀与声明一致、成员集合相同）聚合为单个
	// sky-s-* 共享类；成员按排序后的集合定键，选择器书写顺序不同也复用同一个类。
	type family struct {
		suffix string
		ids    []string
	}
	families := map[string]*family{}
	spanFamily := make([]string, len(spans))
	order := make([]string, 0, len(spans))
	for i, sp := range spans {
		sel := strings.TrimSpace(css[sp.selStart:sp.selEnd])
		parts := splitSelectorTopLevel(sel)
		if len(parts) < 2 {
			continue
		}
		suffix, ids, ok := singleScopeSuffix(parts)
		if !ok || !antichain[suffix] {
			continue
		}
		sorted := append([]string(nil), ids...)
		sort.Strings(sorted)
		key := suffix + "\x00" + sp.body + "\x00" + strings.Join(sorted, ",")
		spanFamily[i] = key
		if _, seen := families[key]; !seen {
			families[key] = &family{suffix: suffix}
			order = append(order, key)
		}
		families[key].ids = appendUnique(families[key].ids, sorted...)
	}

	names := map[string]string{}
	used := map[string]string{}
	for _, key := range order {
		if len(families[key].ids) < 2 {
			continue
		}
		names[key] = sharedClassName(key, used)
	}
	if len(names) == 0 {
		return css, html, nil
	}

	var out strings.Builder
	out.Grow(len(css))
	last := 0
	idClasses := map[string][]string{}
	for i, sp := range spans {
		key := spanFamily[i]
		name, ok := names[key]
		if !ok {
			continue
		}
		raw := css[sp.selStart:sp.selEnd]
		// 选择器区间两端的空白属于排版（换行、缩进），换掉选择器后照原样保留。
		trimmed := strings.TrimLeft(raw, " \t\r\n")
		lead := raw[:len(raw)-len(trimmed)]
		ws := trimmed[len(strings.TrimRight(trimmed, " \t\r\n")):]
		out.WriteString(css[last:sp.selStart])
		out.WriteString(lead + "." + name + families[key].suffix + ws)
		last = sp.selEnd
		for _, id := range families[key].ids {
			idClasses[id] = appendUnique(idClasses[id], name)
		}
	}
	out.WriteString(css[last:])
	if len(idClasses) == 0 {
		return css, html, nil
	}
	return out.String(), addSharedClasses(html, idClasses), idClasses
}

// scanStyleRuleSpans 扫描出所有「普通样式规则」的选择器区间与声明块原文。
// 只做括号深度跟踪，不重建 CSS；at-rule 内部继续往下扫（@media 里也有规则）。
func scanStyleRuleSpans(css string) []styleRuleSpan {
	var spans []styleRuleSpan
	stmtStart := 0
	for i := 0; i < len(css); i++ {
		switch css[i] {
		case '/':
			if i+1 < len(css) && css[i+1] == '*' {
				end := strings.Index(css[i+2:], "*/")
				if end < 0 {
					return spans
				}
				i += end + 3
			}
		case '"', '\'':
			i = skipCSSString(css, i) - 1
		case '{':
			prelude := strings.TrimSpace(css[stmtStart:i])
			close := matchBrace(css, i)
			if close < 0 {
				return spans
			}
			if prelude != "" && !strings.HasPrefix(prelude, "@") {
				spans = append(spans, styleRuleSpan{selStart: stmtStart, selEnd: i, body: css[i+1 : close]})
				i = close
				stmtStart = close + 1
				continue
			}
			// at-rule 外壳不折叠，但里面还有规则：语句边界重新从这里开始。
			stmtStart = i + 1
		case '}', ';':
			stmtStart = i + 1
		}
	}
	return spans
}

func skipCSSString(s string, i int) int {
	quote := s[i]
	for j := i + 1; j < len(s); j++ {
		if s[j] == '\\' {
			j++
			continue
		}
		if s[j] == quote {
			return j + 1
		}
	}
	return len(s)
}

func matchBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			i = skipCSSString(s, i) - 1
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// splitSelectorTopLevel 按顶层逗号切分选择器列表（忽略括号、方括号与字符串内的逗号）。
func splitSelectorTopLevel(sel string) []string {
	var parts []string
	start := 0
	depth := 0
	for i := 0; i < len(sel); i++ {
		switch sel[i] {
		case '"', '\'':
			i = skipCSSString(sel, i) - 1
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, sel[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, sel[start:])
}

// singleScopeSuffix 判断一组选择器是否「只差节点作用域」：
// 每个都必须以 .sky-c-<id> 开头、整体只出现一次作用域，且剩余后缀完全一致。
func singleScopeSuffix(parts []string) (suffix string, ids []string, ok bool) {
	for i, raw := range parts {
		sel := strings.TrimSpace(raw)
		if !strings.HasPrefix(sel, nodeScopeClass) {
			return "", nil, false
		}
		if strings.Count(sel, nodeScopeClass) != 1 {
			return "", nil, false
		}
		rest := sel[len(nodeScopeClass):]
		end := 0
		for end < len(rest) && isCSSIdentByte(rest[end]) {
			end++
		}
		if end == 0 {
			return "", nil, false
		}
		cur := rest[end:]
		if i == 0 {
			suffix = cur
		} else if cur != suffix {
			return "", nil, false
		}
		ids = append(ids, rest[:end])
	}
	if len(ids) < 2 {
		return "", nil, false
	}
	return suffix, ids, true
}

// sharedClassName 用内容哈希定名，保证同一输入每次构建得到同一个类名。
func sharedClassName(key string, used map[string]string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	sum := h.Sum64()
	for n := 0; ; n++ {
		name := fmt.Sprintf("sky-s-%06x", (sum+uint64(n)*0x9e3779b97f4a7c15)&0xffffff)
		if prev, seen := used[name]; !seen || prev == key {
			used[name] = key
			return name
		}
	}
}

// addSharedClasses 把共享类补进对应节点的 class 属性。节点根元素的类名以
// sky-c-<id> 开头，按完整 token 边界匹配，避免 id 前缀相同的节点互相污染。
func addSharedClasses(html string, idClasses map[string][]string) string {
	var out strings.Builder
	out.Grow(len(html) + len(idClasses)*16)
	last := 0
	for i := 0; i < len(html); i++ {
		if !strings.HasPrefix(html[i:], "class=\"") {
			continue
		}
		start := i + len("class=\"")
		end := strings.IndexByte(html[start:], '"')
		if end < 0 {
			break
		}
		value := html[start : start+end]
		// HTML 里的类名没有前导点，token 边界才和 CSS 作用域同形。
		token := strings.TrimPrefix(nodeScopeClass, ".")
		if !strings.HasPrefix(value, token) {
			i = start + end
			continue
		}
		idEnd := strings.IndexAny(value[len(token):], " ")
		if idEnd < 0 {
			idEnd = len(value) - len(token)
		}
		id := value[len(token) : len(token)+idEnd]
		classes, ok := idClasses[id]
		if !ok {
			i = start + end
			continue
		}
		out.WriteString(html[last : start+end])
		for _, c := range classes {
			out.WriteString(" " + c)
		}
		last = start + end
		i = start + end
	}
	if last == 0 {
		return html
	}
	out.WriteString(html[last:])
	return out.String()
}

// nodeParents 从 HTML 里读出每个节点根元素（class 以 sky-c-<id> 开头）的父节点 id。
// 生成物是平衡的标记，栈扫描足够；结构异常时返回 false，调用方放弃折叠。
func nodeParents(html string) (map[string]string, bool) {
	parents := map[string]string{}
	var stack []string
	for i := 0; i < len(html); i++ {
		if html[i] != '<' {
			continue
		}
		if strings.HasPrefix(html[i:], "<!--") {
			end := strings.Index(html[i:], "-->")
			if end < 0 {
				return nil, false
			}
			i += end + 2
			continue
		}
		end := strings.IndexByte(html[i:], '>')
		if end < 0 {
			return nil, false
		}
		tag := html[i+1 : i+end]
		i += end
		if strings.HasPrefix(tag, "/") {
			if len(stack) == 0 {
				return nil, false
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if strings.HasPrefix(tag, "!") || strings.HasPrefix(tag, "?") {
			continue
		}
		selfClose := strings.HasSuffix(strings.TrimSpace(tag), "/")
		id := nodeIDFromTag(tag)
		if id != "" {
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			if _, seen := parents[id]; !seen {
				parents[id] = parent
			}
		}
		if selfClose || isVoidTag(tag) {
			continue
		}
		stack = append(stack, id)
	}
	if len(stack) != 0 {
		return nil, false
	}
	return parents, true
}

var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
	"img": true, "input": true, "link": true, "meta": true, "param": true, "source": true,
	"track": true, "wbr": true,
}

func isVoidTag(tag string) bool {
	name := strings.TrimSpace(tag)
	if idx := strings.IndexAny(name, " \t\r\n/"); idx >= 0 {
		name = name[:idx]
	}
	return voidTags[strings.ToLower(name)]
}

func nodeIDFromTag(tag string) string {
	token := strings.TrimPrefix(nodeScopeClass, ".")
	for {
		idx := strings.Index(tag, "class=\"")
		if idx < 0 {
			return ""
		}
		start := idx + len("class=\"")
		end := strings.IndexByte(tag[start:], '"')
		if end < 0 {
			return ""
		}
		value := tag[start : start+end]
		if strings.HasPrefix(value, token) {
			rest := value[len(token):]
			tail := strings.IndexAny(rest, " \t\r\n")
			if tail < 0 {
				tail = len(rest)
			}
			return rest[:tail]
		}
		tag = tag[start+end:]
	}
}

// descendantSuffix 判断后缀是否以「后代」组合器起头（此时规则会命中节点子树，
// 嵌套节点的同类规则就可能被祖先的那条抢先或覆盖）。
func descendantSuffix(suffix string) bool {
	trimmed := strings.TrimLeft(suffix, " \t\r\n")
	if len(trimmed) == len(suffix) {
		// 没有组合器：后缀空、复合选择器、伪类或子代，都只作用于节点根。
		return false
	}
	switch trimmed[0] {
	case '>', '+', '~':
		return false
	}
	return true
}

// isAntichain 判断这些节点里没有「祖先—后代」关系。
func isAntichain(parents map[string]string, ids []string) bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	for _, id := range ids {
		for p := parents[id]; p != ""; p = parents[p] {
			if set[p] {
				return false
			}
		}
	}
	return true
}

func appendUnique(dst []string, vals ...string) []string {
	for _, v := range vals {
		dup := false
		for _, d := range dst {
			if d == v {
				dup = true
				break
			}
		}
		if !dup {
			dst = append(dst, v)
		}
	}
	return dst
}
