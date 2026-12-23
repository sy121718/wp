package ditherbg

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Preset     string
	Style      string
	Tone       string
	Density    string
	Speed      string
	ShowToggle bool
	Caption    string
	Subline    string
	HasCopy    bool
}

func BuildView(p *Props) View {
	caption := strings.TrimSpace(p.Caption)
	subline := strings.TrimSpace(p.Subline)
	return View{
		Preset:     pickOr(p.Preset, "orbit"),
		Style:      pickOr(p.Style, "dither"),
		Tone:       pickOr(p.Tone, "auto"),
		Density:    pickOr(p.Density, "balanced"),
		Speed:      pickOr(p.Speed, "calm"),
		ShowToggle: p.ShowToggle,
		Caption:    caption,
		Subline:    subline,
		HasCopy:    caption != "" || subline != "",
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-ditherbg"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	view, err := core.AtomViewOf(node, topLevel, ctx, Type, "ditherbg", CompileCSS, BuildView)
	if err != nil {
		return nil, err
	}
	core.DeclareViewFeatures(&view, ctx)
	return view, nil
}
