package articletoc

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Heading string
	Empty   bool
	Items   []TocItem
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	maxDepth := effectiveMaxDepth(p)
	view := View{
		Heading: strings.TrimSpace(p.Heading),
	}
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将文章目录放在文章详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		raw, err := content.ResolveString("article.toc")
		if err == nil && strings.TrimSpace(raw) != "" {
			var parsed []TocItem
			if uerr := json.Unmarshal([]byte(raw), &parsed); uerr == nil {
				for _, it := range parsed {
					if it.ID == "" || it.Text == "" || it.Level > maxDepth {
						continue
					}
					if it.Level < 2 {
						it.Level = 2
					}
					view.Items = append(view.Items, it)
				}
			}
		}
	} else {
		lines := strings.Split(p.DemoItems, "\n")
		for i, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			lvl := 2
			if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "  ") {
				lvl = 3
				line = strings.TrimSpace(strings.TrimPrefix(line, "- "))
			}
			if lvl > maxDepth {
				continue
			}
			view.Items = append(view.Items, TocItem{
				ID:    fmt.Sprintf("sec-%d", i+1),
				Level: lvl,
				Text:  line,
			})
		}
	}
	if len(view.Items) == 0 {
		view.Empty = true
	}
	return view, nil
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Empty {
		return nil, nil
	}
	return []string{"data-article-toc"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "article_toc", CompileCSS, BuildView)
}
