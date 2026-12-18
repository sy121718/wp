package statusbadgefx

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Variant  string
	Label    string
	SubLabel string
	Active   bool
}

func BuildView(p *Props) View {
	label := strings.TrimSpace(p.Label)
	if label == "" {
		label = "状态已就绪"
	}
	return View{
		Variant:  normalizeVariant(p.Variant),
		Label:    label,
		SubLabel: strings.TrimSpace(p.SubLabel),
		Active:   p.Active,
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-statusbadgefx"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "statusbadgefx", CompileCSS, BuildView)
}
