package articlecontent

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/richtext"
)

type View struct {
	Empty          bool
	ShowReadingBar bool
	BodyHTML       string
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		ShowReadingBar: p.ShowReadingBar,
	}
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

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "article_content", CompileCSS, BuildView)
}
