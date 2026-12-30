package engine

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// 只保留静态标签的位置和结构。用空格遮蔽 Jet 表达式，避免把属性内的 >、
// 字符串中的标签和注释当成节点。不能使用会自行修复错误嵌套的 DOM 树。
type htmlTag struct {
	pos, end                           Pos
	line                               int
	name                               string
	close, void, interactive, tabIndex bool
}

func staticTags(source string) []htmlTag {
	b := []byte(source)
	for i := 0; i < len(b); {
		j := strings.IndexByte(source[i:], '{')
		if j < 0 {
			break
		}
		i += j
		end := i + 1
		switch {
		case strings.HasPrefix(source[i:], "{{"):
			end = skipJetAction(source, i)
		case strings.HasPrefix(source[i:], "{*"):
			if n := strings.Index(source[i+2:], "*}"); n >= 0 {
				end = i + 4 + n
			}
		default:
			i++
			continue
		}
		for ; i < end; i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	z := html.NewTokenizer(bytes.NewReader(b))
	var tags []htmlTag
	pos, line := 0, 1
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := z.Raw()
		start, ln := pos, line
		pos += len(raw)
		line += bytes.Count(raw, []byte{'\n'})
		if kind == html.TextToken {
			// 在受限容器内，文本会被浏览器移出表格等结构。动态值没有静态内容。
			if val := bytes.TrimLeft(raw, " \t\n\r\f"); len(val) > 0 {
				off := len(raw) - len(val)
				tags = append(tags, htmlTag{pos: Pos(start + off), line: ln + bytes.Count(raw[:off], []byte{'\n'}), name: "#text", void: true})
			}
			continue
		}
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		name, more := z.TagName()
		tag := htmlTag{pos: Pos(start), end: Pos(pos), line: ln, name: string(name), close: kind == html.EndTagToken}
		tag.void = htmlVoidElements[tag.name] || kind == html.SelfClosingTagToken
		switch tag.name {
		case "input", "button", "select", "textarea", "details", "iframe", "embed", "label":
			tag.interactive = true
		}
		for more {
			key, value, next := z.TagAttr()
			more = next
			switch string(key) {
			case "href":
				tag.interactive = tag.interactive || tag.name == "a"
			case "tabindex":
				tag.tabIndex = true
			case "controls":
				tag.interactive = tag.interactive || tag.name == "audio" || tag.name == "video"
			case "type":
				if tag.name == "input" && strings.EqualFold(string(value), "hidden") {
					tag.interactive = false
				}
			}
		}
		tags = append(tags, tag)
	}
	return trimParsed(tags)
}

// 独立片段的外部宿主未知，只检查已知关系。template 的内容属于独立片段。
func invalidParent(stack []string, tag htmlTag) string {
	if len(stack) == 0 {
		return ""
	}
	p, c := stack[len(stack)-1], tag.name
	if c == "script" || c == "template" {
		return ""
	}
	switch p {
	case "table":
		switch c {
		case "caption", "colgroup", "thead", "tbody", "tfoot", "tr":
		default:
			return p
		}
	case "thead", "tbody", "tfoot":
		if c != "tr" {
			return p
		}
	case "tr":
		if c != "td" && c != "th" {
			return p
		}
	case "colgroup":
		if c != "col" {
			return p
		}
	case "ul", "ol", "menu":
		if c != "li" {
			return p
		}
	case "dl":
		if c != "dt" && c != "dd" && c != "div" {
			return p
		}
	case "div":
		if len(stack) > 1 && stack[len(stack)-2] == "dl" && c != "dt" && c != "dd" {
			return p
		}
	case "head":
		switch c {
		case "base", "link", "meta", "title", "style", "noscript":
		default:
			return p
		}
	case "select":
		if c != "optgroup" && c != "option" && c != "hr" && c != "button" && c != "div" {
			return p
		}
	case "optgroup":
		if c != "option" && c != "legend" && c != "div" {
			return p
		}
	}
	switch c {
	case "source":
		if p != "picture" && p != "audio" && p != "video" {
			return p
		}
	case "track":
		if p != "audio" && p != "video" {
			return p
		}
	case "head", "body":
		if p != "html" {
			return p
		}
	case "td", "th":
		if p != "tr" {
			return p
		}
	case "tr":
		if p != "table" && p != "thead" && p != "tbody" && p != "tfoot" {
			return p
		}
	case "caption", "colgroup", "thead", "tbody", "tfoot":
		if p != "table" {
			return p
		}
	case "col":
		if p != "colgroup" {
			return p
		}
	case "li":
		if p != "ul" && p != "ol" && p != "menu" {
			return p
		}
	case "dt", "dd":
		if p != "dl" && (p != "div" || len(stack) > 1 && stack[len(stack)-2] != "dl") {
			return p
		}
	case "optgroup":
		if selectParent(stack) != "select" {
			return p
		}
	case "option":
		if host := selectParent(stack); host != "select" && host != "optgroup" && p != "datalist" {
			return p
		}
	case "summary":
		if p != "details" {
			return p
		}
	case "legend":
		if p != "fieldset" && p != "optgroup" {
			return p
		}
	}
	for i := len(stack) - 1; i >= 0; i-- {
		a := stack[i]
		if (a == "form" && c == "form") || (a == "label" && c == "label") || (a == "a" && c == "a") || ((a == "button" || a == "a") && (tag.interactive || tag.tabIndex)) {
			return a
		}
		if a == "p" || a == "button" {
			switch c {
			case "div", "p", "ul", "dl", "ol", "table", "form", "section", "article", "header", "footer", "main", "aside", "fieldset", "nav", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "hr", "figure", "blockquote":
				return a
			}
		}
	}
	return ""
}

// 自定义选择器允许在 select 和 optgroup 内通过 div 分组。
func selectParent(stack []string) string {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] != "div" {
			return stack[i]
		}
	}
	return ""
}

type htmlCheck struct {
	root           *Template
	sources        map[string][]htmlTag
	active         map[*ListNode]bool
	slots, pending map[string][]Node
	caller         *NodeBase
	includes       map[string]*Template
	remaining      int
}

// CheckHTMLIncludes 在目录扫描收齐模板后补查常量 include。只读现有 AST，
// 不在应用请求中预加载片段，也不尝试执行表达式或动态路径。
func (t *Template) CheckHTMLIncludes(templates map[string]*Template) error {
	return t.checkHTML(templates)
}

func (t *Template) checkHTML(templates map[string]*Template) error {
	v := htmlCheck{root: t, includes: templates, sources: map[string][]htmlTag{}, active: map[*ListNode]bool{}, remaining: 1000000}
	v.collect(t)
	if _, err := v.walk(t.Root, nil, nil); err != nil {
		return err
	}
	if t.extends != nil {
		_, err := v.walk(t.layout(), nil, nil)
		return err
	}
	return nil
}

func (t *Template) layout() *ListNode {
	for t.extends != nil {
		t = t.extends
	}
	return t.Root
}

func (v *htmlCheck) collect(s *Template) {
	if s == nil {
		return
	}
	if _, ok := v.sources[s.Name]; ok {
		return
	}
	v.sources[s.Name] = s.tags
	v.collect(s.extends)
	for _, imp := range s.imports {
		v.collect(imp)
	}
}

func (v *htmlCheck) include(n *IncludeNode, stack []string) ([]string, error) {
	literal, ok := n.Name.(*StringNode)
	if !ok || v.includes == nil {
		return stack, nil
	}
	target := resolveImportCanonical(n.TemplatePath, literal.Text)
	for _, ext := range v.root.set.extensions {
		included := v.includes[target+ext]
		if included == nil {
			continue
		}
		v.collect(included)
		prev, call, slots, pending := v.root, v.caller, v.slots, v.pending
		v.root, v.caller, v.slots, v.pending = included, &n.NodeBase, nil, nil
		result, err := v.walk(included.layout(), stack, nil)
		v.root, v.caller, v.slots, v.pending = prev, call, slots, pending
		return result, err
	}
	return stack, nil
}

// HTML 允许省略部分结束标签，例如相邻的 li、option 和表格单元格。
func impliedEnd(parent, next string) bool {
	switch parent {
	case "li":
		return next == "li"
	case "option":
		return next == "option" || next == "optgroup" || next == "hr"
	case "optgroup":
		return next == "optgroup" || next == "hr"
	case "dt", "dd":
		return next == "dt" || next == "dd"
	case "td", "th":
		return next == "td" || next == "th" || next == "tr" || next == "tbody" || next == "tfoot"
	case "tr":
		return next == "tr" || next == "tbody" || next == "tfoot"
	case "thead", "tbody":
		return next == "tbody" || next == "tfoot"
	case "p":
		return next == "p"
	}
	return false
}

func (v *htmlCheck) walk(list *ListNode, stack []string, content *ListNode) ([]string, error) {
	if list == nil || v.active[list] {
		return stack, nil
	}
	v.active[list] = true
	defer delete(v.active, list)
	return v.nodes(list.Nodes, stack, content)
}

func slotCall(node Node) (string, string) {
	a, ok := node.(*ActionNode)
	if !ok || a.Pipe == nil || len(a.Pipe.Cmds) != 1 {
		return "", ""
	}
	cmd := a.Pipe.Cmds[0]
	id, ok := cmd.BaseExpr.(*IdentifierNode)
	if !ok {
		return "", ""
	}
	if id.Ident == "slotClose" {
		return id.Ident, ""
	}
	if len(cmd.Exprs) >= 1 {
		if name, ok := cmd.Exprs[0].(*StringNode); ok {
			return id.Ident, name.Text
		}
	}
	return "", ""
}

func (v *htmlCheck) text(n *TextNode, stack []string) ([]string, error) {
	if len(bytes.TrimSpace(n.Text)) == 0 {
		return stack, nil
	}
	tags := v.sources[n.TemplatePath]
	j, _ := slices.BinarySearchFunc(tags, n.Pos, tagPosition)
	for ; j < len(tags) && tags[j].pos < n.Pos+Pos(len(n.Text)); j++ {
		tag := tags[j]
		if tag.close {
			for k := len(stack) - 1; k >= 0; k-- {
				if stack[k] == tag.name {
					stack = stack[:k]
					break
				}
			}
			continue
		}
		for len(stack) > 0 && impliedEnd(stack[len(stack)-1], tag.name) {
			stack = stack[:len(stack)-1]
		}
		parents := stack
		for k := len(stack) - 1; k >= 0; k-- {
			if stack[k] == "template" {
				parents = stack[k+1:]
				break
			}
		}
		if bad := invalidParent(parents, tag); bad != "" {
			name, line := n.TemplatePath, tag.line
			if v.caller != nil {
				name, line = v.caller.TemplatePath, v.caller.Line
			}
			child := "<" + tag.name + ">"
			if tag.name == "#text" {
				child = "非空文本"
			}
			return nil, newParseError(name, line, fmt.Errorf("HTML 结构错误：%s 不能放在 <%s> 内（输出位置 %s:%d）", child, bad, n.TemplatePath, tag.line))
		}
		if !tag.void {
			stack = append(stack, tag.name)
		}
	}
	return stack, nil
}

// 与运行时一致，只有紧接捕获的块认领插槽，子块退出后恢复外层插槽。
func (v *htmlCheck) block(list *ListNode, stack []string, content *ListNode) ([]string, error) {
	outer := v.slots
	v.slots, v.pending = v.pending, nil
	result, err := v.walk(list, stack, content)
	v.slots = outer
	return result, err
}

func (v *htmlCheck) nodes(nodes []Node, stack []string, content *ListNode) ([]string, error) {
	for i := 0; i < len(nodes); i++ {
		v.remaining--
		if v.remaining < 0 {
			return nil, newParseError(v.root.Name, 1, fmt.Errorf("HTML 结构检查超出静态展开预算"))
		}
		var err error
		var branch, other *ListNode
		switch n := nodes[i].(type) {
		case *TextNode:
			stack, err = v.text(n, stack)
		case *IfNode:
			branch, other = n.List, n.ElseList
		case *RangeNode:
			branch, other = n.List, n.ElseList
		case *TryNode:
			branch = n.List
			if n.Catch != nil {
				other = n.Catch.List
			}
		case *BlockNode:
			b := v.root.processedBlocks[n.Name]
			if b == nil {
				b = n
			}
			_, err = v.block(b.List, slices.Clone(stack), b.Content)
		case *IncludeNode:
			stack, err = v.include(n, stack)
		case *YieldNode:
			// 起始标签内的 yield 只输出属性，不能把属性字面量当成子元素文本。
			tags := v.sources[n.TemplatePath]
			j, _ := slices.BinarySearchFunc(tags, n.Pos, tagPosition)
			if j > 0 && tags[j-1].end > n.Pos {
				continue
			}
			if n.IsContent {
				stack, err = v.walk(content, stack, nil)
			} else if b := v.root.processedBlocks[n.Name]; b != nil {
				old := v.caller
				if old == nil {
					v.caller = &n.NodeBase
				}
				stack, err = v.block(b.List, stack, n.Content)
				v.caller = old
			} else {
				_, err = v.walk(n.Content, nil, nil)
			}
		case *ActionNode:
			mode, key := slotCall(n)
			switch mode {
			case "slotOpen":
				depth := 1
				for j := i + 1; j < len(nodes); j++ {
					switch op, _ := slotCall(nodes[j]); op {
					case "slotOpen":
						depth++
					case "slotClose":
						depth--
					}
					if depth == 0 {
						if v.pending == nil {
							v.pending = make(map[string][]Node)
						}
						v.pending[key] = nodes[i+1 : j]
						i = j
						break
					}
				}
			case "yieldSlot":
				if captured, ok := v.slots[key]; ok {
					old, slots, pending := v.caller, v.slots, v.pending
					v.caller, v.slots, v.pending = nil, nil, nil
					_, err = v.nodes(captured, slices.Clone(stack), nil)
					v.caller, v.slots, v.pending = old, slots, pending
				}
			}
		}
		if err != nil {
			return nil, err
		}
		if branch != nil {
			left, e := v.walk(branch, slices.Clone(stack), content)
			if e != nil {
				return nil, e
			}
			right, e := v.walk(other, slices.Clone(stack), content)
			if e != nil {
				return nil, e
			}
			if slices.Equal(left, right) {
				stack = left
			}
		}
	}
	return stack, nil
}

func tagPosition(tag htmlTag, pos Pos) int { return int(tag.pos - pos) }
