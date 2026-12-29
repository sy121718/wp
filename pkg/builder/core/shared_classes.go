package core

import (
	"fmt"
	"hash/fnv"
	"io"
	"slices"
	"strings"

	xhtml "golang.org/x/net/html"
)

// 每条规则只替换选择器里的节点作用域。后缀、声明和外层断点仍归原规则，
// 同一成员集合无论命中多少条规则，都只需往每个节点根上补一次类。
type styleRuleSpan struct {
	selStart int
	selEnd   int
	suffix   string
	ids      []string
}

// ShareScopeRuleLists 折叠同族规则列表，并把共享类补进对应节点的 class 属性。
// 返回新的 CSS、新的 HTML，以及 节点 id → 共享类 的映射（供调用方断言/测试）。
func ShareScopeRuleLists(css, html string) (string, string, map[string][]string) {
	spans := scanStyleRuleSpans(css)
	if len(spans) == 0 {
		return css, html, nil
	}
	parents, slots, ok := nodeParents(html)
	if !ok {
		return css, html, nil
	}
	// 同一后代后缀即使分散在多条规则中，也需要一起检查祖先关系。
	// 先按后缀确认安全，再按成员集合复用类，不能用根规则替后代规则放行。
	descendants := map[string]map[string]bool{}
	for _, sp := range spans {
		if !descendantSuffix(sp.suffix) {
			continue
		}
		set := descendants[sp.suffix]
		if set == nil {
			set = make(map[string]bool, len(sp.ids))
			descendants[sp.suffix] = set
		}
		for _, id := range sp.ids {
			set[id] = true
		}
	}
	blockedSuffix := map[string]bool{}
	for suffix, ids := range descendants {
		blockedSuffix[suffix] = !isAntichain(parents, ids)
	}

	names := map[string]string{}
	used := map[string]string{}
	reserveSharedNames(css, used)
	reserveSharedNames(html, used)
	idClasses := map[string][]string{}
	var out strings.Builder
	last := 0
	for _, sp := range spans {
		if blockedSuffix[sp.suffix] {
			continue
		}
		slices.Sort(sp.ids)
		ids := slices.Compact(sp.ids)
		if len(ids) < 2 {
			continue
		}
		// 节点 ID 仅允许 ASCII 标识符字符，不含分隔符。完整键判等，短哈希只用于显示名。
		key := strings.Join(ids, ",")
		name, seen := names[key]
		if !seen {
			if !allScopeRootsPresent(parents, ids) {
				continue
			}
			name = sharedClassName(key, used)
			names[key] = name
			for _, id := range ids {
				idClasses[id] = append(idClasses[id], name)
			}
		}
		out.WriteString(css[last:sp.selStart])
		out.WriteByte('.')
		out.WriteString(name)
		out.WriteString(sp.suffix)
		last = sp.selEnd
	}
	if last == 0 {
		return css, html, nil
	}
	out.WriteString(css[last:])
	return out.String(), addSharedClasses(html, slots, idClasses), idClasses
}

func allScopeRootsPresent(parents map[string]string, ids []string) bool {
	for _, id := range ids {
		if _, found := parents[id]; !found {
			return false
		}
	}
	return true
}

// scanStyleRuleSpans 只记录候选选择器区间，保留两侧空白。每个列表只解析一次。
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
			prelude := strings.TrimLeft(css[stmtStart:i], " \t\r\n\f")
			if prelude != "" && !strings.HasPrefix(prelude, "@") {
				close := matchBrace(css, i)
				if close < 0 {
					return spans
				}
				if strings.HasPrefix(prelude, nodeScopeClass) && strings.Contains(prelude, ",") && !strings.Contains(prelude, "/*") && !strings.Contains(prelude, "\\") {
					start := i - len(prelude)
					sel := strings.TrimRight(prelude, " \t\r\n\f")
					if suffix, ids, ok := singleScopeSuffix(splitSelectorTopLevel(sel)); ok {
						spans = append(spans, styleRuleSpan{selStart: start, selEnd: start + len(sel), suffix: suffix, ids: ids})
					}
				}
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
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				end := strings.Index(s[i+2:], "*/")
				if end < 0 {
					return -1
				}
				i += end + 3
			}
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
	if len(parts) < 2 {
		return "", nil, false
	}
	ids = make([]string, 0, len(parts))
	for i, raw := range parts {
		sel := strings.Trim(raw, " \t\r\n\f")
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
		if end == 0 || (end < len(rest) && rest[end] >= 0x80) {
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
	return suffix, ids, true
}

const sharedPrefix = "sky-s-"

// 一次预留原始 HTML 和 CSS 中已有的六位短名，避免新类与现有选择器或其它元素串用。
func reserveSharedNames(raw string, used map[string]string) {
	for {
		i := strings.Index(raw, sharedPrefix)
		if i < 0 || len(raw)-i < len(sharedPrefix)+6 {
			return
		}
		used[raw[i:i+len(sharedPrefix)+6]] = ""
		raw = raw[i+len(sharedPrefix):]
	}
}

// sharedClassName 用内容哈希定名，保证同一输入每次构建得到同一个类名。
func sharedClassName(key string, used map[string]string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	sum := h.Sum64()
	for n := 0; ; n++ {
		name := fmt.Sprintf(sharedPrefix+"%06x", (sum+uint64(n)*0x9e3779b97f4a7c15)&0xffffff)
		if prev, seen := used[name]; !seen || prev == key {
			used[name] = key
			return name
		}
	}
}

// 祖先判断和补类共用同一批位置。节点类可位于 class 中任意位置，
// 同一节点在集合中也可能渲染多次。
type nodeClassSlot struct {
	id  string
	end int
}

func addSharedClasses(html string, slots []nodeClassSlot, idClasses map[string][]string) string {
	var out strings.Builder
	out.Grow(len(html) + len(idClasses)*16)
	last := 0
	for _, slot := range slots {
		classes := idClasses[slot.id]
		if len(classes) == 0 {
			continue
		}
		out.WriteString(html[last:slot.end])
		for _, c := range classes {
			out.WriteByte(' ')
			out.WriteString(c)
		}
		last = slot.end
	}
	out.WriteString(html[last:])
	return out.String()
}

// 只读取起始标签内带引号的 class，跳过其它属性里的文本和相似属性名。
// 直接记录原文引号位置，补类时不重新序列化模板产物。
func nodeClassInTag(tag string) (string, int) {
	const space = " \t\r\n\f"
	prefix := strings.TrimPrefix(nodeScopeClass, ".")
	if !strings.Contains(tag, prefix) {
		return "", 0
	}
	for i := 0; i < len(tag); i++ {
		if tag[i] != '"' && tag[i] != '\'' {
			continue
		}
		end := strings.IndexByte(tag[i+1:], tag[i])
		if end < 0 {
			break
		}
		end += i + 1
		attr := strings.TrimRight(tag[:i], space)
		if strings.HasSuffix(attr, "=") {
			key := strings.TrimRight(attr[:len(attr)-1], space)
			if strings.EqualFold(key[strings.LastIndexAny(key, space)+1:], "class") {
				for name := range strings.FieldsSeq(tag[i+1 : end]) {
					if id, ok := strings.CutPrefix(name, prefix); ok && id != "" {
						return id, end
					}
				}
				break
			}
		}
		i = end
	}
	return "", 0
}

// 标签之外的文本、脚本、注释不参与识别。普通包裹元素继承最近的节点祖先。
func nodeParents(html string) (map[string]string, []nodeClassSlot, bool) {
	parents := map[string]string{}
	var slots []nodeClassSlot
	var stack []string
	tokens := xhtml.NewTokenizer(strings.NewReader(html))
	offset := 0
	for {
		kind := tokens.Next()
		start := offset
		offset += len(tokens.Raw())
		switch kind {
		case xhtml.ErrorToken:
			return parents, slots, tokens.Err() == io.EOF && len(stack) == 0
		case xhtml.EndTagToken:
			if len(stack) == 0 {
				return nil, nil, false
			}
			stack = stack[:len(stack)-1]
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			if id, end := nodeClassInTag(html[start:offset]); id != "" {
				slots = append(slots, nodeClassSlot{id, start + end})
				if previous, seen := parents[id]; seen && previous != parent {
					return nil, nil, false
				}
				parents[id] = parent
				parent = id
			}
			name, _ := tokens.TagName()
			if kind != xhtml.SelfClosingTagToken && !voidTags[string(name)] {
				stack = append(stack, parent)
			}
		}
	}
}

var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
	"img": true, "input": true, "link": true, "meta": true, "param": true, "source": true,
	"track": true, "wbr": true,
}

// descendantSuffix 判断后缀是否以「后代」组合器起头（此时规则会命中节点子树，
// 嵌套节点的同类规则就可能被祖先的那条抢先或覆盖）。
func descendantSuffix(suffix string) bool {
	trimmed := strings.TrimLeft(suffix, " \t\r\n\f")
	if trimmed == "" || len(trimmed) == len(suffix) {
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
func isAntichain(parents map[string]string, ids map[string]bool) bool {
	visited := map[string]bool{}
	for id := range ids {
		for p := parents[id]; p != "" && !visited[p]; p = parents[p] {
			if ids[p] {
				return false
			}
			visited[p] = true
		}
	}
	return true
}
