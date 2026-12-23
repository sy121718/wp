package text

import (
	"fmt"
	"html"
	"io"
	"strings"

	xhtml "golang.org/x/net/html"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type View struct {
	IsPlain bool

	PlainTag string

	Text string

	SanitizedContent string
	RichParts        []RichPart
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	mode := p.Mode
	if mode == "" {
		mode = ModeRichText
	}
	plainTag := p.PlainTag
	switch plainTag {
	case "p", "span", "div", "blockquote":
	default:
		plainTag = "p"
	}

	c := p.Text
	if p.Binding != nil && p.Binding.Field != "" {
		if content == nil {
			return View{}, fmt.Errorf("%w，无法解析绑定 %q", core.ErrContentResolverRequired, p.Binding.Field)
		}
		v, err := content.ResolveString(p.Binding.Field)
		if err != nil {
			return View{}, fmt.Errorf("解析绑定 %q 失败: %w", p.Binding.Field, err)
		}
		if v != "" {
			c = v
		} else if p.Binding.Fallback != "" {
			c = p.Binding.Fallback
		}
	}

	if mode == ModePlainText {
		return View{IsPlain: true, PlainTag: plainTag, Text: c}, nil
	}

	c, err := core.NormalizeRichMediaURLs(c)
	if err != nil {
		return View{}, fmt.Errorf("正文内容: %w", err)
	}
	rich := core.AbsolutizeInternalLinks(sanitizeRichHTML(c))
	if p.Excerpt > 0 {
		rich = html.EscapeString(truncateRunes(stripRichTags(c), p.Excerpt))
	}
	return View{IsPlain: false, SanitizedContent: rich, RichParts: splitRichTables(rich)}, nil
}

// RichPart 保留净化后的原始字节；表格的交互包装只由模板定义。
type RichPart struct {
	Content string
	IsTable bool
}

func splitRichTables(rich string) []RichPart {
	z := xhtml.NewTokenizer(strings.NewReader(rich))
	var parts []RichPart
	offset, start, depth := 0, 0, 0
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			if z.Err() != io.EOF {
				return []RichPart{{Content: rich}}
			}
			break
		}
		raw := z.Raw()
		end := offset + len(raw)
		if tt == xhtml.StartTagToken || tt == xhtml.EndTagToken {
			name, _ := z.TagName()
			if string(name) == "table" {
				if tt == xhtml.StartTagToken {
					if depth == 0 {
						if offset > start {
							parts = append(parts, RichPart{Content: rich[start:offset]})
						}
						start = offset
					}
					depth++
				} else if depth > 0 {
					depth--
					if depth == 0 {
						parts = append(parts, RichPart{Content: rich[start:end], IsTable: true})
						start = end
					}
				}
			}
		}
		offset = end
	}
	if start < len(rich) {
		parts = append(parts, RichPart{Content: rich[start:]})
	}
	return parts
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "text", CompileCSS, BuildView)
}
