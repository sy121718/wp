package interactivepad

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

type ClockTick struct {
	Transform string
	Major     bool
}

type View struct {
	Variant    string
	Title      string
	Hint       string
	MagnetDots []int
	SnapCells  []int
	ClockTicks []ClockTick
}

func seqInts(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func buildClockTicks() []ClockTick {
	ticks := make([]ClockTick, 12)
	for i := 0; i < 12; i++ {
		ticks[i] = ClockTick{
			Transform: fmt.Sprintf("rotate(%d 70 70)", i*30),
			Major:     i%3 == 0,
		}
	}
	return ticks
}

func BuildView(p *Props) View {
	return View{
		Variant:    normalizeVariant(p.Variant),
		Title:      strings.TrimSpace(p.Title),
		Hint:       strings.TrimSpace(p.Hint),
		MagnetDots: seqInts(35),
		SnapCells:  seqInts(9),
		ClockTicks: buildClockTicks(),
	}
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.Variant == "waveglass" {
		return []string{"data-ip-waveglass"}, nil
	}
	return []string{"data-interactivepad"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "interactivepad", CompileCSS, BuildView)
}
