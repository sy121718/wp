package articlecontent

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go_wp/pkg/builder/components/globalref"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/richtext"
)

type View struct {
	Empty          bool
	ShowReadingBar bool
	Collapsible    bool
	ExpandLabel    string
	CollapseLabel  string
	BodyHTML       string
	IsVisualBlock  bool
}

func fillCollapsible(v *View, p *Props) {
	if p == nil || !p.Collapsible {
		return
	}
	v.Collapsible = true
	exp := strings.TrimSpace(p.ExpandLabel)
	if exp == "" {
		exp = "展开全文"
	}
	col := strings.TrimSpace(p.CollapseLabel)
	if col == "" {
		col = "收起正文"
	}
	v.ExpandLabel = exp
	v.CollapseLabel = col
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		ShowReadingBar: p.ShowReadingBar,
	}
	fillCollapsible(&view, p)
	var raw string
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将文章正文放在文章详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		s, err := content.ResolveString("article.body")
		if err != nil {
			return View{}, fmt.Errorf("解析文章正文失败: %w", err)
		}
		raw = s
	} else {
		raw = p.DemoBody
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		view.Empty = true
		return view, nil
	}
	view.BodyHTML = injectHeadingIDs(core.AbsolutizeInternalLinks(richtext.RichTextHTML(raw)))
	return view, nil
}

var (
	acHeadingRe   = regexp.MustCompile(`(?is)<(h[2-4])([^>]*)>(.*?)</h[2-4]>`)
	acHeadingIDRe = regexp.MustCompile(`(?i)\bid\s*=`)
)

// injectHeadingIDs 与 content_source.go 的 sec-N 锚点规则对齐：richtext 清洗会去掉 h2-h4 的 id，这里按序回填，确保 articleToc 锚点可跳。
func injectHeadingIDs(body string) string {
	seq := 0
	return acHeadingRe.ReplaceAllStringFunc(body, func(match string) string {
		sub := acHeadingRe.FindStringSubmatch(match)
		if len(sub) < 4 {
			return match
		}
		tag, attrs, inner := strings.ToLower(sub[1]), sub[2], sub[3]
		if strings.TrimSpace(richtext.StripRichTags(inner)) == "" {
			return match
		}
		seq++
		if !acHeadingIDRe.MatchString(attrs) {
			attrs = attrs + ` id="sec-` + strconv.Itoa(seq) + `"`
		}
		return "<" + tag + attrs + ">" + inner + "</" + tag + ">"
	})
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Empty || !v.ShowReadingBar {
		return nil, nil
	}
	return []string{"data-article-progress"}, nil
}

// VisualBodyBlockID 供发布快照与正文展开共用，普通富文本不读取留存的可视化块。
func VisualBodyBlockID(content core.ContentResolver) (string, error) {
	if content == nil {
		return "", fmt.Errorf("缺少当前文章解析器")
	}
	mode, err := content.ResolveString("article.bodyMode")
	if err != nil || strings.TrimSpace(mode) != "visual" {
		return "", err
	}
	id, err := content.ResolveString("article.bodyBlockId")
	if err != nil {
		return "", err
	}
	if id = strings.TrimSpace(id); id == "" {
		return "", fmt.Errorf("可视化文章正文未指定全局块")
	}
	return id, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	if effectiveMode(&p) == ModeCurrent && ctx != nil && ctx.Content != nil {
		blockID, err := VisualBodyBlockID(ctx.Content)
		if err != nil {
			return nil, fmt.Errorf("节点 %s: %w", node.ID, err)
		}
		if blockID != "" {
			ctx.UseBlock(blockID)
			proxyProps, merr := json.Marshal(struct {
				BlockID string `json:"blockId"`
			}{BlockID: blockID})
			if merr != nil {
				return nil, fmt.Errorf("节点 %s: %w", node.ID, merr)
			}
			proxyNode := &core.Node{ID: node.ID, Type: node.Type, Props: proxyProps}
			frame, ferr := globalref.BuildReferenceView(proxyNode, topLevel, ctx, "article_content", blockID, nil)
			if ferr != nil {
				return nil, ferr
			}
			gv, _ := frame.V.(globalref.View)
			if !gv.IsPlaceholder {
				frame.Classes = strings.Join(core.AdvancedClasses[Props](node, &p, ctx, CompileCSS), " ")
				v := View{
					Empty:          false,
					ShowReadingBar: p.ShowReadingBar,
					IsVisualBlock:  true,
				}
				fillCollapsible(&v, &p)
				frame.V = v
				return frame, nil
			}
		}
	}
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "article_content", CompileCSS, BuildView)
}
