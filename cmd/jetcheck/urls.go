package main

import (
	"fmt"
	"strings"

	jet "go_wp/pkg/view/engine"
	"golang.org/x/net/html"
)

type urlAction struct {
	start, end int
}

// maskURLActions 保留字节偏移，让 HTML tokenizer 不把 Jet 表达式里的引号当成属性边界。
func maskURLActions(content string) (string, []urlAction) {
	masked := []byte(content)
	var actions []urlAction
	for offset := 0; offset < len(content); {
		n := strings.Index(content[offset:], "{{")
		if n < 0 {
			break
		}
		start := offset + n
		end := start + 2
		var quote byte
		for end < len(content) {
			c := content[end]
			if quote != 0 {
				if c == '\\' {
					end += 2
					continue
				}
				if c == quote {
					quote = 0
				}
			} else if c == '"' || c == '\'' || c == '`' {
				quote = c
			} else if strings.HasPrefix(content[end:], "}}") {
				end += 2
				break
			}
			end++
		}
		if end > len(content) {
			end = len(content)
		}
		actions = append(actions, urlAction{start, end})
		fill := byte('x')
		body := strings.TrimSpace(strings.TrimSuffix(content[start+2:end], "}}"))
		for _, keyword := range []string{"if", "else", "end", "range", "block", "yield"} {
			if body == keyword || strings.HasPrefix(body, keyword+" ") || strings.HasPrefix(body, keyword+"\n") || strings.HasPrefix(body, keyword+"\t") {
				fill = ' '
				break
			}
		}
		for i := start; i < end; i++ {
			if masked[i] != '\n' {
				masked[i] = fill
			}
		}
		offset = end
	}
	return string(masked), actions
}

// checkURLAttributes 只检查实际 HTML 起始标签；注释、script 内容与 data-href 不冒充 URL 属性。
func checkURLAttributes(rel, content string) []string {
	masked, actions := maskURLActions(content)
	tokenizer := html.NewTokenizer(strings.NewReader(masked))
	var issues []string
	offset := 0
	for {
		kind := tokenizer.Next()
		raw := string(tokenizer.Raw())
		start := offset
		offset += len(raw)
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		// 在已识别的标签内定位原始值范围，保持实体、引号及行号原样。
		for _, attr := range urlAttributeSpans(raw) {
			from, to := start+attr.start, start+attr.end
			value := content[from:to]
			var dynamic bool
			for _, action := range actions {
				if action.start >= from && action.end <= to {
					dynamic = true
					break
				}
			}
			if dynamic && !protectedURLValue(value) {
				line := 1 + strings.Count(content[:from], "\n")
				issues = append(issues, fmt.Sprintf("%s:%d: URL 属性 %s 的完整动态值必须经 safeURL 校验（如 {{safeURL(.URL)}}）", rel, line, attr.name))
			}
		}
	}
	return issues
}

type urlAttributeSpan struct {
	name       string
	start, end int
}

func urlAttributeSpans(tag string) []urlAttributeSpan {
	var spans []urlAttributeSpan
	i := 1
	for i < len(tag) && !htmlSpace(tag[i]) && tag[i] != '>' {
		i++
	}
	for i < len(tag) {
		for i < len(tag) && (htmlSpace(tag[i]) || tag[i] == '/') {
			i++
		}
		if i >= len(tag) || tag[i] == '>' {
			break
		}
		nameStart := i
		for i < len(tag) && !htmlSpace(tag[i]) && tag[i] != '=' && tag[i] != '>' {
			i++
		}
		name := strings.ToLower(tag[nameStart:i])
		for i < len(tag) && htmlSpace(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '=' {
			continue
		}
		i++
		for i < len(tag) && htmlSpace(tag[i]) {
			i++
		}
		if i >= len(tag) {
			break
		}
		quote := byte(0)
		if tag[i] == '\'' || tag[i] == '"' {
			quote = tag[i]
			i++
		}
		start := i
		for i < len(tag) {
			if quote != 0 && tag[i] == quote {
				break
			}
			if quote == 0 && (htmlSpace(tag[i]) || tag[i] == '>') {
				break
			}
			i++
		}
		if name == "href" || name == "src" || name == "action" || name == "data-read-src" {
			spans = append(spans, urlAttributeSpan{name, start, i})
		}
		if quote != 0 && i < len(tag) {
			i++
		}
	}
	return spans
}

func htmlSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// 每条可执行分支必须输出一个完整的安全值，禁止 safeURL 前后继续拼协议片段。
func protectedURLValue(value string) bool {
	tpl, err := jet.NewSet(jet.NewInMemLoader()).Parse("url", value)
	if err != nil {
		return false
	}
	return protectedURLNodes(tpl.Root)
}

func protectedURLNodes(list *jet.ListNode) bool {
	if list == nil {
		return true
	}
	outputs := 0
	for _, node := range list.Nodes {
		switch n := node.(type) {
		case *jet.TextNode:
			if len(n.Text) > 0 {
				text := html.UnescapeString(string(n.Text))
				if strings.TrimSpace(text) != "" && text != "#" {
					return false
				}
				outputs++
			}
		case *jet.ActionNode:
			if n.Set != nil || n.Pipe == nil || !protectedURLPipe(n.Pipe) {
				return false
			}
			outputs++
		case *jet.IfNode:
			if !protectedURLNodes(n.List) || !protectedURLNodes(n.ElseList) {
				return false
			}
			outputs++
		default:
			return false
		}
	}
	return outputs <= 1
}

// selfSafeURLFuncs 是「返回值已经过安全校验」的链接与图片地址生成函数。
//
// queryURL / pageBase 在 pkg/view/jet/funcs.go 里已包一层 safeURL；
// route 在 route_port.go 里同样强制过 safeURL。模板里直接调用它们不算裸动态 URL。
// safeImgSrc 在 pkg/view/jet/safeurl.go 里除 safeURL 放行的地址外，只额外放行
// 严格校验过的光栅 base64 图片（供验证码 <img> 使用）。
var selfSafeURLFuncs = map[string]bool{
	"queryURL":   true,
	"withQuery":  true,
	"pageBase":   true,
	"route":      true,
	"safeImgSrc": true,
}

func protectedURLPipe(pipe *jet.PipeNode) bool {
	if len(pipe.Cmds) == 0 {
		return false
	}
	last := pipe.Cmds[len(pipe.Cmds)-1]
	if id, ok := last.BaseExpr.(*jet.IdentifierNode); ok {
		if id.Ident == "safeURL" {
			return len(last.Exprs) == 1 || (len(pipe.Cmds) > 1 && len(last.Exprs) == 0)
		}
		return selfSafeURLFuncs[id.Ident] && len(last.Exprs) >= 1
	}
	call, ok := last.BaseExpr.(*jet.CallExprNode)
	if !ok {
		return false
	}
	id, ok := call.BaseExpr.(*jet.IdentifierNode)
	if !ok {
		return false
	}
	if id.Ident == "safeURL" {
		return len(call.Exprs) == 1
	}
	return selfSafeURLFuncs[id.Ident] && len(call.Exprs) >= 1
}
