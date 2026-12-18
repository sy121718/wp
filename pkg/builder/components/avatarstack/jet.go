package avatarstack

import (
	"strings"
	"unicode/utf8"

	"go_wp/pkg/builder/core"
)

type ViewItem struct {
	Name     string
	Initials string
	Role     string
	ImageURL string
	ToneIdx  int
}

type View struct {
	Items       []ViewItem
	ExtraCount  int
	Caption     string
	ShowLiveDot bool
}

func BuildView(p *Props) View {
	items := make([]ViewItem, 0, len(p.Items))
	for i, it := range p.Items {
		name := strings.TrimSpace(it.Name)
		init := strings.TrimSpace(it.Initials)
		if init == "" && name != "" {
			r, _ := utf8.DecodeRuneInString(name)
			if r != utf8.RuneError {
				init = strings.ToUpper(string(r))
			}
		}
		if name == "" {
			name = init
		}
		items = append(items, ViewItem{
			Name:     name,
			Initials: init,
			Role:     strings.TrimSpace(it.Role),
			ImageURL: strings.TrimSpace(it.ImageURL),
			ToneIdx:  i % 5,
		})
	}
	return View{
		Items:       items,
		ExtraCount:  max(0, p.ExtraCount),
		Caption:     strings.TrimSpace(p.Caption),
		ShowLiveDot: p.ShowLiveDot,
	}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "avatarstack", CompileCSS, BuildView)
}
