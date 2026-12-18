package motionart

import (
	"strings"

	"go_wp/pkg/builder/core"
)

type View struct {
	Variant    string
	Caption    string
	ShowCard   bool
	NewtonIdx  []int
	BlockIdx   []int
	DominoIdx  []int
}

func seqInts(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

func BuildView(p *Props) View {
	return View{
		Variant:   normalizeVariant(p.Variant),
		Caption:   strings.TrimSpace(p.Caption),
		ShowCard:  p.ShowCard,
		NewtonIdx: seqInts(5),
		BlockIdx:  seqInts(4),
		DominoIdx: seqInts(7),
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	return []string{"data-motionart"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "motionart", CompileCSS, BuildView)
}
