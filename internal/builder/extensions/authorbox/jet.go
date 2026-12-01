package authorbox

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Layout   string
	Empty    bool
	Name     string
	Role     string
	Bio      string
	Avatar   string
	LinkHref string
	LinkText string
}

func BuildView(p *Props, content core.ContentResolver) (View, error) {
	if p == nil {
		p = &Props{}
	}
	view := View{
		Layout:   effectiveLayout(p),
		Name:     strings.TrimSpace(p.Name),
		Role:     strings.TrimSpace(p.Role),
		Bio:      strings.TrimSpace(p.Bio),
		Avatar:   strings.TrimSpace(p.Avatar),
		LinkHref: safeHref(p.LinkURL),
		LinkText: strings.TrimSpace(p.LinkText),
	}
	if effectiveMode(p) == ModeCurrent {
		if content == nil {
			return View{}, fmt.Errorf("%w: 请将作者信息框放在文章详情模板中，或切换为静态示例模式", core.ErrIncompleteNode)
		}
		if s, err := content.ResolveString("article.authorName"); err == nil && strings.TrimSpace(s) != "" {
			view.Name = strings.TrimSpace(s)
		} else if s, err := content.ResolveString("article.author"); err == nil && strings.TrimSpace(s) != "" {
			view.Name = strings.TrimSpace(s)
		}
		if s, err := content.ResolveString("article.authorBio"); err == nil && strings.TrimSpace(s) != "" {
			view.Bio = strings.TrimSpace(s)
		}
		if s, err := content.ResolveString("article.authorAvatar"); err == nil && strings.TrimSpace(s) != "" {
			view.Avatar = strings.TrimSpace(s)
		}
	}
	if !p.ShowRole {
		view.Role = ""
	}
	if !p.ShowBio {
		view.Bio = ""
	}
	if view.Name == "" {
		view.Empty = true
	}
	return view, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.ContentAtomViewOf(node, topLevel, ctx, Type, "author_box", CompileCSS, BuildView)
}
