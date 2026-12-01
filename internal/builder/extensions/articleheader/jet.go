package articleheader

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Layout    string
	TitleTag  string
	Category  string
	Title     string
	Excerpt   string
	Author    string
	Date      string
	ReadMins  string
	ImageURL  string
	ImageAlt  string
	ShowShare bool
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		Layout:    effectiveLayout(p),
		TitleTag:  effectiveTitleTag(p),
		ShowShare: p.ShowShare,
	}
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将文章头部区放在文章详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		title, err := content.ResolveString("article.title")
		if err != nil {
			return View{}, fmt.Errorf("解析文章标题失败: %w", err)
		}
		view.Title = strings.TrimSpace(title)
		if p.ShowExcerpt {
			if s, err := content.ResolveString("article.excerpt"); err == nil {
				view.Excerpt = strings.TrimSpace(s)
			}
		}
		if p.ShowCategory {
			if s, err := content.ResolveString("article.categoryName"); err == nil {
				view.Category = strings.TrimSpace(s)
			} else if s, err := content.ResolveString("article.category"); err == nil {
				view.Category = strings.TrimSpace(s)
			}
		}
		if p.ShowAuthor {
			if s, err := content.ResolveString("article.authorName"); err == nil {
				view.Author = strings.TrimSpace(s)
			} else if s, err := content.ResolveString("article.author"); err == nil {
				view.Author = strings.TrimSpace(s)
			}
		}
		if p.ShowDate {
			if s, err := content.ResolveString("article.publishedAt"); err == nil {
				view.Date = strings.TrimSpace(s)
			}
		}
		if p.ShowReadTime {
			if s, err := content.ResolveString("article.readingMinutes"); err == nil {
				view.ReadMins = strings.TrimSpace(s)
			}
		}
		if p.ShowImage {
			if s, err := content.ResolveString("article.featuredImage"); err == nil {
				view.ImageURL = strings.TrimSpace(s)
				view.ImageAlt = view.Title
			}
		}
		return view, nil
	}

	view.Title = strings.TrimSpace(p.DemoTitle)
	if p.ShowCategory {
		view.Category = strings.TrimSpace(p.DemoCategory)
	}
	if p.ShowExcerpt {
		view.Excerpt = strings.TrimSpace(p.DemoExcerpt)
	}
	if p.ShowAuthor {
		view.Author = strings.TrimSpace(p.DemoAuthor)
	}
	if p.ShowDate {
		view.Date = strings.TrimSpace(p.DemoDate)
	}
	if p.ShowReadTime {
		view.ReadMins = strings.TrimSpace(p.DemoReadMins)
	}
	if p.ShowImage {
		view.ImageURL = strings.TrimSpace(p.DemoImage)
		view.ImageAlt = view.Title
	}
	return view, nil
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if !v.ShowShare {
		return nil, nil
	}
	return []string{"data-article-header"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "article_header", CompileCSS, BuildView)
}
