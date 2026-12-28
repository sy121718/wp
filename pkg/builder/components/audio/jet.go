package audio

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Src      string
	HasSrc   bool
	Title    string
	Subtitle string
	Cover    string
	HasCover bool
	Variant  string
	IsVinyl  bool
	Loop     bool
}

func BuildView(p *Props) View {
	src := strings.TrimSpace(p.Src)
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = "Midnight Radio"
	}
	cover := strings.TrimSpace(p.Cover)
	variant := normalizeVariant(p.Variant)
	return View{
		Src:      src,
		HasSrc:   src != "",
		Title:    title,
		Subtitle: strings.TrimSpace(p.Subtitle),
		Cover:    cover,
		HasCover: cover != "",
		Variant:  variant,
		IsVinyl:  variant == "vinyl",
		Loop:     p.Loop,
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-audio-player"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	view, err := core.AtomViewOf(node, topLevel, ctx, Type, "audio", CompileCSS, BuildView)
	if err != nil {
		return nil, err
	}
	core.DeclareViewFeatures(&view, ctx)
	return view, nil
}
