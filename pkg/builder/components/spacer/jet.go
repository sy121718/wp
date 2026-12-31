package spacer

import "go_wp/pkg/builder/core"

type View struct{}

func BuildView(p *Props) View {
	return View{}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "spacer", nil, BuildView)
}
