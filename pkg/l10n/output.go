package l10n

import (
	"errors"
	"strings"

	"golang.org/x/net/html"
)

// ErrMediaNotTranslatable 表示 media 槽位不参与文本翻译。
var ErrMediaNotTranslatable = errors.New("l10n: media slot is not translated by AI")

// htmlAllowedTags 是译文允许保留的标签集合。
//
// 只放排版与语义标签：脚本、样式、表单、iframe、事件属性一律不进入产物。
var htmlAllowedTags = map[string]bool{
	"p": true, "br": true, "hr": true, "strong": true, "b": true, "em": true, "i": true,
	"u": true, "s": true, "del": true, "sub": true, "sup": true, "small": true, "mark": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"blockquote": true, "pre": true, "code": true, "div": true, "span": true,
	"a": true, "img": true, "figure": true, "figcaption": true,
	"table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "th": true, "td": true,
}

var htmlAllowedAttrs = map[string]bool{
	"href": true, "src": true, "alt": true, "title": true, "target": true, "rel": true, "class": true,
}

// htmlVoidTags 不需要闭合标签。
var htmlVoidTags = map[string]bool{"br": true, "hr": true, "img": true}

// SanitizeHTML 把模型输出的 HTML 收敛到允许的标签与属性白名单。
//
// 未知标签只保留其文本子节点（先展开再丢弃），script/style/iframe 连同内容一起丢弃。
func SanitizeHTML(raw string) (string, error) {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			switch child.Type {
			case html.TextNode:
				b.WriteString(html.EscapeString(child.Data))
			case html.ElementNode:
				tag := strings.ToLower(child.Data)
				if tag == "script" || tag == "style" || tag == "iframe" || tag == "object" || tag == "embed" {
					continue
				}
				if tag == "html" || tag == "head" || tag == "body" {
					walk(child)
					continue
				}
				if !htmlAllowedTags[tag] {
					walk(child)
					continue
				}
				b.WriteString("<" + tag)
				for _, attr := range child.Attr {
					name := strings.ToLower(attr.Key)
					if !htmlAllowedAttrs[name] || unsafeAttrValue(name, attr.Val) {
						continue
					}
					b.WriteString(" " + name + "=" + quoteAttr(html.EscapeString(attr.Val)))
				}
				if htmlVoidTags[tag] {
					b.WriteString(">")
					continue
				}
				b.WriteString(">")
				walk(child)
				b.WriteString("</" + tag + ">")
			}
		}
	}
	walk(doc)
	return strings.TrimSpace(b.String()), nil
}

// unsafeAttrValue 拒绝可执行协议与内联脚本。
func unsafeAttrValue(name, value string) bool {
	v := strings.TrimSpace(strings.ToLower(value))
	if strings.HasPrefix(v, "javascript:") || strings.HasPrefix(v, "vbscript:") {
		return true
	}
	if strings.HasPrefix(v, "data:") && name == "href" {
		return true
	}
	return false
}

func quoteAttr(escaped string) string {
	return "\"" + escaped + "\""
}

// NormalizeAIText 校验并规整一次模型输出。
//
// 规则按 FieldKind 分派：media 直接拒绝；html 走标签白名单净化；
// 其余去掉围栏与包裹引号后按槽位声明校验长度。
func NormalizeAIText(spec FieldSpec, raw string) (string, error) {
	if spec.Kind == KindMedia {
		return "", ErrMediaNotTranslatable
	}
	text := stripCodeFence(strings.TrimSpace(raw))
	text = strings.Trim(text, string([]rune{0x22, 0x27, 0x300c, 0x300d, 0x300e, 0x300f, 0x201c, 0x201d}))
	text = strings.TrimSpace(text)
	if spec.Kind == KindHTML {
		clean, err := SanitizeHTML(text)
		if err != nil {
			return "", err
		}
		text = clean
	}
	if err := ValidateValue(spec, text); err != nil {
		return "", err
	}
	return text, nil
}

// stripCodeFence 去掉模型常见的三反引号围栏与语言标记。
func stripCodeFence(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if i := strings.IndexByte(s, 10); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	return strings.TrimSpace(s)
}
