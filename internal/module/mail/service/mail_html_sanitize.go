package mailservice

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// 原始 HTML 块按白名单重建：解析成 DOM 后只保留允许的标签与属性，
// 不认识的标签降级为文本、不认识的属性直接丢弃。
//
// 为什么不能继续用正则黑名单：`<img/src=x/onerror=...>`、实体编码的
// `&#106;avascript:`、`data:text/html` 这类写法都能绕过「去 script 标签 + 去 on* 属性」的
// 字符串替换；解析器对属性的解码与浏览器一致，按 AST 判定才是与浏览器同源的判据。

// sanitizeAllowedTags 是邮件正文里允许保留的标签集合（排版向，不含任何可执行能力）。
var sanitizeAllowedTags = map[atom.Atom]bool{
	atom.A: true, atom.Abbr: true, atom.Address: true, atom.Article: true, atom.Aside: true,
	atom.B: true, atom.Blockquote: true, atom.Br: true, atom.Caption: true, atom.Center: true,
	atom.Cite: true, atom.Code: true, atom.Col: true, atom.Colgroup: true, atom.Dd: true,
	atom.Div: true, atom.Dl: true, atom.Dt: true, atom.Em: true, atom.Figcaption: true,
	atom.Figure: true, atom.Font: true, atom.Footer: true, atom.H1: true, atom.H2: true,
	atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Head: false,
	atom.Header: true, atom.Hr: true, atom.I: true, atom.Img: true, atom.Li: true,
	atom.Main: true, atom.Ol: true, atom.P: true, atom.Pre: true, atom.S: true,
	atom.Section: true, atom.Small: true, atom.Span: true, atom.Strong: true, atom.Sub: true,
	atom.Sup: true, atom.Table: true, atom.Tbody: true, atom.Td: true, atom.Tfoot: true,
	atom.Th: true, atom.Thead: true, atom.Tr: true, atom.U: true, atom.Ul: true,
	atom.Body: true, atom.Html: true,
}

// sanitizeAllowedAttrs 是全局允许的属性名；href/src 另做协议校验。
var sanitizeAllowedAttrs = map[string]bool{
	"align": true, "alt": true, "bgcolor": true, "border": true, "cellpadding": true,
	"cellspacing": true, "class": true, "colspan": true, "color": true, "dir": true,
	"face": true, "height": true, "href": true, "lang": true, "role": true, "rowspan": true,
	"size": true, "src": true, "style": true, "title": true, "valign": true, "width": true,
	"target": true, "rel": true, "id": true,
}

// sanitizeAllowedSchemes 是 href/src 允许的协议；data: 仅放行图片 MIME。
var sanitizeAllowedSchemes = map[string]bool{
	"http": true, "https": true, "mailto": true, "tel": true, "cid": true,
}

// SanitizeRawHTML 净化原始 HTML 块；空输入原样返回。
func SanitizeRawHTML(htmlSrc string) string {
	if strings.TrimSpace(htmlSrc) == "" {
		return htmlSrc
	}
	ctx := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(htmlSrc), ctx)
	if err != nil || len(nodes) == 0 {
		// 解析失败按不可信内容处理：丢弃原文，不把可能逃跑的残片带进邮件。
		return ""
	}
	var b strings.Builder
	for _, n := range nodes {
		sanitizeNode(&b, n)
	}
	return b.String()
}

func sanitizeNode(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(html.EscapeString(n.Data))
	case html.ElementNode:
		if !sanitizeAllowedTags[n.DataAtom] {
			// 不允许的标签（script/style/iframe/object/embed/form/meta/link/base…）：
			// 整个子树丢弃，不只去掉标签本身。
			return
		}
		b.WriteString("<" + n.Data)
		for _, a := range n.Attr {
			if !sanitizeAttrAllowed(a) {
				continue
			}
			b.WriteString(" " + a.Key + "=\"" + html.EscapeString(a.Val) + "\"")
		}
		b.WriteString(">")
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			sanitizeNode(b, c)
		}
		b.WriteString("</" + n.Data + ">")
	case html.CommentNode:
		// 注释可能承载条件编译（<!--[if IE]><script>…），统一丢弃。
		return
	case html.DoctypeNode:
		return
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			sanitizeNode(b, c)
		}
	}
}

// sanitizeAttrAllowed 判定单个属性：名字白名单 + URL 协议校验。
func sanitizeAttrAllowed(a html.Attribute) bool {
	key := strings.ToLower(strings.TrimSpace(a.Key))
	if !sanitizeAllowedAttrs[key] {
		return false
	}
	val := strings.TrimSpace(a.Val)
	switch key {
	case "href", "src":
		return sanitizeURLAllowed(val)
	case "style":
		// 样式里内联 JS（expression()/url(javascript:)/behavior:）一律丢弃。
		low := strings.ToLower(val)
		for _, bad := range []string{"javascript:", "expression(", "url(", "behavior:", "\\"} {
			if strings.Contains(low, bad) {
				return false
			}
		}
	}
	return true
}

// sanitizeURLAllowed 校验 URL 协议：相对地址放行，data: 只放行图片。
func sanitizeURLAllowed(raw string) bool {
	if raw == "" {
		return true
	}
	// 浏览器会忽略前导空白与内嵌制表/换行，判定前先归一，防止 `java\tscript:` 绕过。
	clean := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, raw)
	low := strings.ToLower(strings.TrimSpace(clean))
	if low == "" {
		return true
	}
	colon := strings.Index(low, ":")
	if colon <= 0 {
		// 没有协议段：相对地址/锚点，放行。
		return true
	}
	scheme := low[:colon]
	// 协议段前出现 / 或 ? 说明冒号属于路径（如 `/a:b`），不是协议。
	if i := strings.IndexAny(low, "/?#"); i >= 0 && i < colon {
		return true
	}
	if scheme == "data" {
		return strings.HasPrefix(low, "data:image/") && !strings.Contains(low, "text/html")
	}
	return sanitizeAllowedSchemes[scheme]
}
